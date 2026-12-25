package httpapi

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"dbdlp/internal/domain/port"
)

// 本文件验证扫描任务与报告产物的删除管理：
// 任务删除级联清理产出并回收报告文件；运行中任务拒绝删除；报告删除同时清理记录与磁盘文件。

// countTaskRows 统计指定任务在某个 task_id 关联表中的行数。
func countTaskRows(t *testing.T, env *testEnv, table, taskID string) int {
	t.Helper()
	var n int
	if err := env.store.DB().QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE task_id=?`, taskID).Scan(&n); err != nil {
		t.Fatalf("统计 %s 行数失败：%v", table, err)
	}
	return n
}

// seedTaskWithOutputs 写入一条带完整产出的任务（元数据、台账、命中、复核、断点、报告文件与记录）。
func seedTaskWithOutputs(t *testing.T, env *testEnv, taskID string, status port.TaskStatus) (reportID, reportFile string) {
	t.Helper()
	ctx := context.Background()
	if err := env.store.CreateTask(ctx, port.ScanTask{
		ID: taskID, DataSourceID: "ds-1", Status: status, RuleVersion: "v1", TriggeredBy: "tester",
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
		VALUES (?,?,?,?,0,1,?,?)`, "sm-"+taskID, taskID, "ds-1", "APP", now, now)
	exec(`INSERT INTO table_meta (id,task_id,schema_meta_id,table_name,est_rows,created_at,updated_at)
		VALUES (?,?,?,?,0,?,?)`, "tm-"+taskID, taskID, "sm-"+taskID, "USERS", now, now)
	exec(`INSERT INTO column_meta (id,task_id,table_meta_id,column_name,data_type,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?)`, "cm-"+taskID, taskID, "tm-"+taskID, "PHONE", "VARCHAR", now, now)
	exec(`INSERT INTO finding_column (id,task_id,column_meta_id,data_source_id,schema_name,table_name,column_name,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)`, "fc-"+taskID, taskID, "cm-"+taskID, "ds-1", "APP", "USERS", "PHONE", now, now)
	exec(`INSERT INTO finding_hit (id,finding_id,task_id,rule_id,sensitive_type,masked_value,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?)`, "fh-"+taskID, "fc-"+taskID, taskID, "MOBILE_PHONE", "MOBILE_PHONE", "138****8000", now, now)
	exec(`INSERT INTO review_record (id,finding_id,reviewer,conclusion,reviewed_at,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?)`, "rr-"+taskID, "fc-"+taskID, "admin", "confirmed", now, now, now)
	exec(`INSERT INTO scan_checkpoint (id,task_id,table_meta_id,column_name,state,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?)`, "cp-"+taskID, taskID, "tm-"+taskID, "", "done", now, now)

	reportID = "rp-" + taskID
	reportFile = filepath.Join(t.TempDir(), reportID+".html")
	if err := os.WriteFile(reportFile, []byte("<html>报告</html>"), 0o600); err != nil {
		t.Fatalf("写入测试报告文件失败：%v", err)
	}
	exec(`INSERT INTO report_artifact (id,task_id,format,file_path,file_size,generated_by,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?)`, reportID, taskID, "html", reportFile, 15, "admin", now, now)
	return reportID, reportFile
}

// TestDeleteTask_级联清理产出与报告文件：删除终态任务返回成功，关联产出与报告文件全部清理。
func TestDeleteTask_级联清理产出与报告文件(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	reportID, reportFile := seedTaskWithOutputs(t, env, "task-del-1", port.TaskStatusDone)

	res, body := doRequest(t, env.handler, http.MethodDelete, "/api/v1/tasks/task-del-1", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("删除任务期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	if parsed := decodeResp(t, body); parsed.Code != CodeOK {
		t.Fatalf("删除任务期望 code=0，实际 %d（%s）", parsed.Code, body)
	}
	if _, err := env.store.GetTask(context.Background(), "task-del-1"); err == nil {
		t.Fatal("任务删除后仍可取回")
	}
	for _, table := range []string{"schema_meta", "table_meta", "column_meta", "finding_column", "finding_hit", "scan_checkpoint", "report_artifact"} {
		if n := countTaskRows(t, env, table, "task-del-1"); n != 0 {
			t.Fatalf("任务删除后 %s 仍残留 %d 行", table, n)
		}
	}
	var reviews int
	if err := env.store.DB().QueryRow(`SELECT COUNT(*) FROM review_record WHERE finding_id=?`, "fc-task-del-1").Scan(&reviews); err != nil {
		t.Fatalf("统计复核记录失败：%v", err)
	}
	if reviews != 0 {
		t.Fatalf("任务删除后 review_record 仍残留 %d 行", reviews)
	}
	if _, err := env.store.GetReportArtifact(context.Background(), reportID); err == nil {
		t.Fatal("任务删除后报告记录仍可取回")
	}
	if _, err := os.Stat(reportFile); !os.IsNotExist(err) {
		t.Fatalf("任务删除后报告文件应被清理，实际 err=%v", err)
	}
}

// TestDeleteTask_运行中拒绝：运行中任务返回 3001，任务保留。
func TestDeleteTask_运行中拒绝(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	seedTaskWithOutputs(t, env, "task-running-1", port.TaskStatusRunning)

	res, body := doRequest(t, env.handler, http.MethodDelete, "/api/v1/tasks/task-running-1", token, nil)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("删除运行中任务期望 HTTP 409，实际 %d（%s）", res.StatusCode, body)
	}
	if parsed := decodeResp(t, body); parsed.Code != CodeTaskConflict {
		t.Fatalf("删除运行中任务期望 code=3001，实际 %d（%s）", parsed.Code, body)
	}
	if _, err := env.store.GetTask(context.Background(), "task-running-1"); err != nil {
		t.Fatalf("运行中任务不应被删除：%v", err)
	}
}

// TestDeleteReport_删除记录与文件：删除报告返回成功，记录与磁盘文件同时清理。
func TestDeleteReport_删除记录与文件(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	reportID, reportFile := seedTaskWithOutputs(t, env, "task-rp-1", port.TaskStatusDone)

	res, body := doRequest(t, env.handler, http.MethodDelete, "/api/v1/reports/"+reportID, token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("删除报告期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	if parsed := decodeResp(t, body); parsed.Code != CodeOK {
		t.Fatalf("删除报告期望 code=0，实际 %d（%s）", parsed.Code, body)
	}
	if _, err := env.store.GetReportArtifact(context.Background(), reportID); err == nil {
		t.Fatal("报告删除后记录仍可取回")
	}
	if _, err := os.Stat(reportFile); !os.IsNotExist(err) {
		t.Fatalf("报告删除后文件应被清理，实际 err=%v", err)
	}
	// 报告删除不应影响任务本身
	if _, err := env.store.GetTask(context.Background(), "task-rp-1"); err != nil {
		t.Fatalf("删除报告不应删除任务：%v", err)
	}
}

// TestDeleteReport_不存在返回1004：删除不存在的报告返回 404／1004。
func TestDeleteReport_不存在返回1004(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodDelete, "/api/v1/reports/not-exist", token, nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("删除不存在报告期望 HTTP 404，实际 %d（%s）", res.StatusCode, body)
	}
	if parsed := decodeResp(t, body); parsed.Code != CodeNotFound {
		t.Fatalf("删除不存在报告期望 code=1004，实际 %d（%s）", parsed.Code, body)
	}
}
