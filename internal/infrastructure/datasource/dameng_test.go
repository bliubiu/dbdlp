package datasource

import (
	"strings"
	"testing"

	"dbdlp/internal/domain/port"
)

// 达梦不需要服务名/库名：连接串不得携带 schema 参数，否则会被当作模式名执行 set schema 报 -2103。
func TestDamengDSN_不携带服务名与模式参数(t *testing.T) {
	dsn := damengDSN(port.DataSourceConfig{
		Host: "192.168.10.180", Port: 5236, ServiceName: "dmdb", Username: "sysdba", Password: "pwd",
	})
	if dsn != "dm://sysdba:pwd@192.168.10.180:5236" {
		t.Fatalf("达梦连接串不符：%q", dsn)
	}
	if strings.Contains(dsn, "schema=") || strings.Contains(dsn, "dmdb") {
		t.Fatalf("达梦连接串不应包含服务名或 schema 参数：%q", dsn)
	}
}
