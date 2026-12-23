// Package scan 扫描用例：元数据→采样→识别→聚合→台账→报告 的端到端编排。
package scan

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"dbdlp/internal/application"
	"dbdlp/internal/domain/port"
)

// RunOptions 单次扫描任务的可选覆盖参数（零值表示使用服务默认配置）。
type RunOptions struct {
	SampleRows    int
	BatchSize     int
	Concurrency   int
	LowPeakWindow string
}

// scanOptions 一次任务实际生效的执行参数（已归一化并落库到 scan_task）。
type scanOptions struct {
	sampleRows    int
	batchSize     int
	concurrency   int
	lowPeakWindow string
}

// Service 扫描编排服务；依赖通过构造函数注入，便于测试替换驱动/报告器。
type Service struct {
	store           port.Store
	driverFactory   func(dialect port.Dialect) (port.Driver, error)
	reporterFactory func(format port.ReportFormat) (port.Reporter, error)
	rulesLoader     func() ([]port.Rule, string, error)
	decrypt         func(stored string) (string, error)
	logger          port.Logger
	sampleRows      int
	maxTextLen      int
	batchSize       int
	concurrency     int
	batchIntervalMs int
	lowPeakWindow   string
	taskTimeout     time.Duration
	auditActor      string
	notifier        port.Notifier

	mu   sync.Mutex
	runs map[string]*serviceRun
}

// serviceRun 正在执行任务的取消句柄与暂停标记（用于真实暂停/续扫）。
type serviceRun struct {
	cancel context.CancelFunc
	paused bool
}

// 本文件实现扫描编排：元数据 → 采样 → 识别 → 聚合 → 台账 → 报告。

func NewService(
	store port.Store,
	driverFactory func(port.Dialect) (port.Driver, error),
	reporterFactory func(port.ReportFormat) (port.Reporter, error),
	rulesLoader func() ([]port.Rule, string, error),
	decrypt func(string) (string, error),
	logger port.Logger,
	sampleRows, maxTextLen int,
) *Service {
	if sampleRows <= 0 {
		sampleRows = 20
	}
	if maxTextLen <= 0 {
		maxTextLen = 2000
	}
	return &Service{
		store: store, driverFactory: driverFactory, reporterFactory: reporterFactory,
		rulesLoader: rulesLoader, decrypt: decrypt, logger: logger,
		sampleRows: sampleRows, maxTextLen: maxTextLen,
		batchSize: minInt(sampleRows, 200), concurrency: 1,
		runs: map[string]*serviceRun{},
	}
}

// WithExecutionDefaults 注入批大小、表级并发度与任务超时（分钟）。
func (s *Service) WithExecutionDefaults(batchSize, concurrency, taskTimeoutMin int) *Service {
	if batchSize > 0 {
		s.batchSize = batchSize
	}
	if concurrency > 0 {
		s.concurrency = concurrency
	}
	if taskTimeoutMin > 0 {
		s.taskTimeout = time.Duration(taskTimeoutMin) * time.Minute
	}
	return s
}

// effectiveOptions 归一化请求参数：请求非零值覆盖服务默认；批大小不超过采样行数。
func (s *Service) effectiveOptions(req RunOptions) scanOptions {
	o := scanOptions{
		sampleRows:  s.sampleRows,
		batchSize:   s.batchSize,
		concurrency: s.concurrency,
	}
	if o.sampleRows <= 0 {
		o.sampleRows = 20
	}
	if o.batchSize <= 0 {
		o.batchSize = minInt(o.sampleRows, 200)
	}
	if o.concurrency <= 0 {
		o.concurrency = 1
	}
	if req.SampleRows > 0 {
		o.sampleRows = req.SampleRows
	}
	if req.BatchSize > 0 {
		o.batchSize = req.BatchSize
	}
	if req.Concurrency > 0 {
		o.concurrency = req.Concurrency
	}
	if o.batchSize > o.sampleRows {
		o.batchSize = o.sampleRows
	}
	o.lowPeakWindow = normalizeWindow(req.LowPeakWindow)
	return o
}

