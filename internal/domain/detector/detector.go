// Package detector 敏感识别引擎：四层流水线（字节扫描→正则→校验器→聚合）。
package detector

import (
	"context"
	"regexp"
	"strings"

	"dbdlp/internal/domain/mask"
	"dbdlp/internal/domain/port"
	"dbdlp/internal/domain/rule"
)

type detector struct {
	rules    []port.Rule
	compiled map[string]*regexp.Regexp
	version  string
}

// New 构造检测器。rules 须已通过 rule.BuildRules 校验。
func New(rules []port.Rule, version string) (port.Detector, error) {
	d := &detector{rules: rules, compiled: make(map[string]*regexp.Regexp), version: version}
	for _, r := range rules {
		if r.Regex == "" {
			continue
		}
		re, err := regexp.Compile(r.Regex)
		if err != nil {
			return nil, err
		}
		d.compiled[r.RuleID] = re
	}
	return d, nil
}

func (d *detector) RuleVersion() string { return d.version }

func (d *detector) Close() error { return nil }

// DetectValue 对单值执行四层识别，返回命中的规则（可能多条）。
func (d *detector) DetectValue(_ context.Context, value string) ([]port.Hit, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var hits []port.Hit
	for _, r := range d.rules {
		if !r.Enabled {
			continue
		}
		// 词典规则（语义类，docs/05 §6.2）：整串结构判定，VerifyPassed 恒 false
		// → 列级进入待复核（SEM-01 强制人工复核），置信度封顶「中」。
		if len(r.Dictionary) > 0 {
			if !passByteScan(r.Bytescan, value) {
				continue
			}
			if !rule.MatchDictionary(r.DictKind, value, r.Dictionary) {
				continue
			}
			hits = append(hits, port.Hit{
				RuleID:        r.RuleID,
				SensitiveType: r.SensitiveType,
				Confidence:    "medium",
				MaskedValue:   mask.ByType(r.SensitiveType, value),
				SourceForm:    "plaintext",
				VerifyPassed:  false,
				Threshold:     r.Threshold,
			})
			continue
		}
		if r.Regex == "" {
			continue
		}
		re := d.compiled[r.RuleID]
		if re == nil {
			continue
		}
		// 候选顺序：原值优先（保持既有行为），整串未命中且规则类型声明支持时
		// 再尝试切分候选（docs/12 提升路径 BD-03：+86/分隔符变形形态）。
		candidates := []string{value}
		if segmentableTypes[r.SensitiveType] {
			if cand := digitCandidate(value); cand != "" && cand != value {
				candidates = append(candidates, cand)
			}
		}
		hit, matched := matchRegexRule(r, re, candidates)
		if !matched {
			continue
		}
		hits = append(hits, hit)
	}
	return hits, nil
}

// segmentableTypes 支持引擎级「切分候选」的敏感类型（docs/12 提升路径 BD-03/RS-07）。
var segmentableTypes = map[string]bool{
	"MOBILE_PHONE": true,
}

// digitCandidate 从含分隔符或国家码前缀的文本中切出手机号候选：
// 移除全部非数字字符后，恰为 11 位（分隔符形态如 138-1234-5678；纯 11 位
// 与原值相同，由调用方去重跳过）或 13 位且以 86 开头（国家码形态如
// +8613812345678 / 8613812345678）时返回 11 位候选，否则返回空串。
// 保守策略：不切任意子串——13/11 以外的长度（如 18 位身份证、16~19 位
// 银行卡）不产生候选；13 位 86 前缀切出的候选仍须过号段校验器兜底。
func digitCandidate(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c >= '0' && c <= '9' {
			b.WriteByte(c)
		}
	}
	digits := b.String()
	switch len(digits) {
	case 11:
		return digits
	case 13:
		if strings.HasPrefix(digits, "86") {
			return digits[2:]
		}
	}
	return ""
}

// matchRegexRule 依次对候选值执行字节扫描、正则与校验器，返回首个命中。
// 命中候选为切分值时，掩码样例按候选值生成（掩码函数按标准格式脱敏）。
func matchRegexRule(r port.Rule, re *regexp.Regexp, candidates []string) (port.Hit, bool) {
	for _, cand := range candidates {
		if !passByteScan(r.Bytescan, cand) {
			continue
		}
		if !re.MatchString(cand) {
			continue
		}
		verify := true
		if r.Verifier != "" {
			fn := rule.GetVerifier(r.Verifier)
			if fn == nil {
				verify = false
			} else {
				verify = fn(cand)
			}
		}
		conf := "low"
		if verify {
			conf = "high"
		}
		return port.Hit{
			RuleID:        r.RuleID,
			SensitiveType: r.SensitiveType,
			Confidence:    conf,
			MaskedValue:   mask.ByType(r.SensitiveType, cand),
			SourceForm:    "plaintext",
			VerifyPassed:  verify,
			Threshold:     r.Threshold,
		}, true
	}
	return port.Hit{}, false
}

// DetectRow 对一行多列取值识别，扁平返回全部命中。
func (d *detector) DetectRow(_ context.Context, kv map[string]string) ([]port.Hit, error) {
	var all []port.Hit
	for _, v := range kv {
		hits, err := d.DetectValue(context.Background(), v)
		if err != nil {
			return nil, err
		}
		all = append(all, hits...)
	}
	return all, nil
}

// passByteScan 第 1 层：廉价字符特征筛选。
func passByteScan(spec port.BytescanSpec, v string) bool {
	if spec.MinLen > 0 && len(v) < spec.MinLen {
		return false
	}
	if spec.MaxLen > 0 && len(v) > spec.MaxLen {
		return false
	}
	if spec.DigitsOnly {
		for i := 0; i < len(v); i++ {
			if v[i] < '0' || v[i] > '9' {
				return false
			}
		}
	}
	if len(spec.PrefixBytes) > 0 {
		ok := false
		for _, p := range spec.PrefixBytes {
			if strings.HasPrefix(v, p) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
