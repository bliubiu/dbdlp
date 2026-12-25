package datasource

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"

	"dbdlp/internal/domain/port"
	mysql "github.com/go-sql-driver/mysql"
)

// TestP0_连接串构造转义特殊字符：账号/口令含 @ : / ? # 时连接串仍可无损还原，且达梦不携带服务名。
func TestP0_连接串构造转义特殊字符(t *testing.T) {
	src := port.DataSourceConfig{
		Username: "ro@user", Password: "p@ss:w/rd?#", Host: "10.0.0.5", Port: 5236,
		ServiceName: "svc@1", ConnTimeout: 15 * time.Second,
	}

	// Oracle / 达梦 / PostgreSQL 使用 URL 形式。
	u, err := url.Parse(oracleDSN(src))
	if err != nil {
		t.Fatalf("解析 Oracle 连接串失败：%v", err)
	}
	pw, _ := u.User.Password()
	if u.User.Username() != src.Username || pw != src.Password || u.Host != "10.0.0.5:5236" || u.Path != "/svc@1" {
		t.Fatalf("Oracle 连接串还原不符：%s（user=%s pwd=%s host=%s path=%s）", u.String(), u.User.Username(), pw, u.Host, u.Path)
	}

	dm, err := url.Parse(damengDSN(src))
	if err != nil {
		t.Fatalf("解析达梦连接串失败：%v", err)
	}
	dmPw, _ := dm.User.Password()
	if dm.User.Username() != src.Username || dmPw != src.Password || dm.Host != "10.0.0.5:5236" {
		t.Fatalf("达梦连接串还原不符：%s", dm.String())
	}
	if strings.Contains(dm.String(), "svc@1") || dm.Path != "" {
		t.Fatalf("达梦连接串不应包含服务名/库名：%s", dm.String())
	}

	pg, err := url.Parse(postgresDSN(src))
	if err != nil {
		t.Fatalf("解析 PostgreSQL 连接串失败：%v", err)
	}
	pgPw, _ := pg.User.Password()
	if pgPw != src.Password || pg.Path != "/svc@1" || pg.Query().Get("sslmode") != "disable" || pg.Query().Get("connect_timeout") != "15" {
		t.Fatalf("PostgreSQL 连接串还原不符：%s", pg.String())
	}

	// MySQL 使用官方 Config，检查解析后的字段无损。
	mc, err := mysql.ParseDSN(mysqlDSN(src))
	if err != nil {
		t.Fatalf("解析 MySQL 连接串失败：%v", err)
	}
	if mc.User != src.Username || mc.Passwd != src.Password || mc.DBName != src.ServiceName || mc.Addr != "10.0.0.5:5236" {
		t.Fatalf("MySQL 连接串字段还原不符：%+v", mc)
	}
}

// TestP0_ROConnQueryTimeout：配置查询超时时，Query 返回的结果集在超时释放前仍可正常读取（回归行读取被提前取消）。
func TestP0_ROConnQueryTimeout(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("打开内存库失败：%v", err)
	}
	defer db.Close()
	rc := &roConn{db: db, queryTimeout: time.Second}
	rows, err := rc.Query(context.Background(), "SELECT 1")
	if err != nil {
		t.Fatalf("执行查询失败：%v", err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("查询应返回一行：%v", rows.Err())
	}
	var v int
	if err := rows.Scan(&v); err != nil {
		t.Fatalf("读取行失败：%v", err)
	}
	if v != 1 {
		t.Fatalf("查询结果应为 1，实际 %d", v)
	}
}
