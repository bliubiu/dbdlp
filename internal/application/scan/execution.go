package scan

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"dbdlp/internal/application"
	"dbdlp/internal/domain/detector"
	"dbdlp/internal/domain/port"
)

// errTaskPaused 内部哨兵：任务因用户暂停而中断，不是失败。
var errTaskPaused = errors.New("任务已暂停")

// beginRun 为任务注册可取消运行上下文；取消源与请求解耦，避免 HTTP 返回后中断扫描。
func (s *Service) beginRun(parent context.Context, taskID string) (context.Context, *serviceRun, func()) {
	base := context.WithoutCancel(parent)
	if base == nil {
		base = context.Background()
	}
	cancelCtx, cancel := context.WithCancel(base)
	runCtx := cancelCtx
	var timeoutCancel context.CancelFunc
	if s.taskTimeout > 0 {
		runCtx, timeoutCancel = context.WithTimeout(cancelCtx, s.taskTimeout)
	}
	run := &serviceRun{cancel: func() {
		if timeoutCancel != nil {
			timeoutCancel()
		}
		cancel()
	}}
	s.mu.Lock()
	if s.runs == nil {
		s.runs = map[string]*serviceRun{}
	}
	s.runs[taskID] = run
	s.mu.Unlock()
	cleanup := func() {
		s.mu.Lock()
		if s.runs[taskID] == run {
			delete(s.runs, taskID)
		}
		s.mu.Unlock()
		run.cancel()
	}
	return runCtx, run, cleanup
}

// PauseTask 真实暂停运行中的任务：标记暂停并取消执行上下文；已落库断点可续扫。
func (s *Service) PauseTask(ctx context.Context, taskID string) error {
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("读取任务失败：%w", err)
	}
	if task.Status != port.TaskStatusRunning && task.Status != port.TaskStatusPending {
		return fmt.Errorf("%w：任务当前状态为 %s，只有运行中的任务可以暂停", ErrTaskNotRetryable, task.Status)
	}
	s.mu.Lock()
	run := s.runs[taskID]
	if run != nil {
		run.paused = true
	}
	s.mu.Unlock()
	if err := s.store.UpdateTaskStatus(ctx, taskID, port.TaskStatusPaused, port.TaskSummary{Message: "任务已暂停，可从断点继续扫描"}); err != nil {
		return fmt.Errorf("更新任务状态失败：%w", err)
	}
	if run != nil {
		run.cancel()
	}
	s.log(ctx, port.LevelINFO, "扫描任务已暂停", port.Field{Key: "任务", Value: taskID})
	s.auditTask(ctx, "task.pause", taskID, "暂停扫描并保留断点", "success", "")
	return nil
}

// StartResume 异步恢复已暂停/部分失败/失败任务：立即返回，后台从断点续扫。
func (s *Service) StartResume(ctx context.Context, taskID, reportFormat, outDir string) error {
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("读取任务失败：%w", err)
	}
	if task.Status == port.TaskStatusDone {
		return fmt.Errorf("%w：任务已完成，没有未完成的表可续扫", ErrTaskNotRetryable)
	}
	if task.Status == port.TaskStatusRunning {
		return fmt.Errorf("%w：任务正在运行中，请勿重复恢复", ErrTaskNotRetryable)
	}
	s.mu.Lock()
	_, active := s.runs[taskID]
	s.mu.Unlock()
	if active {
		return fmt.Errorf("%w：任务正在运行中，请勿重复恢复", ErrTaskNotRetryable)
	}
	if err := s.store.UpdateTaskStatus(ctx, taskID, port.TaskStatusRunning, taskSummaryOf(task)); err != nil {
		return fmt.Errorf("更新任务状态失败：%w", err)
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		_, err := s.Resume(bctx, taskID, reportFormat, outDir)
		if err != nil && !errors.Is(err, errTaskPaused) {
			s.log(bctx, port.LevelERROR, "续扫任务执行失败",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "原因", Value: err.Error()})
			_ = s.store.UpdateTaskStatus(bctx, taskID, port.TaskStatusFailed, port.TaskSummary{Message: err.Error()})
		}
	}()
	return nil
}

