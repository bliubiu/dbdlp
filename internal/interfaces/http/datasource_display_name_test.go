package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	apptesting "dbdlp/internal/application/testing"
	"dbdlp/internal/application/datasource"
	"dbdlp/internal/domain/port"
)

// 本文件验证数据源「实例名称 + 自动生成实例标识」契约：
// 页面只提交 displayName（允许中文），实例标识由后端生成（ds- 前缀），免用户维护。

// ===== 测试替身：最小只读驱动，连接测试恒通过 =====

type pingOKConn struct{}

func (pingOKConn) Ping(context.Context) error             { return nil }
func (pingOKConn) Query(context.Context, string, ...any) (port.Rows, error) { return nil, fmt.Errorf("未实现") }
func (pingOKConn) Close() error                            { return nil }

type pingOKDriver struct{}

func (pingOKDriver) Dialect() port.Dialect { return port.DialectDameng }
func (pingOKDriver) Connect(context.Context, port.DataSourceConfig) (port.ReadOnlyConn, error) {
	return pingOKConn{}, nil
}
func (pingOKDriver) ListSchemas(context.Context, port.ReadOnlyConn) ([]port.Schema, error) {
	return nil, nil
}
func (pingOKDriver) ListColumns(context.Context, port.ReadOnlyConn, string) ([]port.ColumnMeta, error) {
	return nil, nil
}
func (pingOKDriver) TableStats(context.Context, port.ReadOnlyConn, string, string) (port.TableStats, error) {
	return port.TableStats{}, nil
}
func (pingOKDriver) SampleRows(context.Context, port.ReadOnlyConn, port.SampleQuery) (port.RowBatch, error) {
	return port.RowBatch{}, nil
}
func (pingOKDriver) Placeholder(int) string { return "?" }
func (pingOKDriver) QuoteIdentifier(n string) string {
	return `"` + strings.ReplaceAll(n, `"`, `""`) + `"`
}

// TestCreateDataSource_自动生成标识与实例名称落库：
// 不传 name → 自动生成 ds- 标识；displayName（中文）正确落库并在详情回显。
func TestCreateDataSource_自动生成标识与实例名称落库(t *testing.T) {
	env := newTestEnv(t)
	env.server.dsSvc = datasource.NewService(
		env.store,
		func(port.Dialect) (port.Driver, error) { return pingOKDriver{}, nil },
		env.cipher, port.AlgAES256GCM, apptesting.NewNopLogger(),
	)
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/datasources", token, map[string]any{
		"displayName": "生产库-核心业务",
		"dialect":     "dameng",
		"host":        "10.0.0.5",
		"port":        5236,
		"serviceName": "DAMENG",
		"username":    "ro_scan",
		"password":    "Ro#12345",
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("创建数据源期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	parsed := decodeResp(t, body)
	if parsed.Code != CodeOK {
		t.Fatalf("创建数据源期望 code=0，实际 %d（%s）", parsed.Code, body)
	}
	data, ok := parsed.Data.(map[string]any)
	if !ok {
		t.Fatalf("响应 data 结构非法：%v", parsed.Data)
	}
	id, _ := data["id"].(string)
	if id == "" {
		t.Fatalf("响应缺少数据源 id：%v", data)
	}

	// 实例标识自动生成：ds- 前缀 + 8 位十六进制
	ds, gerr := env.store.GetDataSourceByName(context.Background(), nameOfDataSource(t, env, id))
	if gerr != nil {
		t.Fatalf("读取数据源失败：%v", gerr)
	}
	if !strings.HasPrefix(ds.Name, "ds-") || len(ds.Name) != len("ds-")+8 {
		t.Fatalf("实例标识应形如 ds-xxxxxxxx，实际 %q", ds.Name)
	}
	if ds.DisplayName != "生产库-核心业务" {
		t.Fatalf("实例名称落库不符：%q", ds.DisplayName)
	}

	// 详情回显 displayName
	detail := env.server.newDataSourceView(ds)
	if detail.DisplayName != "生产库-核心业务" {
		t.Fatalf("详情 displayName 不符：%q", detail.DisplayName)
	}
	if detail.ConnectionState != "ok" {
		t.Fatalf("新建即连接测试通过，connectionState 应为 ok，实际 %q", detail.ConnectionState)
	}
}

// TestListDataSource_连接状态回显：新建（已测通）后列表 connectionState 为 ok，未验证数据源为 unknown。
func TestListDataSource_连接状态回显(t *testing.T) {
	env := newTestEnv(t)
	env.server.dsSvc = datasource.NewService(
		env.store,
		func(port.Dialect) (port.Driver, error) { return pingOKDriver{}, nil },
		env.cipher, port.AlgAES256GCM, apptesting.NewNopLogger(),
	)
	token := env.login(t)

	res, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/datasources", token, map[string]any{
		"displayName": "dm180", "dialect": "dameng", "host": "10.0.0.5", "port": 5236,
		"username": "sysdba", "password": "pwd",
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("创建数据源期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}

	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/datasources?page=1&limit=20", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("列表期望 HTTP 200，实际 %d（%s）", res.StatusCode, body)
	}
	parsed := decodeResp(t, body)
	data, ok := parsed.Data.(map[string]any)
	if !ok {
		t.Fatalf("列表响应 data 结构非法：%v", parsed.Data)
	}
	items, ok := data["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("列表应返回 1 条数据源：%v", data["items"])
	}
	item := items[0].(map[string]any)
	if item["connectionState"] != "ok" {
		t.Fatalf("列表 connectionState 应为 ok，实际 %v", item["connectionState"])
	}
}

// nameOfDataSource 按 id 反查实例标识（先列出再匹配，避免依赖内部 ID 生成规则）。
func nameOfDataSource(t *testing.T, env *testEnv, id string) string {
	t.Helper()
	page, lerr := env.store.ListDataSources(context.Background(), port.DataSourceFilter{Page: 1, Limit: 50})
	if lerr != nil {
		t.Fatalf("列出数据源失败：%v", lerr)
	}
	for _, d := range page.Items {
		if d.ID == id {
			return d.Name
		}
	}
	t.Fatalf("未找到数据源 %s", id)
	return ""
}
