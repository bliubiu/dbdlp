package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"dbdlp/internal/application/scan"
	apptesting "dbdlp/internal/application/testing"
	"dbdlp/internal/domain/port"
	"dbdlp/internal/domain/rule"
	dsdriver "dbdlp/internal/infrastructure/datasource"
	"dbdlp/internal/infrastructure/reporter"
)

// 本文件覆盖 POST /api/v1/tasks 批量发起（dataSourceIds）行为：受理、跳过与默认并发数。

// insertBatchDataSource 写入一条指向 SQLite 目标库的数据源（名称唯一，凭据为真实密文）。
func insertBatchDataSource(t *testing.T, env *testEnv, id, target string) {
	t.Helper()
	dsnEnc, err := env.cipher.Encrypt(target, port.AlgAES256GCM)
	if err != nil {
		t.Fatalf("加密 DSN 失败：%v", err)
	}
	now := port.NowText()
	if _, ierr := env.store.DB().Exec(`INSERT INTO data_source
		(id,name,dialect,host_enc,port,service_name,username,password_enc,dsn_enc,include_schemas,exclude_tables,exclude_columns,
		 conn_max_open,conn_max_idle,conn_timeout_ms,query_timeout_ms,last_test_at,last_test_ok,enabled,remark,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, "sqlite-"+id, "sqlite", "", 0, "", "ro_scan", "", dsnEnc,
		"", "", "", 1, 1, 10000, 30000, now, 1, 1, "", now, now); ierr != nil {
		t.Fatalf("写入测试数据源失败：%v", ierr)
	}
}

// TestCreateTaskBatch_受理与默认并发数 批量发起两个 SQLite 数据源：
// 期望 200 且 accepted 含两个数据源、parallel 取默认 3，任务后台创建并执行完成。
func TestCreateTaskBatch_受理与默认并发数(t *testing.T) {
	env := newTestEnv(t)
	insertBatchDataSource(t, env, "ds-batch-1", setupRetryTargetDB(t))
	insertBatchDataSource(t, env, "ds-batch-2", setupRetryTargetDB(t))
	setupBatchScanService(t, env)
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/tasks", token,
		map[string]any{"dataSourceIds": []string{"ds-batch-1", "ds-batch-2"}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("批量发起期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
	resp := decodeResp(t, body)
	data, _ := resp.Data.(map[string]any)
	accepted, _ := data["accepted"].([]any)
	if len(accepted) != 2 {
		t.Fatalf("期望受理 2 个数据源，实际 %v（%s）", accepted, string(body))
	}
	if data["parallel"] != float64(scan.DefaultBatchParallel) {
		t.Fatalf("未传 parallel 时期望默认并发数 %d，实际 %v", scan.DefaultBatchParallel, data["parallel"])
	}
	// 后台任务最终落库：等待两个任务出现并进入终态（SQLite 本地目标库，通常秒级完成）。
	ctx := context.Background()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tasks, err := env.store.ListTasks(ctx, port.TaskFilter{Page: 1, Limit: 50})
		if err != nil {
			t.Fatalf("查询任务列表失败：%v", err)
		}
		if len(tasks.Items) >= 2 && allTerminal(tasks.Items) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("10 秒内未出现 2 个终态任务")
}

// TestCreateTaskBatch_跳过明细 运行互斥与不存在的数据源被逐条跳过，不阻断其余受理。
func TestCreateTaskBatch_跳过明细(t *testing.T) {
	env := newTestEnv(t)
	insertBatchDataSource(t, env, "ds-ok", setupRetryTargetDB(t))
	setupBatchScanService(t, env)
	token := env.login(t)

	// 预置一个运行中任务：使 ds-busy 命中运行互斥
	if err := env.store.CreateTask(context.Background(), port.ScanTask{
		ID: "task-busy", DataSourceID: "ds-busy", Status: port.TaskStatusRunning,
		RuleVersion: "v1", SampleRows: 20,
	}); err != nil {
		t.Fatalf("预置运行中任务失败：%v", err)
	}

	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/tasks", token,
		map[string]any{"dataSourceIds": []string{"ds-ok", "ds-busy", "ds-ghost", "", "ds-ok"}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("批量发起期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
	resp := decodeResp(t, body)
	data, _ := resp.Data.(map[string]any)
	accepted, _ := data["accepted"].([]any)
	if len(accepted) != 1 || accepted[0] != "ds-ok" {
		t.Fatalf("期望仅受理 ds-ok，实际 %v（%s）", accepted, string(body))
	}
	skipped, _ := data["skipped"].([]any)
	if len(skipped) != 2 {
		t.Fatalf("期望跳过 2 个（运行中＋不存在），实际 %v（%s）", skipped, string(body))
	}
	for _, item := range skipped {
		m, _ := item.(map[string]any)
		if m["reason"] == "" {
			t.Fatalf("跳过项缺少中文原因：%v", m)
		}
	}
}

// TestCreateTaskBatch_参数校验 并发数越界、数量超限与字段互斥须被拒绝。
func TestCreateTaskBatch_参数校验(t *testing.T) {
	env := newTestEnv(t)
	setupBatchScanService(t, env)
	token := env.login(t)

	cases := []struct {
		name string
		body map[string]any
	}{
		{"并发数越界", map[string]any{"dataSourceIds": []string{"ds-1"}, "parallel": 9}},
		{"并发数过小", map[string]any{"dataSourceIds": []string{"ds-1"}, "parallel": 0, "forceInvalid": true}},
		{"字段互斥", map[string]any{"dataSourceId": "ds-1", "dataSourceIds": []string{"ds-1"}}},
		{"全部为空标识", map[string]any{"dataSourceIds": []string{"", "  "}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "并发数过小" {
				c.body["parallel"] = -1
			}
			res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/tasks", token, c.body)
			if res.StatusCode != http.StatusBadRequest {
				t.Fatalf("%s 期望 HTTP 400，实际 %d（%s）", c.name, res.StatusCode, string(body))
			}
		})
	}
}

// setupBatchScanService 注入真实 scan.Service（SQLite 方言驱动，目标库为本地文件）。
func setupBatchScanService(t *testing.T, env *testEnv) {
	t.Helper()
	env.server.scanSvc = scan.NewService(
		env.store,
		func(d port.Dialect) (port.Driver, error) { return dsdriver.NewDriver(d) },
		func(f port.ReportFormat) (port.Reporter, error) { return reporter.New(f) },
		func() ([]port.Rule, string, error) { return rule.BuildRules("") },
		env.cipher.Decrypt,
		apptesting.NewNopLogger(), 20, 2000,
	)
}

// allTerminal 判断任务切片是否全部处于终态。
func allTerminal(tasks []port.ScanTask) bool {
	for _, task := range tasks {
		switch task.Status {
		case port.TaskStatusDone, port.TaskStatusFailed, port.TaskStatusPartial:
		default:
			return false
		}
	}
	return true
}