// runPipeline 同步执行一次扫描：加载规则、创建任务并执行扫描编排。
func (s *Service) runPipeline(parent context.Context, cfg port.DataSourceConfig, scope port.ScanScope, reportFormat, outDir string, req RunOptions) (string, error) {
	rules, version, err := s.rulesLoader()
	if err != nil {
		return "", fmt.Errorf("加载规则失败：%w", err)
	}
	opts := s.effectiveOptions(req)
	taskID := application.GenID()
	if err := s.store.CreateTask(parent, port.ScanTask{
		ID: taskID, DataSourceID: cfg.ID, Status: port.TaskStatusRunning,
		RuleVersion: version, SampleRows: opts.sampleRows, BatchSize: opts.batchSize,
		Concurrency: opts.concurrency, LowPeakWindow: opts.lowPeakWindow, TriggeredBy: "cli",
	}); err != nil {
		return "", fmt.Errorf("创建任务失败：%w", err)
	}
	return s.executeTask(parent, taskID, cfg, scope, reportFormat, outDir, opts, rules, version)
}

// executeTask 执行已创建任务的扫描编排（同步路径与异步 Start 共用）。
func (s *Service) executeTask(parent context.Context, taskID string, cfg port.DataSourceConfig, scope port.ScanScope,
	reportFormat, outDir string, opts scanOptions, rules []port.Rule, version string) (string, error) {
	ctx, run, cleanup := s.beginRun(parent, taskID)
	defer cleanup()
	saveCtx := context.WithoutCancel(parent)

	det, err := detector.New(rules, version)
	if err != nil {
		return s.failTask(saveCtx, taskID, cfg, version, fmt.Sprintf("构建识别引擎失败：%v", err), 0, 0, 0)
	}
	defer det.Close()

	handleCancel := func(kept int, out scanOutcome, tables, hits int) (string, error) {
		if s.taskPaused(run) {
			summary := port.TaskSummary{
				SchemaCount: kept, TableCount: tables, ColumnCount: len(out.Columns), HitColumnCount: hits,
				FailedCount: len(out.Failed),
				Message:     fmt.Sprintf("任务已暂停，已完成 %d 张表，可继续扫描", out.Scanned),
			}
			if err := s.store.UpdateTaskStatus(saveCtx, taskID, port.TaskStatusPaused, summary); err != nil {
				return taskID, fmt.Errorf("更新任务状态失败：%w", err)
			}
			s.log(saveCtx, port.LevelINFO, "扫描任务已暂停并保留断点", port.Field{Key: "任务", Value: taskID})
			return taskID, nil
		}
		reason := "任务执行中断"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = fmt.Sprintf("任务执行超时（上限 %s）", s.taskTimeout)
		}
		return s.failTask(saveCtx, taskID, cfg, version, reason, kept, tables, hits)
	}

	s.log(ctx, port.LevelINFO, "扫描任务开始",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "数据源", Value: cfg.Name},
		port.Field{Key: "方言", Value: string(cfg.Dialect)},
		port.Field{Key: "规则版本", Value: version},
		port.Field{Key: "采样行数", Value: fmt.Sprintf("%d", opts.sampleRows)},
		port.Field{Key: "批大小", Value: fmt.Sprintf("%d", opts.batchSize)},
		port.Field{Key: "并发度", Value: fmt.Sprintf("%d", opts.concurrency)},
		port.Field{Key: "低峰窗口", Value: opts.lowPeakWindow})

	if err := s.waitLowPeakWindow(ctx, opts.lowPeakWindow); err != nil {
		return handleCancel(0, scanOutcome{}, 0, 0)
	}
	driver, err := s.driverFactory(cfg.Dialect)
	if err != nil {
		return s.failTask(saveCtx, taskID, cfg, version, fmt.Sprintf("方言不支持：%v", err), 0, 0, 0)
	}
	conn, err := driver.Connect(ctx, cfg)
	if err != nil {
		if ctx.Err() != nil {
			return handleCancel(0, scanOutcome{}, 0, 0)
		}
		return s.failTask(saveCtx, taskID, cfg, version, fmt.Sprintf("连接失败：%v", err), 0, 0, 0)
	}
	defer conn.Close()
	schemas, err := driver.ListSchemas(ctx, conn)
	if err != nil {
		if ctx.Err() != nil {
			return handleCancel(0, scanOutcome{}, 0, 0)
		}
		return s.failTask(saveCtx, taskID, cfg, version, fmt.Sprintf("列举模式失败：%v", err), 0, 0, 0)
	}
	kept := filterSchemas(schemas, scope)
	s.log(ctx, port.LevelINFO, "扫描范围确定",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "模式数", Value: fmt.Sprintf("%d", len(kept))})
	// 逐表扫描：单表失败不阻断整体，失败表留存 failed 断点。
	out := s.scanTables(ctx, driver, conn, det, taskID, cfg.ID, kept, scope, nil, opts)
	if ctx.Err() != nil || s.taskPaused(run) {
		return handleCancel(len(kept), out, len(out.Tables), len(out.Findings))
	}
	if err := s.store.SaveRuleSnapshot(ctx, version, rules); err != nil {
		return s.failTask(saveCtx, taskID, cfg, version, fmt.Sprintf("保存规则快照失败：%v", err), len(kept), len(out.Tables), len(out.Findings))
	}
	summary := port.TaskSummary{
		SchemaCount: len(kept), TableCount: len(out.Tables),
		ColumnCount: len(out.Columns), HitColumnCount: len(out.Findings),
		Message: fmt.Sprintf("发现 %d 个敏感字段", len(out.Findings)),
	}
	// 部分失败：有表失败但其余表已产出 → 任务状态为 partial，可单独重试失败表。
	status := port.TaskStatusDone
	if len(out.Failed) > 0 {
		summary.FailedCount = len(out.Failed)
		summary.Message = fmt.Sprintf("发现 %d 个敏感字段；%d 张表扫描失败可重试", len(out.Findings), len(out.Failed))
		status = port.TaskStatusPartial
		if out.Scanned == 0 {
			status = port.TaskStatusFailed
		}
	}
	if s.taskPaused(run) {
		return handleCancel(len(kept), out, len(out.Tables), len(out.Findings))
	}
	if err := s.store.UpdateTaskStatus(saveCtx, taskID, status, summary); err != nil {
		return "", fmt.Errorf("更新任务状态失败：%w", err)
	}
	s.notifyTaskFinished(saveCtx, taskID, cfg.ID, cfg.Name, status, summary, version)
	s.log(saveCtx, port.LevelINFO, "扫描任务完成",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "状态", Value: string(status)},
		port.Field{Key: "模式数", Value: fmt.Sprintf("%d", len(kept))},
		port.Field{Key: "表数", Value: fmt.Sprintf("%d", len(out.Tables))},
		port.Field{Key: "字段数", Value: fmt.Sprintf("%d", len(out.Columns))},
		port.Field{Key: "命中字段数", Value: fmt.Sprintf("%d", len(out.Findings))},
		port.Field{Key: "失败表数", Value: fmt.Sprintf("%d", len(out.Failed))})
	if reportFormat != "" && outDir != "" {
		if err := s.exportReport(saveCtx, taskID, cfg.ID, version, out.Findings, rules, reportFormat, outDir); err != nil {
			// 扫描本体已成功（台账与任务状态已落库），但报告交付失败：返回任务 ID 供人工补救。
			s.auditTask(saveCtx, "task.start", taskID,
				fmt.Sprintf("状态=%s，表=%d，命中=%d", status, len(out.Tables), len(out.Findings)),
				"success", "报告导出失败："+err.Error())
			return taskID, err
		}
	}
	s.auditTask(saveCtx, "task.start", taskID,
		fmt.Sprintf("状态=%s，表=%d，命中=%d", status, len(out.Tables), len(out.Findings)),
		"success", "")
	return taskID, nil
}

