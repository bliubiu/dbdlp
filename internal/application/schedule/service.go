// Package schedule 定时扫描计划调度：循环检查到期计划并触发批量扫描。
package schedule

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"dbdlp/internal/domain/port"
)

// ParseCron 解析周期表达式，返回自 from 起的下次触发时间。
// 支持三种形式（docs/05 §4.5 运营闭环）：
//   - "02:00" / "每日 02:00"：每天该时刻
//   - "每 30 分钟" / "30min"：固定间隔
//   - "每 6 小时" / "6h"：固定间隔
func ParseCron(expr string, from time.Time) (time.Time, error) {
	e := strings.TrimSpace(expr)
	if e == "" {
		return time.Time{}, fmt.Errorf("周期表达式不能为空")
	}
	// 归一化：去掉「每日」「每」前缀，便于统一解析
	e = strings.TrimPrefix(e, "每日")
	e = strings.TrimSpace(strings.TrimPrefix(e, "每"))
	if strings.HasSuffix(e, "分钟") {
		e = strings.TrimSuffix(e, "分钟") + "min"
	} else if strings.HasSuffix(e, "小时") {
		e = strings.TrimSuffix(e, "小时") + "h"
	}
	switch {
	case strings.HasSuffix(e, "min"):
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(e, "min")))
		if err != nil || n < 1 || n > 1440 {
			return time.Time{}, fmt.Errorf("分钟间隔须为 1~1440 的整数：%s", expr)
		}
		return from.Add(time.Duration(n) * time.Minute), nil
	case strings.HasSuffix(e, "h"):
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(e, "h")))
		if err != nil || n < 1 || n > 720 {
			return time.Time{}, fmt.Errorf("小时间隔须为 1~720 的整数：%s", expr)
		}
		return from.Add(time.Duration(n) * time.Hour), nil
	}
	// 每日时刻 HH:MM
	t, err := time.Parse("15:04", e)
	if err != nil {
		return time.Time{}, fmt.Errorf("周期表达式非法，支持 HH:MM／每 N 分钟／每 N 小时：%s", expr)
	}
	next := time.Date(from.Year(), from.Month(), from.Day(), t.Hour(), t.Minute(), 0, 0, from.Location())
	if !next.After(from) {
		next = next.AddDate(0, 0, 1)
	}
	return next, nil
}

// Service 调度服务：循环检查到期计划，触发批量扫描。
type Service struct {
	store        port.Store
	scan         ScanExecutor
	logger       port.Logger
	ticker       *time.Ticker
	done         chan struct{}
	running      bool
	reportFormat string
	reportOutDir string
}

// ScanExecutor 调度触发扫描的最小接口（scan.Service 满足）。
type ScanExecutor interface {
	RunBatch(ctx context.Context, dataSourceIDs []string, parallel int, reportFormat, outDir string)
}

// scheduledExecutor 支持低峰窗口的定时执行接口（scan.Service 额外实现）。
type scheduledExecutor interface {
	RunScheduled(ctx context.Context, dataSourceIDs []string, parallel int, reportFormat, outDir string)
}

// NewService 构造调度服务；默认定时扫描生成 HTML 报告。
func NewService(st port.Store, scan ScanExecutor, logger port.Logger) *Service {
	return &Service{store: st, scan: scan, logger: logger, done: make(chan struct{}), reportFormat: "html"}
}

// WithReportOutput 配置定时扫描的报告格式与输出目录。
func (s *Service) WithReportOutput(format, outDir string) *Service {
	if strings.TrimSpace(format) != "" {
		s.reportFormat = strings.TrimSpace(format)
	}
	s.reportOutDir = strings.TrimSpace(outDir)
	return s
}

// Start 启动后台循环（每 30 秒检查一次到期计划）。
func (s *Service) Start() {
	if s.running {
		return
	}
	s.running = true
	s.ticker = time.NewTicker(30 * time.Second)
	go func() {
		defer func() { s.running = false }()
		s.tick(context.Background())
		for {
			select {
			case <-s.ticker.C:
				s.tick(context.Background())
			case <-s.done:
				return
			}
		}
	}()
}

// Stop 停止后台循环。
func (s *Service) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	close(s.done)
}

// tick 检查到期计划并触发；先占位 next_run_at 防止重复触发。
func (s *Service) tick(ctx context.Context) {
	plans, err := s.store.ListSchedules(ctx)
	if err != nil {
		s.warn(ctx, "读取扫描计划失败", err)
		return
	}
	now := time.Now()
	for _, plan := range plans {
		if !plan.Enabled || plan.NextRunAt == "" {
			continue
		}
		next, perr := time.ParseInLocation("2006-01-02 15:04:05", plan.NextRunAt, time.Local)
		if perr != nil {
			s.warn(ctx, "解析计划触发时间失败", perr)
			continue
		}
		if next.After(now) {
			continue
		}
		followUp, cerr := ParseCron(plan.CronExpr, now)
		if cerr != nil {
			s.warn(ctx, "解析计划周期表达式失败", cerr)
			continue
		}
		// 占位下次触发时间后再触发，避免下轮重复
		plan.LastRunAt = port.NowText()
		plan.NextRunAt = followUp.Format("2006-01-02 15:04:05")
		if uerr := s.store.UpdateSchedule(ctx, plan); uerr != nil {
			s.warn(ctx, "更新计划触发时间失败", uerr)
			continue
		}
		s.info(ctx, "定时扫描计划触发",
			port.Field{Key: "计划", Value: plan.Name},
			port.Field{Key: "数据源数", Value: fmt.Sprintf("%d", len(plan.DataSourceIDs))},
			port.Field{Key: "下次触发", Value: plan.NextRunAt},
			port.Field{Key: "报告格式", Value: s.reportFormat})
		// 定时触发与手动触发口径一致：按配置自动生成报告；支持低峰窗口的执行器走 RunScheduled。
		if se, ok := s.scan.(scheduledExecutor); ok {
			se.RunScheduled(ctx, plan.DataSourceIDs, plan.Parallel, s.reportFormat, s.reportOutDir)
		} else {
			s.scan.RunBatch(ctx, plan.DataSourceIDs, plan.Parallel, s.reportFormat, s.reportOutDir)
		}
	}
}

func (s *Service) warn(ctx context.Context, msg string, err error) {
	if s.logger == nil {
		return
	}
	fields := []port.Field{{Key: "模块", Value: "schedule"}}
	if err != nil {
		fields = append(fields, port.Field{Key: "原因", Value: err.Error()})
	}
	s.logger.Warn(ctx, msg, fields...)
}

func (s *Service) info(ctx context.Context, msg string, fields ...port.Field) {
	if s.logger == nil {
		return
	}
	s.logger.Info(ctx, msg, fields...)
}
