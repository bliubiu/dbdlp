package httpapi

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"gopkg.in/yaml.v3"
)

// 本文件实现导入模板生成与 Excel／YAML 文件解析。

// buildExcelTemplate 生成 Excel 模板：「数据源」Sheet 含 Oracle/达梦两行示例（凭据列留空），
// 「填写说明」Sheet 给出每列必填口径（含达梦不需要服务名/库名）。
func buildExcelTemplate() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "数据源"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		return nil, err
	}
	f.SetActiveSheet(idx)
	f.DeleteSheet("Sheet1")
	for i, col := range templateColumns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, col); err != nil {
			return nil, err
		}
	}
	// 示例行：列顺序与页面字段一致；达梦不需要服务名/库名，该列留空（账号即默认模式）。
	examples := [][]any{
		{"生产库-核心业务", "oracle", "db01.intra", 1521, "ORCLPDB1", "ro_scan", "", "HR;SALES", "", ""},
		{"达梦-核心业务", "dameng", "dm01.intra", 5236, "", "RO_SCAN", "", "SYSDBA;SALES", "", ""},
	}
	for r, example := range examples {
		for i, v := range example {
			cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return nil, err
			}
		}
	}

	const help = "填写说明"
	if _, err := f.NewSheet(help); err != nil {
		return nil, err
	}
	notes := [][]any{
		{"列名", "是否必填", "填写说明", "示例"},
		{"实例名称", "是", "业务可读名，支持中文，不超过 64 个字符；内部实例标识由系统自动生成。旧模板的「实例标识」列仍兼容，重复导入时按实例名称（或旧模板实例标识）幂等跳过", "生产库-核心业务"},
		{"数据库方言", "是", "oracle / dameng / mysql / postgres / opengauss（兼容旧表头「数据库类型」）", "dameng"},
		{"主机", "是", "主机 IP 或域名；如使用完整连接串，留空该列也可（兼容旧表头「完整连接串」列）", "dm01.intra"},
		{"端口", "是", "1~65535；Oracle 1521、达梦 5236、MySQL 3306、PostgreSQL/openGauss 5432", "5236"},
		{"服务名 / 库名", "非达梦必填", "Oracle/MySQL/PostgreSQL 必填；达梦不需要服务名/库名，请留空（登录账号即默认模式，不会拼作 schema）", ""},
		{"只读账号", "是", "仅具只读权限的账号", "RO_SCAN"},
		{"只读账号密码", "是", "模板不预置，按实际填写；导入时自动加密落库（兼容旧表头「凭据」）", ""},
		{"纳入模式", "否", "多个用英文分号分隔或 JSON 数组；留空表示扫描非系统模式", "SYSDBA;SALES"},
		{"排除表", "否", "多个用英文分号分隔（支持正则）", "^TMP_.*"},
		{"排除字段", "否", "多个用英文分号分隔", "PWD;TOKEN"},
	}
	for r, row := range notes {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			if err := f.SetCellValue(help, cell, v); err != nil {
				return nil, err
			}
		}
	}
	for col, width := range map[string]float64{"A": 14, "B": 12, "C": 70, "D": 18} {
		_ = f.SetColWidth(help, col, col, width)
	}
	_ = f.SetColWidth(sheet, "A", "J", 18)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// yamlTemplateContent 生成 YAML 模板文本（含 Oracle 与达梦两份示例）。