// optionsFromTask 还原已有任务落库的执行参数（兼容历史空值任务）。
func (s *Service) optionsFromTask(task port.ScanTask) scanOptions {
	return s.effectiveOptions(RunOptions{
		SampleRows:    task.SampleRows,
		BatchSize:     task.BatchSize,
		Concurrency:   task.Concurrency,
		LowPeakWindow: task.LowPeakWindow,
	})
}

// log 输出日志；未注入日志器时静默跳过。
func (s *Service) log(ctx context.Context, level port.LogLevel, msg string, fields ...port.Field) {
	if s.logger == nil {
		return
	}
	switch level {
	case port.LevelTRACE:
		s.logger.Trace(ctx, msg, fields...)
	case port.LevelDEBUG:
		s.logger.Debug(ctx, msg, fields...)
	case port.LevelINFO:
		s.logger.Info(ctx, msg, fields...)
	case port.LevelWARN:
		s.logger.Warn(ctx, msg, fields...)
	case port.LevelERROR:
		s.logger.Error(ctx, msg, fields...)
	}
}

// Run 经已存数据源执行扫描（同步执行，自动解密凭据并建任务）。
func (s *Service) Run(ctx context.Context, dataSourceID, reportFormat, outDir string) (string, error) {
	return s.RunWithOptions(ctx, dataSourceID, reportFormat, outDir, RunOptions{})
}

// RunWithOptions 按请求参数同步执行单数据源扫描（CLI/内部使用）。
func (s *Service) RunWithOptions(ctx context.Context, dataSourceID, reportFormat, outDir string, req RunOptions) (string, error) {
	ds, err := s.store.GetDataSource(ctx, dataSourceID)
	if err != nil {
		return "", fmt.Errorf("读取数据源失败：%w", err)
	}
	cfg, err := s.datasourceConfig(ctx, dataSourceID)
	if err != nil {
		return "", err
	}
	scope := port.ScanScope{IncludeSchemas: ds.IncludeSchemas, ExcludeTables: ds.ExcludeTables, ExcludeColumns: ds.ExcludeColumns}
	return s.runPipeline(ctx, cfg, scope, reportFormat, outDir, req)
}

// Start 异步发起单数据源扫描：先落库创建任务并返回 taskId，扫描在后台执行；
// 期间可通过 PauseTask 真实中断，并通过 StartResume 从断点继续。
func (s *Service) Start(ctx context.Context, dataSourceID, reportFormat, outDir string, req RunOptions) (string, error) {
	ds, err := s.store.GetDataSource(ctx, dataSourceID)
	if err != nil {
		return "", fmt.Errorf("读取数据源失败：%w", err)
	}
	cfg, err := s.datasourceConfig(ctx, dataSourceID)
	if err != nil {
		return "", err
	}
	scope := port.ScanScope{IncludeSchemas: ds.IncludeSchemas, ExcludeTables: ds.ExcludeTables, ExcludeColumns: ds.ExcludeColumns}
	rules, version, err := s.rulesLoader()
	if err != nil {
		return "", fmt.Errorf("加载规则失败：%w", err)
	}
	opts := s.effectiveOptions(req)
	taskID := application.GenID()
	if err := s.store.CreateTask(ctx, port.ScanTask{
		ID: taskID, DataSourceID: cfg.ID, Status: port.TaskStatusRunning,
		RuleVersion: version, SampleRows: opts.sampleRows, BatchSize: opts.batchSize,
		Concurrency: opts.concurrency, LowPeakWindow: opts.lowPeakWindow, TriggeredBy: "web",
	}); err != nil {
		return "", fmt.Errorf("创建任务失败：%w", err)
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		if _, err := s.executeTask(bctx, taskID, cfg, scope, reportFormat, outDir, opts, rules, version); err != nil {
			s.log(bctx, port.LevelERROR, "后台扫描任务执行失败",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "原因", Value: err.Error()})
		}
	}()
	return taskID, nil
}

