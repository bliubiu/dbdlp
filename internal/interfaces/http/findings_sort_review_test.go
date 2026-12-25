package httpapi

import (
	"net/http"
	"testing"

	"dbdlp/internal/domain/port"
)

// 本文件验证结果台账的服务端排序与复核流程：
// 排序列白名单/权重排序；复核结论提交后复核状态更新、复核记录按 camelCase 返回。

func seedFindingsForSort(t *testing.T, env *testEnv) {
	t.Helper()
	env.insertDataSource(t, "ds-1", "ORA-PROD", "192.168.10.3")
	now := port.NowText()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := env.store.DB().Exec(query, args...); err != nil {
			t.Fatalf("写入测试数据失败：%v（SQL：%s）", err, query)
		}
	}
	exec(`INSERT INTO scan_task (id,data_source_id,status,rule_version,low_peak_window,triggered_by,created_at,updated_at)
		VALUES ('t-1','ds-1','done','v1','','admin',?,?)`, now, now)
	rows := []struct {
		id, schema, table, column, sens, conf, risk, review, updated string
		hitRatio                                                     float64
	}{
		{"f1", "S1", "T2", "A", "MOBILE_PHONE", "high", "high", "confirmed", "2026-01-03", 0.99},
		{"f2", "S2", "T1", "B", "FIXED_PHONE", "low", "pending_review", "pending_review", "2026-01-02", 0.90},
		{"f3", "S3", "T3", "C", "EMAIL", "medium", "medium", "pending", "2026-01-01", 0.95},
	}
	for _, r := range rows {
		exec(`INSERT INTO finding_column
			(id,task_id,column_meta_id,data_source_id,schema_name,table_name,column_name,data_type,column_comment,
			 sensitive_types,sample_total,sample_hit,hit_ratio,verify_passed,confidence,storage_form,risk_level,review_status,sample_masked,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,20,20,?,1,?,?,?,?,?,?,?)`,
			r.id, "t-1", "cm-"+r.id, "ds-1", r.schema, r.table, r.column, "VARCHAR", "",
			r.sens, r.hitRatio, r.conf, "plaintext", r.risk, r.review, "masked-sample", now, r.updated)
	}
}

func listFindingIDs(t *testing.T, env *testEnv, token, query string) []string {
	t.Helper()
	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/findings?"+query, token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("查询台账期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	data, _ := decodeResp(t, body).Data.(map[string]any)
	items, _ := data["items"].([]any)
	ids := make([]string, 0, len(items))
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		id, _ := item["id"].(string)
		ids = append(ids, id)
	}
	return ids
}

func equalIDs(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestFindingsSort 结果台账服务端排序：数值/权重列按正确顺序返回。
func TestFindingsSort(t *testing.T) {
	env := newTestEnv(t)
	seedFindingsForSort(t, env)
	token := env.login(t)

	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"命中率降序", "sort=hitRatio&order=desc", []string{"f1", "f3", "f2"}},
		{"风险权重降序", "sort=riskLevel&order=desc", []string{"f1", "f3", "f2"}},
		{"置信度权重降序", "sort=confidence&order=desc", []string{"f1", "f3", "f2"}},
		{"最后扫描升序", "sort=updatedAt&order=asc", []string{"f3", "f2", "f1"}},
		{"表名升序", "sort=tableName&order=asc", []string{"f2", "f1", "f3"}},
		{"复核状态升序", "sort=reviewStatus&order=asc", []string{"f2", "f3", "f1"}},
		{"非法排序列回落默认", "sort=1%3BDROP%20TABLE%20finding_column&order=desc", []string{"f1", "f3", "f2"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := listFindingIDs(t, env, token, c.query)
			if !equalIDs(got, c.want...) {
				t.Fatalf("排序结果期望 %v，实际 %v", c.want, got)
			}
		})
	}
}

// TestFindingsReviewFlow 复核闭环：提交结论 → 复核状态更新 → 复核记录 camelCase 返回；
// 待复核筛选兼容 pending/pending_review 两种历史状态。
func TestFindingsReviewFlow(t *testing.T) {
	env := newTestEnv(t)
	seedFindingsForSort(t, env)
	token := env.login(t)

	// 待复核筛选应同时命中 pending 与 pending_review
	got := listFindingIDs(t, env, token, "reviewStatus=pending")
	if !equalIDs(got, "f3", "f2") {
		t.Fatalf("待复核筛选期望 f3/f2，实际 %v", got)
	}

	// 提交复核结论
	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/reviews", token, map[string]any{
		"findingId": "f3", "conclusion": "confirmed", "comment": "确认敏感",
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("提交复核期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	parsed := decodeResp(t, body)
	if parsed.Code != CodeOK {
		t.Fatalf("提交复核期望 code=0，实际 %d（%s）", parsed.Code, body)
	}
	data, _ := parsed.Data.(map[string]any)
	if id, _ := data["id"].(string); id == "" {
		t.Fatalf("提交复核响应缺少复核记录 id：%v", data)
	}

	// 字段台账复核状态已更新
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/findings/f3", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("查询字段详情期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	finding, _ := decodeResp(t, body).Data.(map[string]any)
	if finding["reviewStatus"] != "confirmed" {
		t.Fatalf("复核后 reviewStatus 应为 confirmed，实际 %v", finding["reviewStatus"])
	}

	// 复核记录按 camelCase 返回，修复此前 PascalCase 导致前端取不到值
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/reviews?findingId=f3", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("查询复核记录期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	reviewData, _ := decodeResp(t, body).Data.(map[string]any)
	items, _ := reviewData["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("复核记录期望 1 条，实际 %d", len(items))
	}
	item, _ := items[0].(map[string]any)
	if item["findingId"] != "f3" || item["conclusion"] != "confirmed" ||
		item["reviewer"] != "admin" || item["comment"] != "确认敏感" {
		t.Fatalf("复核记录字段不符（需 camelCase）：%v", item)
	}
	if _, ok := item["reviewedAt"].(string); !ok {
		t.Fatalf("复核记录缺少 reviewedAt：%v", item)
	}

	// 已确认的字段不再出现在待复核筛选结果中
	got = listFindingIDs(t, env, token, "reviewStatus=pending")
	if !equalIDs(got, "f2") {
		t.Fatalf("复核后待复核筛选期望仅 f2，实际 %v", got)
	}

	// 非法结论仍被拒绝
	res, body = doRequest(t, env.handler, http.MethodPost, "/api/v1/reviews", token, map[string]any{
		"findingId": "f2", "conclusion": "ignored", "comment": "忽略",
	})
	if parsed := decodeResp(t, body); parsed.Code != CodeInvalidParam {
		t.Fatalf("非法复核结论期望 code=1001，实际 %d（%s）", parsed.Code, body)
	}
}
