package scan

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	apptesting "dbdlp/internal/application/testing"
	"dbdlp/internal/domain/port"
	"dbdlp/internal/domain/rule"
	dsdriver "dbdlp/internal/infrastructure/datasource"
	"dbdlp/internal/infrastructure/reporter"
	"dbdlp/internal/infrastructure/store"
)

// recordingNotifier 记录收到的事件（测试替身）。
type recordingNotifier struct {
	mu     sync.Mutex
	events []port.NotifyEvent
}

func (n *recordingNotifier) Notify(event port.NotifyEvent) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, event)
}

func (n *recordingNotifier) snapshot() []port.NotifyEvent {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]port.NotifyEvent(nil), n.events...)
}

// panicNotifier 收到事件即 panic（验证 notifyTaskFinished 的恢复保护）。
type panicNotifier struct{}

func (panicNotifier) Notify(port.NotifyEvent) { panic("模拟通知器崩溃") }

// TestNotifyTaskFinished 任务完成 webhook 告警集成：
// 扫描终态落库后异步推送事件；通知器崩溃不影响任务状态。
func TestNotifyTaskFinished(t *testing.T) {
	ctx := context.Background()
	targetPath := setupTwoTableDB(t)

	// 通知器替身
	recorder := &recordingNotifier{}

	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(
		st,
		func(d port.Dialect) (port.Driver, error) { return dsdriver.NewDriver(d) },
		func(f port.ReportFormat) (port.Reporter, error) { return reporter.New(f) },
		func() ([]port.Rule, string, error) { return rule.BuildRules("") },
		func(s string) (string, error) { return s, nil },
		apptesting.NewNopLogger(), 20, 2000,
	)
	svc.SetNotifier(recorder)
	seedDataSource(t, st, "ds-notify", targetPath)

	cfg := port.DataSourceConfig{ID: "ds-notify", Name: "target", Dialect: port.DialectSQLite, DSN: targetPath}
	taskID, err := svc.RunConfig(ctx, cfg, port.ScanScope{}, "", "")
	if err != nil {
		t.Fatalf("执行扫描：%v", err)
	}

	// 等待异步事件送达
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		events := recorder.snapshot()
		if len(events) >= 1 {
			ev := events[0]
			if ev.Event != "scan.finished" {
				t.Fatalf("事件类型错误：%s", ev.Event)
			}
			if ev.TaskID != taskID || ev.Status != string(port.TaskStatusDone) {
				t.Fatalf("事件字段错误：taskId=%s status=%s", ev.TaskID, ev.Status)
			}
			if ev.DataSourceName != "target" {
				t.Fatalf("实例名应为可读名称，实际 %q", ev.DataSourceName)
			}
			if ev.Summary.HitColumnCount <= 0 {
				t.Fatalf("事件摘要应含命中字段数：%+v", ev.Summary)
			}
			// 任务状态已落库
			task, gerr := st.GetTask(ctx, taskID)
			if gerr != nil || task.Status != port.TaskStatusDone {
				t.Fatalf("任务状态错误：%v %+v", gerr, task)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("3 秒内未收到告警事件")
}

// TestNotifyTaskFinishedPanicRecovered 通知器 panic 被恢复，任务照常完成。
func TestNotifyTaskFinishedPanicRecovered(t *testing.T) {
	ctx := context.Background()
	targetPath := setupTwoTableDB(t)
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(
		st,
		func(d port.Dialect) (port.Driver, error) { return dsdriver.NewDriver(d) },
		func(f port.ReportFormat) (port.Reporter, error) { return reporter.New(f) },
		func() ([]port.Rule, string, error) { return rule.BuildRules("") },
		func(s string) (string, error) { return s, nil },
		apptesting.NewNopLogger(), 20, 2000,
	)
	svc.SetNotifier(panicNotifier{})
	seedDataSource(t, st, "ds-notify", targetPath)

	cfg := port.DataSourceConfig{ID: "ds-notify", Name: "target", Dialect: port.DialectSQLite, DSN: targetPath}
	taskID, err := svc.RunConfig(ctx, cfg, port.ScanScope{}, "", "")
	if err != nil {
		t.Fatalf("通知器崩溃不应影响扫描：%v", err)
	}
	task, gerr := st.GetTask(ctx, taskID)
	if gerr != nil || task.Status != port.TaskStatusDone {
		t.Fatalf("任务状态错误：%v %+v", gerr, task)
	}
}
