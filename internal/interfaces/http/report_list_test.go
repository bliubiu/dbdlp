package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"dbdlp/internal/domain/port"
)

// TestListReportsFileMissing 报告列表逐条标记产物文件存在性：
// 文件存在的记录 fileMissing=false、状态 done，文件缺失的记录 fileMissing=true、状态 failed。
func TestListReportsFileMissing(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t)

	dir := t.TempDir()
	existing := filepath.Join(dir, "report-exists.json")
	if err := os.WriteFile(existing, []byte("{}"), 0o600); err != nil {
		t.Fatalf("写入报告文件失败：%v", err)
	}
	now := port.NowText()
	artifacts := []port.ReportArtifact{
		{ID: "art-ok", TaskID: "task-1", Format: "json", FilePath: existing, FileSize: 0, GeneratedBy: "admin", CreatedAt: now, UpdatedAt: now},
		{ID: "art-gone", TaskID: "task-1", Format: "excel", FilePath: filepath.Join(dir, "missing.xlsx"), FileSize: 128, GeneratedBy: "admin", CreatedAt: now, UpdatedAt: now},
	}
	for _, a := range artifacts {
		if err := env.store.SaveReportArtifact(context.Background(), a); err != nil {
			t.Fatalf("保存报告产物失败：%v", err)
		}
	}

	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/reports", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("报告列表期望 200，实际 %d：%s", res.StatusCode, body)
	}
	var payload struct {
		Data struct {
			Items []struct {
				ID          string `json:"id"`
				Status      string `json:"status"`
				FileMissing bool   `json:"fileMissing"`
				FileSize    int64  `json:"fileSize"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("解析响应失败：%v", err)
	}
	if len(payload.Data.Items) != 2 {
		t.Fatalf("期望 2 条记录，实际 %d", len(payload.Data.Items))
	}
	byID := map[string]struct {
		status      string
		fileMissing bool
		fileSize    int64
	}{}
	for _, item := range payload.Data.Items {
		byID[item.ID] = struct {
			status      string
			fileMissing bool
			fileSize    int64
		}{item.Status, item.FileMissing, item.FileSize}
	}
	ok, exists := byID["art-ok"]
	if !exists || ok.fileMissing || ok.status != "done" {
		t.Fatalf("文件存在的记录应为 done 且 fileMissing=false，实际 %+v", ok)
	}
	if ok.fileSize != 2 {
		t.Fatalf("历史记录 fileSize=0 时应以磁盘实际大小 2 兜底，实际 %d", ok.fileSize)
	}
	gone, exists := byID["art-gone"]
	if !exists || !gone.fileMissing || gone.status != "failed" {
		t.Fatalf("文件缺失的记录应为 failed 且 fileMissing=true，实际 %+v", gone)
	}
}