func yamlTemplateContent() string {
	var sb strings.Builder
	sb.WriteString("# dbdlp 数据源批量导入模板（字段与「新建数据源」页面一致）\n")
	sb.WriteString("# 只读账号密码（password）留空即可，导入时按填写值加密落库；导出的模板与错误清单均不含凭据值\n")
	sb.WriteString("# 服务名 / 库名：Oracle/MySQL/PostgreSQL 必填；达梦（dameng）不需要，留空即可（登录账号即默认模式，不拼作 schema）\n")
	sb.WriteString("datasources:\n")
	sb.WriteString("  - 实例名称: 生产库-核心业务\n")
	sb.WriteString("    数据库方言: oracle\n")
	sb.WriteString("    主机: db01.intra\n")
	sb.WriteString("    端口: 1521\n")
	sb.WriteString("    服务名 / 库名: ORCLPDB1\n")
	sb.WriteString("    只读账号: ro_scan\n")
	sb.WriteString("    只读账号密码: \"\"\n")
	sb.WriteString("    纳入模式: HR;SALES\n")
	sb.WriteString("    排除表: \"\"\n")
	sb.WriteString("    排除字段: \"\"\n")
	sb.WriteString("  - 实例名称: 达梦-核心业务\n")
	sb.WriteString("    数据库方言: dameng\n")
	sb.WriteString("    主机: dm01.intra\n")
	sb.WriteString("    端口: 5236\n")
	sb.WriteString("    服务名 / 库名: \"\"           # 达梦留空\n")
	sb.WriteString("    只读账号: RO_SCAN\n")
	sb.WriteString("    只读账号密码: \"\"\n")
	sb.WriteString("    纳入模式: SYSDBA;SALES\n")
	sb.WriteString("    排除表: \"\"\n")
	sb.WriteString("    排除字段: \"\"\n")
	return sb.String()
}

// parseExcelRows 解析 Excel 行（首行为表头）。
func parseExcelRows(file io.Reader) ([]importRow, error) {
	f, err := excelize.OpenReader(file)
	if err != nil {
		return nil, errInvalid("Excel 文件无法解析，请确认文件未损坏")
	}
	defer f.Close()
	sheet := f.GetSheetName(0)
	if sheet == "" {
		return nil, errInvalid("Excel 文件缺少工作表")
	}
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, errInvalid("Excel 文件读取失败")
	}
	if len(rows) == 0 {
		return nil, errInvalid("Excel 文件为空")
	}
	header := map[string]int{}
	for i, h := range rows[0] {
		key := normalizeHeader(h)
		if canon, ok := columnAliases[key]; ok {
			header[canon] = i
		}
	}
	_, hasDisplay := header["实例名称"]
	_, hasName := header["实例标识"]
	if !hasDisplay && !hasName {
		return nil, errInvalid("Excel 表头缺少「实例名称」列，请使用模板文件")
	}
	var out []importRow
	for i := 1; i < len(rows); i++ {
		cells := rows[i]
		if isEmptyRow(cells) {
			continue
		}
		out = append(out, buildImportRow(i+1, func(name string) string {
			idx, ok := header[name]
			if !ok || idx >= len(cells) {
				return ""
			}
			return strings.TrimSpace(cells[idx])
		}))
	}
	return out, nil
}

// parseYAMLRows 解析 YAML 导入文件。
func parseYAMLRows(file io.Reader) ([]importRow, error) {
	var doc struct {
		DataSources []map[string]any `yaml:"datasources"`
	}
	dec := yaml.NewDecoder(file)
	if err := dec.Decode(&doc); err != nil {
		return nil, errInvalid("YAML 文件语法错误，请确认缩进与结构正确")
	}
	if len(doc.DataSources) == 0 {
		return nil, errInvalid("YAML 文件缺少 datasources 列表")
	}
	var out []importRow
	for i, item := range doc.DataSources {
		get := func(name string) string {
			for k, v := range item {
				if canon, ok := columnAliases[normalizeHeader(k)]; ok && canon == name {
					return fmt.Sprintf("%v", v)
				}
			}
			return ""
		}
		out = append(out, buildImportRow(i+1, get))
	}
	return out, nil
}

// buildImportRow 按列映射构造导入行。
func buildImportRow(rowNo int, get func(string) string) importRow {
	row := importRow{
		Row:            rowNo,
		Name:           get("实例标识"),
		DisplayName:    get("实例名称"),
		Dialect:        get("数据库类型"),
		Host:           get("主机"),
		ServiceName:    get("服务名/库名"),
		Username:       get("只读账号"),
		Password:       get("凭据"),
		DSN:            get("完整连接串"),
		IncludeSchemas: get("纳入模式"),
		ExcludeTables:  get("排除表"),
		ExcludeColumns: get("排除字段"),
	}
	if p := get("端口"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			row.Port = n
		}
	}
	return row
}

// normalizeHeader 规整表头文本，便于别名匹配。
func normalizeHeader(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "_", "")
	return s
}

// isEmptyRow 判断整行是否为空。
func isEmptyRow(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
