package httpapi

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbdlp/internal/domain/port"
)

// 本文件验证报告在线预览端点：返回与下载文件同源的 HTML 原文，非 HTML 格式拒绝。

func TestReportPreview_返回HTML原文(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	reportID, _ := seedTaskWithOutputs(t, env, "task-preview-1", port.TaskStatusDone)

	req := newRequest(http.MethodGet, "/api/v1/reports/"+reportID+"/preview")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := newRecorder()
	env.handler.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("在线预览期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("预览响应 Content-Type 期望 text/html，实际 %q", ct)
	}
	if string(body) != "<html>报告</html>" {
		t.Fatalf("预览内容应与报告文件原文一致，实际 %q", string(body))
	}
}

func TestReportPreview_非HTML报告拒绝(t *testing.T) {
	env := newTestEnv(t)
	env.insertDataSource(t, "ds-1", "ORA-PROD-01", "192.168.10.3")
	token := env.login(t)
	ctx := context.Background()
	if err := env.store.CreateTask(ctx, port.ScanTask{
		ID: "task-preview-2", DataSourceID: "ds-1", Status: port.TaskStatusDone, RuleVersion: "v1", TriggeredBy: "tester",
	}); err != nil {
		t.Fatalf("写入测试任务失败：%v", err)
	}
	file := filepath.Join(t.TempDir(), "report.xlsx")
	if err := os.WriteFile(file, []byte("xlsx"), 0o600); err != nil {
		t.Fatalf("写入测试报告文件失败：%v", err)
	}
	if err := env.store.SaveReportArtifact(ctx, port.ReportArtifact{
		ID: "rp-excel", TaskID: "task-preview-2", Format: "excel", FilePath: file, GeneratedBy: "admin",
		CreatedAt: port.NowText(), UpdatedAt: port.NowText(),
	}); err != nil {
		t.Fatalf("写入报告产物失败：%v", err)
	}

	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/reports/rp-excel/preview", token, nil)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("非 HTML 报告预览期望 HTTP 400，实际 %d（%s）", res.StatusCode, body)
	}
	if parsed := decodeResp(t, body); parsed.Code != CodeInvalidParam {
		t.Fatalf("非 HTML 报告预览期望 code=1001，实际 %d", parsed.Code)
	}
}

func TestReportPreview_不存在返回1004(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t)
	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/reports/not-exist/preview", token, nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("预览不存在报告期望 HTTP 404，实际 %d（%s）", res.StatusCode, body)
	}
	if parsed := decodeResp(t, body); parsed.Code != CodeNotFound {
		t.Fatalf("预览不存在报告期望 code=1004，实际 %d", parsed.Code)
	}
}
