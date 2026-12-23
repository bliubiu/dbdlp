package webhook_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"dbdlp/internal/domain/port"
	"dbdlp/internal/infrastructure/notify/webhook"
)

// TestWebhookNotifier webhook 告警器：终态事件 POST JSON 载荷、
// 阈值判定（未达标不推送）、URL 为空不启用、端点非 2xx 不报错。
func TestWebhookNotifier(t *testing.T) {
	var received atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("期望 POST，实际 %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("Content-Type 错误：%s", ct)
		}
		var event port.NotifyEvent
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Errorf("解析载荷失败：%v", err)
		}
		if event.Event != "scan.finished" || event.TaskID != "task-1" {
			t.Errorf("载荷字段错误：%+v", event)
		}
		w.WriteHeader(http.StatusOK)
		received.Add(1)
	}))
	defer srv.Close()

	// 1）阈值 0：每次完成都通知
	n := webhook.NewNotifier(srv.URL, 2000, 0, 0, nil)
	if n == nil {
		t.Fatal("URL 非空时通知器不应为 nil")
	}
	n.Notify(port.NotifyEvent{Event: "scan.finished", TaskID: "task-1",
		Status: "done", Summary: port.TaskSummary{HitColumnCount: 1}})
	waitFor(t, &received, 1, "阈值 0 应每次通知")

	// 2）阈值判定：命中字段数未达标不推送
	n2 := webhook.NewNotifier(srv.URL, 2000, 10, 0, nil)
	n2.Notify(port.NotifyEvent{Event: "scan.finished", TaskID: "task-1",
		Status: "done", Summary: port.TaskSummary{HitColumnCount: 3}})
	waitFor(t, &received, 1, "未达阈值不应推送")
	// 达到命中阈值
	n2.Notify(port.NotifyEvent{Event: "scan.finished", TaskID: "task-1",
		Status: "partial", Summary: port.TaskSummary{HitColumnCount: 12, FailedCount: 1}})
	waitFor(t, &received, 2, "达到命中阈值应推送")
	// 达到失败表阈值
	n3 := webhook.NewNotifier(srv.URL, 2000, 0, 2, nil)
	n3.Notify(port.NotifyEvent{Event: "scan.finished", TaskID: "task-1",
		Status: "partial", Summary: port.TaskSummary{FailedCount: 2}})
	waitFor(t, &received, 3, "达到失败表阈值应推送")

	// 3）URL 为空：返回 nil（未启用）
	if webhook.NewNotifier("", 1000, 0, 0, nil) != nil {
		t.Fatal("URL 为空应返回 nil")
	}

	// 4）不可达端点：静默失败不 panic
	bad := webhook.NewNotifier("http://127.0.0.1:1/no-such", 300, 0, 0, nil)
	bad.Notify(port.NotifyEvent{Event: "scan.finished", TaskID: "task-1"})
}

// waitFor 轮询等待计数达到期望值（通知为异步送达）。
func waitFor(t *testing.T, counter *atomic.Int32, want int32, why string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if counter.Load() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s：2 秒内计数 %d 未达到 %d", why, counter.Load(), want)
}
