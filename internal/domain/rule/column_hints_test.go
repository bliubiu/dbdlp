package rule_test

import (
	"testing"

	"dbdlp/internal/domain/rule"
)

// TestColumnHintsOverride 列名关键词映射可注入与恢复默认：
// 企业列名习惯经 DB 真源注入后参与列名吻合度判定（docs/02 §14.4）。
func TestColumnHintsOverride(t *testing.T) {
	// 内置默认：certificate_no 不在任何内置关键词中
	if matched := rule.MatchColumnMeta("certificate_no", ""); len(matched) != 0 {
		t.Fatalf("注入前 certificate_no 不应命中：%v", matched)
	}

	// 注入自定义映射（覆盖语义：整体替换内置）
	rule.SetColumnHints(map[string][]string{
		"ID_CARD":      {"证件号码", "certificate_no"},
		"MOBILE_PHONE": {"客户手机"},
	})
	if matched := rule.MatchColumnMeta("certificate_no", ""); len(matched) != 1 || matched[0] != "ID_CARD" {
		t.Fatalf("注入后 certificate_no 应命中 ID_CARD：%v", matched)
	}
	if matched := rule.MatchColumnMeta("", "证件号码"); len(matched) != 1 || matched[0] != "ID_CARD" {
		t.Fatalf("注释字段亦参与匹配：%v", matched)
	}
	// 覆盖语义：内置的 bank 关键词不再生效
	if matched := rule.MatchColumnMeta("bank_card_no", ""); len(matched) != 0 {
		t.Fatalf("覆盖后内置 BANK_CARD 关键词不应生效：%v", matched)
	}

	// 恢复默认：清空注入
	rule.SetColumnHints(nil)
	if matched := rule.MatchColumnMeta("身份证", ""); len(matched) != 1 || matched[0] != "ID_CARD" {
		t.Fatalf("恢复默认后内置关键词应生效：%v", matched)
	}
	if matched := rule.MatchColumnMeta("certificate_no", ""); len(matched) != 0 {
		t.Fatalf("恢复默认后自定义关键词不应生效：%v", matched)
	}
}