// RunConfig 以明文配置直接执行扫描（单次调用与测试友好，跳过存储与解密）。
func (s *Service) RunConfig(ctx context.Context, cfg port.DataSourceConfig, scope port.ScanScope, reportFormat, outDir string) (string, error) {
	return s.runPipeline(ctx, cfg, scope, reportFormat, outDir, RunOptions{})
}

// DefaultBatchParallel 批量扫描默认并发数。
const DefaultBatchParallel = 3

// RunBatch 并发扫描多个数据源（默认参数）。
func (s *Service) RunBatch(ctx context.Context, dataSourceIDs []string, parallel int, reportFormat, outDir string) {
	s.RunBatchWithOptions(ctx, dataSourceIDs, parallel, reportFormat, outDir, RunOptions{})
}

// RunBatchWithOptions 并发扫描多个数据源：每个数据源独立建任务并后台执行。
// 任务体使用与请求解耦的上下文：调用方（HTTP 请求）返回后扫描继续，直至终态落库。
func (s *Service) RunBatchWithOptions(ctx context.Context, dataSourceIDs []string, parallel int, reportFormat, outDir string, req RunOptions) {
	if parallel <= 0 {
		parallel = DefaultBatchParallel
	}
	bctx := context.WithoutCancel(ctx)
	s.log(bctx, port.LevelINFO, "批量扫描已受理",
		port.Field{Key: "数据源数", Value: fmt.Sprintf("%d", len(dataSourceIDs))},
		port.Field{Key: "并发数", Value: fmt.Sprintf("%d", parallel)})
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for _, id := range dataSourceIDs {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if _, err := s.RunWithOptions(bctx, id, reportFormat, outDir, req); err != nil {
				s.log(bctx, port.LevelERROR, "批量扫描任务执行失败",
					port.Field{Key: "数据源ID", Value: id},
					port.Field{Key: "原因", Value: err.Error()})
			}
		}(id)
	}
}

// RunScheduled 定时计划触发入口：应用服务配置的默认低峰窗口，并给定报告格式与目录。
func (s *Service) RunScheduled(ctx context.Context, dataSourceIDs []string, parallel int, reportFormat, outDir string) {
	s.RunBatchWithOptions(ctx, dataSourceIDs, parallel, reportFormat, outDir, RunOptions{LowPeakWindow: s.lowPeakWindow})
}

// SetNotifier 注入任务完成告警器（webhook，docs/05 §4.5 运营闭环）。
func (s *Service) SetNotifier(n port.Notifier) { s.notifier = n }

// notifyTaskFinished 任务进入终态后推送告警；异步执行，通知失败不影响任务状态。
func (s *Service) notifyTaskFinished(ctx context.Context, taskID, dsID, dsName string, status port.TaskStatus, summary port.TaskSummary, ruleVersion string) {
	if s.notifier == nil {
		return
	}
	event := port.NotifyEvent{
		Event:          "scan.finished",
		TaskID:         taskID,
		DataSourceID:   dsID,
		DataSourceName: dsName,
		Status:         string(status),
		RuleVersion:    ruleVersion,
		Summary:        summary,
		OccurredAt:     port.NowText(),
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.log(context.Background(), port.LevelWARN, "告警通知器异常已恢复",
					port.Field{Key: "任务", Value: taskID},
					port.Field{Key: "原因", Value: fmt.Sprint(r)})
			}
		}()
		s.notifier.Notify(event)
	}()
}

// dataSourceNameOf 查询可读实例名（优先实例名称，为空回退实例标识）；失败回退数据源 ID。
func (s *Service) dataSourceNameOf(ctx context.Context, dsID string) string {
	if ds, err := s.store.GetDataSource(ctx, dsID); err == nil {
		if n := strings.TrimSpace(ds.DisplayName); n != "" {
			return n
		}
		if ds.Name != "" {
			return ds.Name
		}
	}
	return dsID
}