// failTask 将任务置为 failed、记录日志/审计并推送告警。
func (s *Service) failTask(ctx context.Context, taskID string, cfg port.DataSourceConfig, version, reason string, schemas, tables, hits int) (string, error) {
	summary := port.TaskSummary{SchemaCount: schemas, TableCount: tables, HitColumnCount: hits, Message: reason}
	_ = s.store.UpdateTaskStatus(ctx, taskID, port.TaskStatusFailed, summary)
	s.notifyTaskFinished(ctx, taskID, cfg.ID, cfg.Name, port.TaskStatusFailed, summary, version)
	s.log(ctx, port.LevelERROR, "扫描任务失败", port.Field{Key: "任务", Value: taskID}, port.Field{Key: "原因", Value: reason})
	s.auditTask(ctx, "task.start", taskID, "数据源="+cfg.Name, "failed", reason)
	return "", fmt.Errorf("%s", reason)
}

// isTaskActive 判断任务是否仍在当前进程执行。
func (s *Service) isTaskActive(taskID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.runs[taskID]
	return ok
}

// taskPaused 判断任务运行句柄是否已标记暂停。
func (s *Service) taskPaused(run *serviceRun) bool {
	if run == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return run.paused
}

// normalizeWindow 清理窗口字符串。
func normalizeWindow(w string) string { return strings.TrimSpace(w) }
