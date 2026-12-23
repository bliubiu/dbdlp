package reporter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"dbdlp/internal/domain/port"
	"github.com/xuri/excelize/v2"
)

func sampleBundle() port.ReportBundle {
	return port.ReportBundle{
		Task: port.ScanTask{ID: "task-1", DataSourceID: "ds-1"},
		Findings: []port.ColumnFinding{{
			TaskID: "task-1", DataSourceID: "ds-1", SchemaName: "SCOTT", TableName: "USERS",
			ColumnName: "PHONE", DataType: "VARCHAR2", SampleTotal: 10, SampleHit: 10, HitRatio: 1.0,
			SensitiveTypes: []string{"MOBILE_PHONE"}, VerifyPassed: true, Confidence: "high",
			StorageForm: "plaintext", RiskLevel: "high", SampleMasked: "138****8000",
			Hits: []port.Hit{{RuleID: "MOBILE_PHONE", SensitiveType: "MOBILE_PHONE", Confidence: "high", MaskedValue: "138****8000", SourceForm: "plaintext", VerifyPassed: true}},
		}},
	}
}

func TestReporters(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	bundle := sampleBundle()

	for _, fmtName := range []port.ReportFormat{port.FormatJSON, port.FormatHTML, port.FormatExcel} {
		r, err := New(fmtName)
		if err != nil {
			t.Fatalf("New(%s): %v", fmtName, err)
		}
		path, err := r.Export(ctx, bundle, dir)
		if err != nil {
			t.Fatalf("Export(%s): %v", fmtName, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取报告 %s: %v", path, err)
		}
		if fmtName == port.FormatExcel {
			// xlsx 为压缩包，需用 excelize 读取单元格验证
			ef, err := excelize.OpenFile(path)
			if err != nil {
				t.Fatalf("打开 xlsx %s: %v", path, err)
			}
			cell, _ := ef.GetCellValue("字段台账", "C2") // PHONE 字段名
			if cell != "PHONE" {
				t.Fatalf("xlsx 字段台账 C2 期望 PHONE，实际 %q", cell)
			}
			masked, _ := ef.GetCellValue("字段台账", "M2") // 脱敏样例
			if masked != "138****8000" {
				t.Fatalf("xlsx 脱敏样例 M2 期望 138****8000，实际 %q", masked)
			}
			// 安全断言：所有单元格不得出现明文原值
			for _, sheet := range ef.GetSheetList() {
				rows, _ := ef.GetRows(sheet)
				for _, row := range rows {
					for _, c := range row {
						if strings.Contains(c, "13800008000") {
							t.Fatalf("xlsx 泄露明文原值于 %s", sheet)
						}
					}
				}
			}
		} else {
			content := string(data)
			// 安全断言：报告中不得出现明文手机号原值
			if strings.Contains(content, "13800008000") {
				t.Fatalf("报告 %s 泄露明文原值", filepath.Base(path))
			}
			if !strings.Contains(content, "138****8000") {
				t.Fatalf("报告 %s 未包含脱敏样例", filepath.Base(path))
			}
		}
		t.Logf("格式=%s 产物=%s 大小=%d", fmtName, path, len(data))
	}
}

// TestHTMLReportConclusionFirst 验证报告先结论后明细：顶部结论摘要、
// 扫描概况总结描述（含重点表治理），以及实例名展示。
func TestHTMLReportConclusionFirst(t *testing.T) {
	ctx := context.Background()
	bundle := sampleBundle()
	bundle.Task.DataSourceName = "dm180"
	r, err := New(port.FormatHTML)
	if err != nil {
		t.Fatalf("New(html): %v", err)
	}
	path, err := r.Export(ctx, bundle, t.TempDir())
	if err != nil {
		t.Fatalf("Export(html): %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取报告: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "实例 <b>dm180</b>") {
		t.Fatalf("实例名应展示可读实例名称 dm180")
	}
	ci := strings.Index(content, "结论摘要")
	si := strings.Index(content, "扫描概况")
	di := strings.Index(content, "高风险字段（")
	if ci < 0 || si < 0 || di < 0 {
		t.Fatalf("报告缺少结论摘要或扫描概况章节")
	}
	if !(ci < si && si < di) {
		t.Fatalf("结论摘要应位于明细章节之前（结论=%d 扫描概况=%d 明细=%d）", ci, si, di)
	}
	if !strings.Contains(content, "重点表治理：</b>USERS 为高敏感字段集中表，建议核对业务必要性并纳入脱敏改造排期。") {
		t.Fatalf("结论摘要缺少重点表治理结论")
	}
	if !strings.Contains(content, "总结：本次扫描覆盖 <b>1</b> 张表") {
		t.Fatalf("扫描概况缺少总结描述")
	}
	// 扫描概况内不得再次重复重点表治理结论（仅保留在顶部结论摘要与第 7 章整改建议）。
	sStart, sEnd := strings.Index(content, ">扫描概况</h2>"), strings.Index(content, ">风险汇总</h2>")
	if sStart < 0 || sEnd <= sStart {
		t.Fatalf("未定位到扫描概况章节范围")
	}
	if strings.Contains(content[sStart:sEnd], "重点表治理") {
		t.Fatalf("扫描概况与结论摘要重复描述重点表治理")
	}
}

// TestReportersInvalidUTF8 验证报告出口对脏数据的防御：即使动态字段含非法
// UTF-8 字节（模拟数据库驱动字符集协商异常引入的 GBK 残留字节），HTML/Excel
// 产物也必须保证浏览器/Excel 能正常解析（HTML 整体合法 UTF-8；xlsx 单元格内容合法 UTF-8）。
func TestReportersInvalidUTF8(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	bundle := sampleBundle()
	// 在脱敏样例与字段名中注入孤立多字节首字节（非法 UTF-8）。
	bundle.Findings[0].SampleMasked = string([]byte{0xe4, 0x41, 0x42}) + "*****5"
	bundle.Findings[0].ColumnName = string([]byte{0xe6, 0xe6})

	for _, fmtName := range []port.ReportFormat{port.FormatHTML, port.FormatExcel} {
		r, err := New(fmtName)
		if err != nil {
			t.Fatalf("New(%s): %v", fmtName, err)
		}
		path, err := r.Export(ctx, bundle, dir)
		if err != nil {
			t.Fatalf("Export(%s): %v", fmtName, err)
		}
		if fmtName == port.FormatExcel {
			// xlsx 是 ZIP 二进制容器，不可对整文件做 utf8.Valid；
			// 改为用 excelize 打开并校验「单元格内容」为合法 UTF-8（toValidUTF8 已兜底）。
			ef, err := excelize.OpenFile(path)
			if err != nil {
				t.Fatalf("打开 xlsx %s: %v", path, err)
			}
			for _, sheet := range ef.GetSheetList() {
				rows, _ := ef.GetRows(sheet)
				for _, row := range rows {
					for _, c := range row {
						if !utf8.ValidString(c) {
							t.Fatalf("xlsx 单元格含非法 UTF-8：%q", c)
						}
					}
				}
			}
		} else {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("读取 %s: %v", path, err)
			}
			if !utf8.Valid(raw) {
				head := raw
				if len(head) > 32 {
					head = head[:32]
				}
				t.Fatalf("格式=%s 产物含非法 UTF-8 字节：% x", fmtName, head)
			}
		}
	}
}

// TestReporterReexportDoesNotOverwrite 同一任务重复导出不得覆盖旧报告文件。
func TestReporterReexportDoesNotOverwrite(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	r, err := New(port.FormatJSON)
	if err != nil {
		t.Fatalf("New(json): %v", err)
	}
	bundle := sampleBundle()
	p1, err := r.Export(ctx, bundle, dir)
	if err != nil {
		t.Fatalf("首次导出失败：%v", err)
	}
	p2, err := r.Export(ctx, bundle, dir)
	if err != nil {
		t.Fatalf("二次导出失败：%v", err)
	}
	if p1 == p2 {
		t.Fatalf("重复导出不应覆盖同一路径：%s", p1)
	}
	for _, p := range []string{p1, p2} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("导出文件应存在 %s：%v", p, err)
		}
	}
}

// TestHTMLDonutEmpty 空台账时环形图中心必须显示 0 且不绘制虚假扇区。
func TestHTMLDonutEmpty(t *testing.T) {
	out := htmlDonut(map[string]int{})
	if strings.Contains(out, "<circle") {
		t.Fatalf("空数据不应绘制扇区：%s", out)
	}
	if !strings.Contains(out, `>0</text>`) {
		t.Fatalf("空数据环形图中心应显示 0：%s", out)
	}
	nonzero := htmlDonut(map[string]int{"高": 2})
	if !strings.Contains(nonzero, `>2</text>`) || !strings.Contains(nonzero, "<circle") {
		t.Fatalf("非空数据环形图应显示真实总数并绘制扇区：%s", nonzero)
	}
}
