package schedule

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"dbdlp/internal/domain/port"
	"dbdlp/internal/infrastructure/store"
)

// TestParseCron 周期表达式解析：每日时刻、间隔、非法形式。
func TestParseCron(t *testing.T) {
	from := time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local)

	// 每日时刻：今天未到 → 今天；已过 → 明天
	next, err := ParseCron("02:00", from)
	if err != nil {
		t.Fatalf("解析 02:00：%v", err)
	}
	if want := time.Date(2026, 12, 24, 2, 0, 0, 0, time.Local); !next.Equal(want) {
		t.Fatalf("期望次日 02:00，实际 %s", next)
	}
	next, err = ParseCron("每日 10:30", from)
	if err != nil {
		t.Fatalf("解析 每日 10:30：%v", err)
	}
	if want := time.Date(2026, 12, 23, 10, 30, 0, 0, time.Local); !next.Equal(want) {
		t.Fatalf("期望今日 10:30，实际 %s", next)
	}
	// 间隔
	next, err = ParseCron("每 30 分钟", from)
	if err != nil {
		t.Fatalf("解析 每 30 分钟：%v", err)
	}
	if !next.Equal(from.Add(30 * time.Minute)) {
		t.Fatalf("期望 +30min，实际 %s", next)
	}
	next, err = ParseCron("6h", from)
	if err != nil {
		t.Fatalf("解析 6h：%v", err)
	}
	if !next.Equal(from.Add(6 * time.Hour)) {
		t.Fatalf("期望 +6h，实际 %s", next)
	}
	// 非法形式
	for _, bad := range []string{"", "每小时若干", "0min", "25:99", "每周一 08:00"} {
		if _, err := ParseCron(bad, from); err == nil {
			t.Fatalf("非法表达式 %q 应报错", bad)
		}
	}
}

// recordingExecutor 记录触发的批量扫描。
type recordingExecutor struct {
	mu      sync.Mutex
	batches [][]string
}

func (e *recordingExecutor) RunBatch(_ context.Context, ids []string, _ int, _, _ string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.batches = append(e.batches, ids)
}

func (e *recordingExecutor) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.batches)
}

// recordingScheduledExecutor 同时实现 RunBatch 与 RunScheduled，用于验证定时计划走低峰调度入口并带报告参数。
type recordingScheduledExecutor struct {
	mu       sync.Mutex
	called   string
	format   string
	outDir   string
	ids      []string
	parallel int
}

func (e *recordingScheduledExecutor) RunScheduled(_ context.Context, ids []string, parallel int, format, outDir string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.called = "scheduled"
	e.ids, e.parallel, e.format, e.outDir = ids, parallel, format, outDir
}

func (e *recordingScheduledExecutor) RunBatch(_ context.Context, ids []string, parallel int, format, outDir string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.called = "batch"
	e.ids, e.parallel, e.format, e.outDir = ids, parallel, format, outDir
}

// TestSchedulerRunScheduledWithReportOutput 定时扫描：实现 RunScheduled 的执行器优先调用，并透传报告格式与目录。
func TestSchedulerRunScheduledWithReportOutput(t *testing.T) {
	ctx := context.Background()
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开存储：%v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	past := time.Now().Add(-time.Minute).Format("2006-01-02 15:04:05")
	if err := st.CreateSchedule(ctx, port.ScanSchedule{ID: "s-report", Name: "定时报告计划", DataSourceIDs: []string{"ds-9"},
		Parallel: 2, CronExpr: "每 30 分钟", Enabled: true, NextRunAt: past}); err != nil {
		t.Fatalf("预置计划：%v", err)
	}
	exec := &recordingScheduledExecutor{}
	svc := NewService(st, exec, nil).WithReportOutput("html", "/tmp/dbdlp-reports")
	svc.tick(ctx)
	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.called != "scheduled" {
		t.Fatalf("应优先调用 RunScheduled，实际 %q", exec.called)
	}
	if exec.format != "html" || exec.outDir != "/tmp/dbdlp-reports" || len(exec.ids) != 1 || exec.ids[0] != "ds-9" || exec.parallel != 2 {
		t.Fatalf("定时触发参数不符：%+v", exec)
	}
}

// TestSchedulerTick 到期计划触发：next_run_at 到期 → 占位顺延并触发批量扫描；
// 未到期/停用计划不触发。
func TestSchedulerTick(t *testing.T) {
	ctx := context.Background()
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开存储：%v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	past := time.Now().Add(-time.Minute).Format("2006-01-02 15:04:05")
	future := time.Now().Add(time.Hour).Format("2006-01-02 15:04:05")
	plans := []port.ScanSchedule{
		{ID: "s-due", Name: "到期计划", DataSourceIDs: []string{"ds-1"}, Parallel: 2,
			CronExpr: "每 30 分钟", Enabled: true, NextRunAt: past},
		{ID: "s-future", Name: "未到期计划", DataSourceIDs: []string{"ds-2"}, Parallel: 1,
			CronExpr: "02:00", Enabled: true, NextRunAt: future},
		{ID: "s-disabled", Name: "停用计划", DataSourceIDs: []string{"ds-3"}, Parallel: 1,
			CronExpr: "02:00", Enabled: false, NextRunAt: past},
	}
	for _, p := range plans {
		if err := st.CreateSchedule(ctx, p); err != nil {
			t.Fatalf("预置计划：%v", err)
		}
	}

	exec := &recordingExecutor{}
	svc := NewService(st, exec, nil)
	svc.tick(ctx)

	if got := exec.count(); got != 1 {
		t.Fatalf("到期计划应触发 1 次，实际 %d", got)
	}
	// 触发后 next_run_at 顺延
	updated, err := st.GetSchedule(ctx, "s-due")
	if err != nil {
		t.Fatalf("读取计划：%v", err)
	}
	nextAt, perr := time.ParseInLocation("2006-01-02 15:04:05", updated.NextRunAt, time.Local)
	if perr != nil {
		t.Fatalf("解析下次触发时间：%v", perr)
	}
	if nextAt.Before(time.Now()) || updated.LastRunAt == "" {
		t.Fatalf("触发后应顺延 next_run_at 并记录 last_run_at：%+v", updated)
	}
	// 再 tick 一次不重复触发
	svc.tick(ctx)
	if got := exec.count(); got != 1 {
		t.Fatalf("顺延后不应重复触发，实际 %d", got)
	}
}
