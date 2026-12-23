package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dbdlp/internal/application/datasource"
	"dbdlp/internal/application/scan"
	apptesting "dbdlp/internal/application/testing"
	"dbdlp/internal/domain/port"
	"dbdlp/internal/domain/rule"
	dsdriver "dbdlp/internal/infrastructure/datasource"
	"dbdlp/internal/infrastructure/reporter"
)

// setupSimpleTaskDB 建单表 SQLite 目标库（含 5 条可识别手机号）。
func setupSimpleTaskDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "target.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("打开目标库：%v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE USERS (ID INTEGER PRIMARY KEY, PHONE VARCHAR(20))`); err != nil {
		t.Fatalf("建表：%v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(`INSERT INTO USERS (ID,PHONE) VALUES (?,?)`, i+1, "1380000800"+string(rune('0'+i))); err != nil {
			t.Fatalf("插数：%v", err)
		}
	}
	return path
}

// TestP0_发起任务异步返回并持久化执行参数且自动生成报告：
// 页面提交的采样行数/批大小/并发度/低峰窗口必须落库到任务并实际生效，批大小收敛到采样行数。
func TestP0_发起任务异步返回并持久化执行参数且自动生成报告(t *testing.T) {
	env := newTestEnv(t)
	target := setupSimpleTaskDB(t)
	insertSQLiteDataSource(t, env, "ds-opt", target)
	env.server.scanSvc = scan.NewService(
		env.store,
		func(d port.Dialect) (port.Driver, error) { return dsdriver.NewDriver(d) },
		func(f port.ReportFormat) (port.Reporter, error) { return reporter.New(f) },
		func() ([]port.Rule, string, error) { return rule.BuildRules("") },
		env.cipher.Decrypt,
		apptesting.NewNopLogger(), 20, 2000,
	)
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"dataSourceId": "ds-opt", "sampleRows": 10, "batchSize": 50,
		"concurrency": 2, "lowPeakWindow": "22:00-22:00",
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("发起扫描期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
	resp := decodeResp(t, body)
	data, _ := resp.Data.(map[string]any)
	taskID, _ := data["taskId"].(string)
	if taskID == "" {
		t.Fatalf("发起扫描未返回 taskId：%s", string(body))
	}

	var view map[string]any
	var last []byte
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, last = doRequest(t, env.handler, http.MethodGet, "/api/v1/tasks/"+taskID, token, nil)
		view, _ = decodeResp(t, last).Data.(map[string]any)
		if view["status"] == "done" || view["status"] == "failed" || view["status"] == "partial" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if view["status"] != "done" {
		t.Fatalf("异步任务最终应为 done，实际 %v（%s）", view["status"], string(last))
	}
	if view["sampleRows"] != float64(10) || view["batchSize"] != float64(10) ||
		view["concurrency"] != float64(2) || view["lowPeakWindow"] != "22:00-22:00" || view["triggeredBy"] != "web" {
		t.Fatalf("任务执行参数落库不符：%v（%s）", view, string(last))
	}

	// 发起即自动导出 HTML 报告，产物文件必须存在。
	arts, aerr := env.store.ListReports(context.Background(), taskID, port.Pagination{Page: 1, Limit: 10})
	if aerr != nil {
		t.Fatalf("读取报告产物失败：%v", aerr)
	}
	if len(arts.Items) == 0 || arts.Items[0].Format != "html" {
		t.Fatalf("发起任务应自动生成 HTML 报告，实际 %+v", arts.Items)
	}
	if _, serr := os.Stat(arts.Items[0].FilePath); serr != nil {
		t.Fatalf("自动报告文件不存在 %s：%v", arts.Items[0].FilePath, serr)
	}
}

// TestP0_报告组装仅带当前任务复核且产物ID非空：不得混入其他任务复核记录，响应 artifactId 必须可回查。
func TestP0_报告组装仅带当前任务复核且产物ID非空(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	now := port.NowText()
	for _, tid := range []string{"task-a", "task-b"} {
		if err := env.store.CreateTask(ctx, port.ScanTask{ID: tid, DataSourceID: "ds-1", Status: port.TaskStatusDone, RuleVersion: "v1", SampleRows: 20}); err != nil {
			t.Fatalf("创建任务失败：%v", err)
		}
	}
	if err := env.store.SaveFindings(ctx, []port.ColumnFinding{
		{ID: "f-a", TaskID: "task-a", DataSourceID: "ds-1", TableName: "USERS", ColumnName: "PHONE", SampleTotal: 5, SampleHit: 5, HitRatio: 1, RiskLevel: "high"},
		{ID: "f-b", TaskID: "task-b", DataSourceID: "ds-1", TableName: "USERS", ColumnName: "PHONE", SampleTotal: 5, SampleHit: 5, HitRatio: 1, RiskLevel: "high"},
	}); err != nil {
		t.Fatalf("写入台账失败：%v", err)
	}
	for _, rid := range []string{"rv-a", "rv-b"} {
		fid := "f-a"
		if rid == "rv-b" {
			fid = "f-b"
		}
		if err := env.store.SaveReview(ctx, port.ReviewRecord{ID: rid, FindingID: fid, Reviewer: "admin", Conclusion: "confirm", Comment: "备注", ReviewedAt: now}); err != nil {
			t.Fatalf("写入复核记录失败：%v", err)
		}
	}
	bundle, berr := env.server.buildReportBundle(httptest.NewRequest(http.MethodGet, "/api/v1/reports", nil), "task-a")
	if berr != nil {
		t.Fatalf("组装报告数据包失败：%v", berr)
	}
	if len(bundle.Reviews) != 1 || bundle.Reviews[0].FindingID != "f-a" {
		t.Fatalf("报告复核记录应仅包含当前任务台账，实际 %+v", bundle.Reviews)
	}

	env.server.reporterFactory = func(f port.ReportFormat) (port.Reporter, error) { return reporter.New(f) }
	token := env.login(t)
	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/reports", token, map[string]any{
		"taskId": "task-a", "formats": []string{"json"},
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("生成报告期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
	resp := decodeResp(t, body)
	items, _ := resp.Data.([]any)
	if len(items) != 1 {
		t.Fatalf("应返回 1 个报告结果，实际 %v（%s）", resp.Data, string(body))
	}
	item, _ := items[0].(map[string]any)
	aid, _ := item["artifactId"].(string)
	if aid == "" {
		t.Fatalf("生成报告响应 artifactId 不应为空：%s", string(body))
	}
	if _, err := env.store.GetReportArtifact(ctx, aid); err != nil {
		t.Fatalf("应能按 artifactId 回查报告产物 %q：%v", aid, err)
	}
}

// dialectGuardDriver 连接测试仅允许 Dameng，用于验证修改数据库类型会触发重新测试。
type dialectGuardDriver struct {
	pingOKDriver
}

func (d dialectGuardDriver) Connect(_ context.Context, cfg port.DataSourceConfig) (port.ReadOnlyConn, error) {
	if cfg.Dialect != port.DialectDameng {
		return nil, errors.New("模拟切换数据库类型后连接失败")
	}
	return pingOKConn{}, nil
}

// TestP0_数据源创建原子落库且切换方言触发重测：
// 创建时 displayName/remark/enabled 一次落库；PATCH 切换 dialect 必须走连接测试，失败则配置保持原值。
func TestP0_数据源创建原子落库且切换方言触发重测(t *testing.T) {
	env := newTestEnv(t)
	env.server.dsSvc = datasource.NewService(
		env.store,
		func(port.Dialect) (port.Driver, error) { return dialectGuardDriver{}, nil },
		env.cipher, port.AlgAES256GCM, apptesting.NewNopLogger(),
	)
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/datasources", token, map[string]any{
		"displayName": "核心达梦", "dialect": "dameng", "host": "10.0.0.5", "port": 5236,
		"username": "sysdba", "password": "pwd", "remark": "生产核心库", "enabled": false,
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("创建数据源期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
	data, _ := decodeResp(t, body).Data.(map[string]any)
	id, _ := data["id"].(string)
	ds, err := env.store.GetDataSource(context.Background(), id)
	if err != nil {
		t.Fatalf("读取数据源失败：%v", err)
	}
	if ds.DisplayName != "核心达梦" || ds.Remark != "生产核心库" || ds.Enabled {
		t.Fatalf("创建时实例名称/备注/启用状态应一次落库，实际 displayName=%q remark=%q enabled=%v", ds.DisplayName, ds.Remark, ds.Enabled)
	}

	// 修改数据库类型：必须触发连接测试并因失败被拒绝。
	res, body = doRequest(t, env.handler, http.MethodPatch, "/api/v1/datasources/"+id, token, map[string]any{"dialect": "mysql"})
	if res.StatusCode == http.StatusOK {
		parsed := decodeResp(t, body)
		if parsed.Code == CodeOK {
			t.Fatalf("切换数据库类型未触发连接测试，配置被错误保存：%s", string(body))
		}
	}
	after, err := env.store.GetDataSource(context.Background(), id)
	if err != nil {
		t.Fatalf("读取数据源失败：%v", err)
	}
	if after.Dialect != port.DialectDameng {
		t.Fatalf("连接测试失败后数据库类型应保持 dameng，实际 %s", after.Dialect)
	}

	// 不涉及凭据的修改仍可保存。
	res, body = doRequest(t, env.handler, http.MethodPatch, "/api/v1/datasources/"+id, token, map[string]any{"remark": "已更新备注", "enabled": true})
	if res.StatusCode != http.StatusOK || decodeResp(t, body).Code != CodeOK {
		t.Fatalf("修改备注/启用状态失败：%d（%s）", res.StatusCode, string(body))
	}
	after, _ = env.store.GetDataSource(context.Background(), id)
	if after.Remark != "已更新备注" || !after.Enabled {
		t.Fatalf("备注/启用状态更新未落库：%q enabled=%v", after.Remark, after.Enabled)
	}
}

// TestP0_历史报告与历史规则接口按任务规则版本快照复现：
// 当前规则变更后，历史任务的报告与历史版本规则查询仍返回任务当时保存的规则正文。
func TestP0_历史报告与历史规则接口按任务规则版本快照复现(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	oldRules := []port.Rule{{
		RuleID: "MOBILE_PHONE", SensitiveType: "MOBILE_PHONE", Enabled: true, Regex: `^1[3-9]\d{9}$`,
		Verifier: "mobile_segment", Threshold: 0.9,
	}}
	if err := env.store.SaveRuleSnapshot(ctx, "rules-old", oldRules); err != nil {
		t.Fatalf("保存旧规则快照失败：%v", err)
	}
	if err := env.store.CreateTask(ctx, port.ScanTask{
		ID: "task-old-rules", DataSourceID: "ds-1", Status: port.TaskStatusDone, RuleVersion: "rules-old", SampleRows: 20,
	}); err != nil {
		t.Fatalf("创建历史任务失败：%v", err)
	}
	env.server.rulesLoader = func() ([]port.Rule, string, error) {
		return []port.Rule{{
			RuleID: "MOBILE_PHONE", SensitiveType: "MOBILE_PHONE", Enabled: true, Regex: `^999\d+$`,
			Verifier: "luhn", Threshold: 0.1,
		}}, "rules-new", nil
	}

	bundle, err := env.server.buildReportBundle(httptest.NewRequest(http.MethodGet, "/api/v1/reports", nil), "task-old-rules")
	if err != nil {
		t.Fatalf("组装历史报告失败：%v", err)
	}
	if len(bundle.Rules) != 1 || bundle.Rules[0].Regex != oldRules[0].Regex ||
		bundle.Rules[0].Verifier != "mobile_segment" || bundle.Rules[0].Threshold != 0.9 {
		t.Fatalf("历史报告应使用任务规则版本快照，实际 %+v", bundle.Rules)
	}

	token := env.login(t)
	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/rules?version=rules-old", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("查询历史规则期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
	resp := decodeResp(t, body)
	if resp.Code != CodeOK {
		t.Fatalf("查询历史规则失败：%s", string(body))
	}
	data, _ := resp.Data.(map[string]any)
	items, _ := data["rules"].([]any)
	if len(items) != 1 {
		t.Fatalf("历史规则应返回 1 条，实际 %v（%s）", data["rules"], string(body))
	}
	got, _ := items[0].(map[string]any)
	if got["regex"] != oldRules[0].Regex || got["verifier"] != "mobile_segment" || got["threshold"] != float64(0.9) {
		t.Fatalf("历史规则接口应返回快照正文，实际 %v（%s）", got, string(body))
	}
}
