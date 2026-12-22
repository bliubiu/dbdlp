package rule

import (
	"context"
	"strings"
	"testing"

	"dbdlp/internal/domain/port"
	"dbdlp/internal/infrastructure/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.NewSQLiteStore(t.TempDir() + "/rules.db")
	if err != nil {
		t.Fatalf("创建测试存储失败：%v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return NewService(st)
}

func TestSeedAndLoad(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.Seed(ctx); err != nil {
		t.Fatalf("初始化内置规则失败：%v", err)
	}
	rules, version, err := svc.Load(ctx)
	if err != nil || len(rules) == 0 || version == "" {
		t.Fatalf("加载规则失败：rules=%d version=%s err=%v", len(rules), version, err)
	}
	// 幂等：重复 Seed 不改变版本
	if err := svc.Seed(ctx); err != nil {
		t.Fatalf("重复初始化失败：%v", err)
	}
	_, version2, err := svc.Load(ctx)
	if err != nil || version2 != version {
		t.Fatalf("重复初始化应保持版本不变：%s vs %s err=%v", version, version2, err)
	}
}

func TestUpsertDeleteAndVersion(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	_, v0, err := svc.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	custom := port.Rule{
		RuleID: "CUSTOM-EMP-NO", SensitiveType: "EMPLOYEE_NO", Enabled: true, Custom: true,
		Regex: `^EMP[0-9]{8}$`, Threshold: 0.8,
	}
	rules, v1, err := svc.Upsert(ctx, custom)
	if err != nil {
		t.Fatalf("新增规则失败：%v", err)
	}
	if v1 == v0 || len(rules) == 0 {
		t.Fatalf("新增规则后版本应变化：%s -> %s", v0, v1)
	}
	// 非法正则必须拒绝
	if _, _, err := svc.Upsert(ctx, port.Rule{RuleID: "BAD", Regex: `^([a-z$`}); err == nil {
		t.Fatal("非法正则应返回错误")
	}
	// 内置规则不允许删除
	if _, _, err := svc.Delete(ctx, rules[0].RuleID); err == nil {
		t.Fatal("内置规则不应允许删除")
	}
	_, v2, err := svc.Delete(ctx, custom.RuleID)
	if err != nil || v2 != v0 {
		t.Fatalf("删除自定义规则后版本应还原：%s vs %s err=%v", v0, v2, err)
	}
}

func TestImportExportYAML(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if err := svc.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	exported, err := svc.ExportYAML(ctx)
	if err != nil || !strings.Contains(string(exported), "version:") {
		t.Fatalf("导出物料失败：%v", err)
	}
	rules, version, err := svc.ImportYAML(ctx, exported)
	if err != nil || version == "" || len(rules) == 0 {
		t.Fatalf("导入物料失败：rules=%d version=%s err=%v", len(rules), version, err)
	}
	// 导入后再导出，内容应包含规则定义
	again, err := svc.ExportYAML(ctx)
	if err != nil || !strings.Contains(string(again), "rule_id:") {
		t.Fatalf("再次导出失败：%v", err)
	}
}
