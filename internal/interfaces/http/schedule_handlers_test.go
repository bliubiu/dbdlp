package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

// stubScheduler 调度器替身（满足 ScheduleRunner 生命周期接口）。
type stubScheduler struct{}

func (stubScheduler) Start() {}
func (stubScheduler) Stop()  {}

// TestScheduleEndpoints 定时扫描计划端点：CRUD、参数校验、启停与立即触发。
func TestScheduleEndpoints(t *testing.T) {
	env := newTestEnv(t)
	env.server.scheduleSvc = stubScheduler{}
	insertSQLiteDataSource(t, env, "ds-sched", setupRetryTargetDB(t))
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/schedules", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("读取计划列表失败，实际 %d：%s", res.StatusCode, string(body))
	}

	// 1）创建：合法请求
	res, body = doRequest(t, env.handler, http.MethodPost, "/api/v1/schedules", token, map[string]any{
		"name": "夜间全量", "dataSourceIds": []string{"ds-sched"}, "parallel": 2,
		"cronExpr": "02:00", "enabled": true,
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("创建计划失败：%d %s", res.StatusCode, string(body))
	}
	created := decodeResp(t, body).Data.(map[string]any)
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("创建计划未返回 id：%s", string(body))
	}
	if created["nextRunAt"] == "" {
		t.Fatal("创建计划应计算首次触发时间")
	}

	// 2）创建：非法周期表达式
	res, _ = doRequest(t, env.handler, http.MethodPost, "/api/v1/schedules", token, map[string]any{
		"name": "坏计划", "dataSourceIds": []string{"ds-sched"}, "cronExpr": "每周一 08:00", "enabled": true,
	})
	if res.StatusCode == http.StatusOK {
		t.Fatal("非法周期表达式应被拒绝")
	}

	// 3）列表
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/schedules", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("读取计划列表失败：%d %s", res.StatusCode, string(body))
	}
	var payload struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("解析列表失败：%v", err)
	}
	if len(payload.Data) != 1 {
		t.Fatalf("期望 1 条计划，实际 %d", len(payload.Data))
	}

	// 4）启停（局部更新）
	res, body = doRequest(t, env.handler, http.MethodPatch, "/api/v1/schedules/"+id, token,
		map[string]any{"enabled": false})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("启停计划失败：%d %s", res.StatusCode, string(body))
	}
	updated := decodeResp(t, body).Data.(map[string]any)
	if updated["enabled"] != false {
		t.Fatalf("计划应已停用：%v", updated["enabled"])
	}

	// 5）删除
	res, _ = doRequest(t, env.handler, http.MethodDelete, "/api/v1/schedules/"+id, token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("删除计划失败：%d", res.StatusCode)
	}
	res, _ = doRequest(t, env.handler, http.MethodGet, "/api/v1/schedules", token, nil)
	_ = json.Unmarshal(body, &payload)
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/schedules", token, nil)
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("解析列表失败：%v", err)
	}
	if len(payload.Data) != 0 {
		t.Fatalf("删除后列表应为空，实际 %d", len(payload.Data))
	}

	// 6）未鉴权访问
	res, _ = doRequest(t, env.handler, http.MethodGet, "/api/v1/schedules", "", nil)
	if res.StatusCode == http.StatusOK {
		t.Fatal("未登录应被拒绝")
	}
}
