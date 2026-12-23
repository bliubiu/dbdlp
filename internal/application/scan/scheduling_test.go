// scheduling_test.go 低峰窗口判断单测。
package scan

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestInLowPeakWindow(t *testing.T) {
	mk := func(h, m int) time.Time { return time.Date(2026, 11, 14, h, m, 0, 0, time.Local) }
	cases := []struct {
		name   string
		window string
		now    time.Time
		want   bool
	}{
		{"窗口内-常规", "09:00-18:00", mk(12, 0), true},
		{"窗口外-常规", "09:00-18:00", mk(20, 0), false},
		{"跨午夜-深夜内", "22:00-06:00", mk(23, 30), true},
		{"跨午夜-凌晨内", "22:00-06:00", mk(5, 59), true},
		{"跨午夜-白日外", "22:00-06:00", mk(12, 0), false},
		{"边界-起点含", "22:00-06:00", mk(22, 0), true},
		{"边界-终点排他", "22:00-06:00", mk(6, 0), false},
		{"非法窗口-不限", "abc-def", mk(12, 0), true},
		{"空窗口-不限", "", mk(12, 0), true},
	}
	for _, c := range cases {
		if got := inLowPeakWindow(c.now, c.window); got != c.want {
			t.Errorf("%s：期望 %v，got %v", c.name, c.want, got)
		}
	}
}

func TestParseHM(t *testing.T) {
	if v, err := parseHM("22:05"); err != nil || v != 22*60+5 {
		t.Errorf("解析错误：%v %v", v, err)
	}
	for _, bad := range []string{"", "22", "24:00", "12:60", "ab:cd", "12:"} {
		if _, err := parseHM(bad); err == nil {
			t.Errorf("期望拒绝：%q", bad)
		}
	}
}

// TestWaitLowPeakWindow 低峰窗口等待：空/非法窗口立即返回；窗口外可被取消，避免任务无限阻塞。
func TestWaitLowPeakWindow(t *testing.T) {
	svc := &Service{}
	if err := svc.waitLowPeakWindow(context.Background(), ""); err != nil {
		t.Fatalf("空窗口应立即返回：%v", err)
	}
	if err := svc.waitLowPeakWindow(context.Background(), "非法窗口"); err != nil {
		t.Fatalf("非法窗口应视为不限低峰：%v", err)
	}
	now := time.Now()
	startH := (now.Hour() + 2) % 24
	endH := (startH + 1) % 24
	window := fmt.Sprintf("%02d:00-%02d:00", startH, endH)
	if inLowPeakWindow(now, window) {
		t.Skipf("当前时间恰在测试窗口 %s 内，跳过取消等待断言", window)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := svc.waitLowPeakWindow(ctx, window); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("窗口外等待应随上下文取消返回 DeadlineExceeded，实际 %v", err)
	}
}
