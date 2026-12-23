package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"dbdlp/internal/domain/port"
)

// TestCompareReports 基线对比端点：diff 两次终态任务的字段台账，
// 输出新增敏感列、风险升级、已整改三类清单（含跨类列键与升级判定）。
func TestCompareReports(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t)
	ctx := context.Background()
	now := port.NowText()

	insertTask := func(id string) {
		if _, err := env.store.DB().Exec(`INSERT INTO scan_task
			(id,data_source_id,status,rule_version,sample_rows,batch_size,concurrency,triggered_by,created_at,updated_at)
			VALUES (?, 'ds-1', 'done', 'rv1', 20, 200, 2, 'admin', ?, ?)`, id, now, now); err != nil {
			t.Fatalf("预置任务失败：%v", err)
		}
	}
	insertTask("task-base")
	insertTask("task-target")

	mk := func(id, task, col, risk string) port.ColumnFinding {
		return port.ColumnFinding{
			ID: id, TaskID: task, DataSourceID: "ds-1", ColumnMetaID: "cm-" + col,
			SchemaName: "app", TableName: "t_user", ColumnName: col,
			SensitiveTypes: []string{"MOBILE_PHONE"}, SampleTotal: 20, SampleHit: 10,
			HitRatio: 0.5, RiskLevel: risk, ReviewStatus: "pending", CreatedAt: now, UpdatedAt: now,
		}
	}
	// 基线：mobile(high)、old(high)；目标：mobile 升级为无→消失演示已整改、
	// 剩余：mobile2 新增、idcard 风险升级、old 已整改
	base := []port.ColumnFinding{
		mk("f-b1", "task-base", "mobile", string(port.RiskHigh)),
		mk("f-b2", "task-base", "old_col", string(port.RiskMedium)),
		mk("f-b3", "task-base", "idcard", string(port.RiskMedium)),
	}
	target := []port.ColumnFinding{
		mk("f-t1", "task-target", "mobile2", string(port.RiskHigh)),
		mk("f-t2", "task-target", "idcard", string(port.RiskHigh)),
	}
	if err := env.store.SaveFindings(ctx, base); err != nil {
		t.Fatalf("预置基线台账失败：%v", err)
	}
	if err := env.store.SaveFindings(ctx, target); err != nil {
		t.Fatalf("预置目标台账失败：%v", err)
	}

	// 1）正常对比
	res, body := doRequest(t, env.handler, http.MethodGet,
		"/api/v1/reports/compare?baseTaskId=task-base&targetTaskId=task-target", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("对比期望 200，实际 %d：%s", res.StatusCode, string(body))
	}
	var payload struct {
		Data struct {
			Added []struct {
				ColumnName string `json:"columnName"`
			} `json:"added"`
			Escalated []struct {
				ColumnName    string `json:"columnName"`
				PrevRiskLevel string `json:"prevRiskLevel"`
				RiskLevel     string `json:"riskLevel"`
			} `json:"escalated"`
			Resolved []struct {
				ColumnName string `json:"columnName"`
			} `json:"resolved"`
			Summary struct {
				Added     int `json:"added"`
				Escalated int `json:"escalated"`
				Resolved  int `json:"resolved"`
			} `json:"summary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("解析响应失败：%v", err)
	}
	d := payload.Data
	if d.Summary.Added != 1 || len(d.Added) == 0 || d.Added[0].ColumnName != "mobile2" {
		t.Fatalf("新增敏感列判定错误：%+v", d.Added)
	}
	if d.Summary.Escalated != 1 || len(d.Escalated) == 0 ||
		d.Escalated[0].ColumnName != "idcard" ||
		d.Escalated[0].PrevRiskLevel != string(port.RiskMedium) ||
		d.Escalated[0].RiskLevel != string(port.RiskHigh) {
		t.Fatalf("风险升级判定错误：%+v", d.Escalated)
	}
	if d.Summary.Resolved != 2 || len(d.Resolved) != 2 {
		t.Fatalf("已整改判定错误（期望 mobile 与 old_col 两列）：%+v", d.Resolved)
	}

	// 2）参数校验：同任务、缺参、非终态
	for _, tc := range []struct{ url, why string }{
		{"/api/v1/reports/compare?baseTaskId=task-base&targetTaskId=task-base", "同任务"},
		{"/api/v1/reports/compare?baseTaskId=task-base", "缺目标任务"},
		{"/api/v1/reports/compare?baseTaskId=no-such&targetTaskId=task-target", "基线不存在"},
	} {
		res, _ := doRequest(t, env.handler, http.MethodGet, tc.url, token, nil)
		if res.StatusCode == http.StatusOK {
			t.Fatalf("%s 场景期望非 200", tc.why)
		}
	}
}

// TestCompareReportsEmptyLists 两次完全一致的任务对比时，三清单必须输出 [] 而非 null，
// 否则前端读取 items.length 会抛异常。
func TestCompareReportsEmptyLists(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t)
	ctx := context.Background()
	now := port.NowText()
	for _, id := range []string{"task-a", "task-b"} {
		if _, err := env.store.DB().Exec(`INSERT INTO scan_task
			(id,data_source_id,status,rule_version,sample_rows,batch_size,concurrency,triggered_by,created_at,updated_at)
			VALUES (?, 'ds-1', 'done', 'rv1', 20, 200, 2, 'admin', ?, ?)`, id, now, now); err != nil {
			t.Fatalf("预置任务失败：%v", err)
		}
	}
	for _, task := range []string{"task-a", "task-b"} {
		if err := env.store.SaveFindings(ctx, []port.ColumnFinding{{
			ID: "f-" + task, TaskID: task, DataSourceID: "ds-1", ColumnMetaID: "cm-mobile",
			SchemaName: "app", TableName: "t_user", ColumnName: "mobile",
			SensitiveTypes: []string{"MOBILE_PHONE"}, SampleTotal: 20, SampleHit: 10,
			HitRatio: 0.5, RiskLevel: string(port.RiskHigh), ReviewStatus: "pending", CreatedAt: now, UpdatedAt: now,
		}}); err != nil {
			t.Fatalf("预置台账失败：%v", err)
		}
	}
	res, body := doRequest(t, env.handler, http.MethodGet,
		"/api/v1/reports/compare?baseTaskId=task-a&targetTaskId=task-b", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("对比期望 200，实际 %d：%s", res.StatusCode, string(body))
	}
	var payload struct {
		Data struct {
			Added     json.RawMessage `json:"added"`
			Escalated json.RawMessage `json:"escalated"`
			Resolved  json.RawMessage `json:"resolved"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("解析响应失败：%v", err)
	}
	for name, raw := range map[string]json.RawMessage{
		"added": payload.Data.Added, "escalated": payload.Data.Escalated, "resolved": payload.Data.Resolved,
	} {
		if string(raw) != "[]" {
			t.Fatalf("%s 期望 []，实际 %s", name, string(raw))
		}
	}
}
