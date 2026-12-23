package detector_test

import (
	"context"
	"testing"

	"dbdlp/internal/domain/detector"
	"dbdlp/internal/domain/rule"
)

// TestSegmentCandidateMobile 手机号「切分候选」（docs/12 提升路径 BD-03）：
// +86/分隔符变形形态整串识别失败后，规范化切出 11 位候选再过正则与号段校验。
func TestSegmentCandidateMobile(t *testing.T) {
	rules, version, err := rule.BuildRules("")
	if err != nil {
		t.Fatalf("加载规则：%v", err)
	}
	det, err := detector.New(rules, version)
	if err != nil {
		t.Fatalf("构建引擎：%v", err)
	}
	defer det.Close()
	ctx := context.Background()

	positive := []string{
		"+8613812345678",                   // +86 前缀
		"8613812345678",                    // 无加号国家码
		"138-1234-5678",                    // 连字符分隔
		"138 1234 5678",                    // 空格分隔
		"138.1234.5678",                    // 点分隔
		"(86)13812345678",                  // 括号国家码
		"联系手机：13812345678（本人）",             // 文本嵌入（全角标点分隔）
		"13812345678",                      // 纯 11 位（原整串路径，回归守护）
	}
	for _, v := range positive {
		hits, err := det.DetectValue(ctx, v)
		if err != nil {
			t.Fatalf("识别 %q：%v", v, err)
		}
		mobile := false
		for _, h := range hits {
			if h.SensitiveType == "MOBILE_PHONE" && h.VerifyPassed {
				mobile = true
			}
		}
		if !mobile {
			t.Errorf("期望命中手机号（校验通过）：%q，实际命中 %+v", v, hits)
		}
	}

	negative := []string{
		"11010119900307777X",  // 18 位身份证（含校验位 X）
		"110101199003077775",  // 18 位纯数字身份证
		"6222020200112345678", // 19 位银行卡
		"12345-67890",         // 分隔符但数字共 10 位
		"12-34-56-78-90-12",   // 分隔符但数字 12 位且不以 86 开头
		"11111111111",         // 号段不符（1 开头非 3-9 段）
		"客户未留联系方式",           // 普通文本
	}
	for _, v := range negative {
		hits, _ := det.DetectValue(ctx, v)
		for _, h := range hits {
			if h.SensitiveType == "MOBILE_PHONE" {
				t.Errorf("负样本不应命中手机号：%q，命中 %+v", v, h)
			}
		}
	}
}
