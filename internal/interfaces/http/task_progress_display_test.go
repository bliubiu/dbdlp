package httpapi

import (
	"context"
	"net/http"
	"testing"

	"dbdlp/internal/domain/port"
)

// 本文件验证任务详情与进度接口在运行中（summary 尚未落盘）的展示口径：
// 总表/总列用已落库元数据兜底，已完成表数取真实 done 断点数。

// seedRunningTaskWithProgress 写入运行中任务：2 张表、2 个字段，1 张表已完成断点、1 张表待扫描。
func seedRunningTaskWithProgress(t *testing.T, env *testEnv, taskID string) {
	t.Helper()
	ctx := context.Background()
	if err := env.store.CreateTask(ctx, port.ScanTask{
		ID: taskID, DataSourceID: "ds-1", Status: port.TaskStatusRunning, RuleVersion: "v1", TriggeredBy: "tester",
	}); err != nil {
		t.Fatalf("写入测试任务失败：%v", err)
	}
	now := port.NowText()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := env.store.DB().Exec(query, args...); err != nil {
			t.Fatalf("写入测试数据失败：%v（SQL：%s）", err, query)
		}
	}
	exec(`INSERT INTO schema_meta (id,task_id,data_source_id,schema_name,is_system,table_count,created_at,updated_at)
		VALUES (?,?,?,?,0,2,?,?)`, "sm-"+taskID, taskID, "ds-1", "APP", now, now)
	exec(`INSERT INTO table_meta (id,task_id,schema_meta_id,table_name,est_rows,created_at,updated_at)
		VALUES (?,?,?,?,0,?,?)`, "tm1-"+taskID, taskID, "sm-"+taskID, "T1", now, now)
	exec(`INSERT INTO table_meta (id,task_id,schema_meta_id,table_name,est_rows,created_at,updated_at)
		VALUES (?,?,?,?,0,?,?)`, "tm2-"+taskID, taskID, "sm-"+taskID, "T2", now, now)
	exec(`INSERT INTO column_meta (id,task_id,table_meta_id,column_name,data_type,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?)`, "cm1-"+taskID, taskID, "tm1-"+taskID, "C1", "VARCHAR", now, now)
	exec(`INSERT INTO column_meta (id,task_id,table_meta_id,column_name,data_type,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?)`, "cm2-"+taskID, taskID, "tm2-"+taskID, "C2", "VARCHAR", now, now)
	// T1 已完成、T2 仍在扫描（pending 断点不计完成）
	if err := env.store.SaveCheckpoint(ctx, port.ScanCheckpoint{
		TaskID: taskID, TableMetaID: "APP/T1", State: "done",
	}); err != nil {
		t.Fatalf("写入完成断点失败：%v", err)
	}
	if err := env.store.SaveCheckpoint(ctx, port.ScanCheckpoint{
		TaskID: taskID, TableMetaID: "APP/T2", State: "pending",
	}); err != nil {
		t.Fatalf("写入待扫描断点失败：%v", err)
	}
}

// TestTaskDetail_运行中总表数兜底：summary 为空时详情用元数据补齐总表/总列，已完成表取断点数。
func TestTaskDetail_运行中总表数兜底(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	seedRunningTaskWithProgress(t, env, "task-progress-1")

	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/tasks/task-progress-1", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("任务详情期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	data, _ := decodeResp(t, body).Data.(map[string]any)
	summary, _ := data["summary"].(map[string]any)
	if summary["totalTables"] != float64(2) || summary["doneTables"] != float64(1) {
		t.Fatalf("运行中详情期望 doneTables=1/totalTables=2，实际 %v/%v", summary["doneTables"], summary["totalTables"])
	}
	if summary["totalColumns"] != float64(2) {
		t.Fatalf("运行中详情期望 totalColumns=2，实际 %v", summary["totalColumns"])
	}
}

// TestTaskProgress_完成表数取断点：进度接口 doneTables 应为真实 done 断点数，而非元数据表数。
func TestTaskProgress_完成表数取断点(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	seedRunningTaskWithProgress(t, env, "task-progress-2")

	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/tasks/task-progress-2/progress", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("任务进度期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	data, _ := decodeResp(t, body).Data.(map[string]any)
	if data["doneTables"] != float64(1) || data["totalTables"] != float64(2) {
		t.Fatalf("进度期望 doneTables=1/totalTables=2，实际 %v/%v", data["doneTables"], data["totalTables"])
	}
}
