// Package webhook 任务完成 webhook 告警：POST JSON 载荷到配置的 URL。
// 通知失败仅记日志（WARN），绝不阻断扫描任务本身。
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"dbdlp/internal/domain/port"
)

// Notifier webhook 告警器，满足 port.Notifier。
type Notifier struct {
	URL            string
	Timeout        time.Duration
	Client         *http.Client
	Logger         port.Logger
	// HighFindingsThreshold 命中字段数 ≥ 该值时通知（0 表示每次完成均通知）。
	HighFindingsThreshold int
	// FailedTablesThreshold 失败表数 ≥ 该值时通知（0 表示不按失败数触发）。
	FailedTablesThreshold int
}

// NewNotifier 构建 webhook 告警器；url 为空返回 nil（未启用）。
func NewNotifier(url string, timeoutMs, highFindingsThreshold, failedTablesThreshold int, logger port.Logger) *Notifier {
	if url == "" {
		return nil
	}
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	return &Notifier{
		URL:                   url,
		Timeout:               time.Duration(timeoutMs) * time.Millisecond,
		Logger:                logger,
		HighFindingsThreshold: highFindingsThreshold,
		FailedTablesThreshold: failedTablesThreshold,
	}
}

// shouldNotify 阈值判定：命中字段数或失败表数达到阈值即触发。
func (n *Notifier) shouldNotify(event port.NotifyEvent) bool {
	if n.HighFindingsThreshold <= 0 && n.FailedTablesThreshold <= 0 {
		return true
	}
	if n.HighFindingsThreshold > 0 && event.Summary.HitColumnCount >= n.HighFindingsThreshold {
		return true
	}
	if n.FailedTablesThreshold > 0 && event.Summary.FailedCount >= n.FailedTablesThreshold {
		return true
	}
	return false
}

// Notify 推送事件；任何失败仅记 WARN 日志。
func (n *Notifier) Notify(event port.NotifyEvent) {
	if n.URL == "" || !n.shouldNotify(event) {
		return
	}
	payload, err := json.Marshal(event)
	if err != nil {
		n.warn("告警报文序列化失败", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), n.Timeout)
	defer cancel()
	client := n.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.URL, bytes.NewReader(payload))
	if err != nil {
		n.warn("告警请求构建失败", err)
		return
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := client.Do(req)
	if err != nil {
		n.warn("告警推送失败", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		n.warn(fmt.Sprintf("告警端点返回非 2xx：%d", resp.StatusCode), nil)
	}
}

func (n *Notifier) warn(msg string, err error) {
	if n.Logger == nil {
		return
	}
	fields := []port.Field{{Key: "模块", Value: "notify"}}
	if err != nil {
		fields = append(fields, port.Field{Key: "原因", Value: err.Error()})
	}
	n.Logger.Warn(context.Background(), msg, fields...)
}

var _ port.Notifier = (*Notifier)(nil)
