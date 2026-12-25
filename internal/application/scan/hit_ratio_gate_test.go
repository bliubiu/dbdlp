package scan

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"dbdlp/internal/domain/port"
)

// 本文件验证字段级入账命中率下限：真实敏感列命中率应接近 100%（≥95%），
// 低占比零星命中视为列内噪声，不进入敏感字段台账。

func TestReportableFinding(t *testing.T) {
	cases := []struct {
		ratio float64
		want  bool
	}{
		{1.0, true},
		{0.95, true},
		{0.94, false},
		{0.6, false},
		{0.1, false},
	}
	for _, c := range cases {
		if got := reportableFinding(port.ColumnFinding{HitRatio: c.ratio}); got != c.want {
			t.Errorf("命中率 %.2f：期望 %v，实际 %v", c.ratio, c.want, got)
		}
	}
}

// TestLowRatioColumnIgnored 端到端：20 行表中 INT 列只有 2 行像手机号（命中率 10%），
// 该列不应入账；格式一致的 PHONE 列（20/20）应入账。
func TestLowRatioColumnIgnored(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mixed.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("打开目标库：%v", err)
	}
	if _, err := db.Exec(`CREATE TABLE MIXED (ID INTEGER PRIMARY KEY, MEMO VARCHAR(64), PHONE VARCHAR(20))`); err != nil {
		t.Fatalf("建表：%v", err)
	}
	for i := 0; i < 20; i++ {
		phone := "1380000800" + string(rune('0'+i%10))
		memo := "普通说明文本"
		if i < 2 {
			memo = phone // 仅 2/20=10% 像手机号，属于列内噪声
		}
		if _, err := db.Exec(`INSERT INTO MIXED (ID, MEMO, PHONE) VALUES (?,?,?)`, i+1, memo, phone); err != nil {
			t.Fatalf("插数：%v", err)
		}
	}
	_ = db.Close()

	svc, st := newEngineService(t)
	defer st.Close()
	cfg := port.DataSourceConfig{ID: "ds-mixed", Name: "mixed", Dialect: port.DialectSQLite, DSN: path}
	taskID, err := svc.RunConfig(ctx, cfg, port.ScanScope{}, "", "")
	if err != nil {
		t.Fatalf("RunConfig：%v", err)
	}
	page, err := st.ListFindings(ctx, port.FindingFilter{TaskID: taskID, Page: 1, Limit: 50})
	if err != nil {
		t.Fatalf("ListFindings：%v", err)
	}
	if page.Total != 1 {
		t.Fatalf("期望仅 PHONE 列入账（1 条），实际 %d 条", page.Total)
	}
	if page.Items[0].ColumnName != "PHONE" {
		t.Fatalf("入账列应为 PHONE，实际 %s", page.Items[0].ColumnName)
	}
	if page.Items[0].HitRatio < 0.95 {
		t.Fatalf("入账列命中率应 ≥0.95，实际 %v", page.Items[0].HitRatio)
	}
}
