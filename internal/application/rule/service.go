// Package rule 规则真源应用服务：DB 为唯一真源，rules.yaml 仅作导入/导出物料。
package rule

import (
	"context"
	"fmt"
	"strings"

	"dbdlp/internal/domain/port"
	domainrule "dbdlp/internal/domain/rule"
)

// Service 规则定义与版本的读写服务。
type Service struct {
	store port.Store
}

func NewService(st port.Store) *Service { return &Service{store: st} }

// Seed 仅当规则真源表为空时写入内置规则（幂等）；关键词映射表为空时
// 写入内置关键词（幂等）。
func (s *Service) Seed(ctx context.Context) error {
	existing, err := s.store.ListRuleDefinitions(ctx)
	if err != nil {
		return fmt.Errorf("读取规则真源失败：%w", err)
	}
	if len(existing) == 0 {
		if err := s.store.UpsertRuleDefinitions(ctx, domainrule.BuiltinRules()); err != nil {
			return err
		}
	}
	n, err := s.store.CountColumnKeywords(ctx)
	if err != nil {
		return fmt.Errorf("读取列名关键词失败：%w", err)
	}
	if n == 0 {
		if err := s.store.ReplaceColumnKeywords(ctx, domainrule.DefaultColumnHints()); err != nil {
			return fmt.Errorf("初始化列名关键词失败：%w", err)
		}
	}
	return nil
}

// Load 从 DB 加载规则、校验并计算稳定版本；新版本首次加载时写入快照。
// 同时把列名关键词映射注入识别域（列名吻合度判定，docs/02 §14.4）。
func (s *Service) Load(ctx context.Context) ([]port.Rule, string, error) {
	rules, err := s.store.ListRuleDefinitions(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("读取规则真源失败：%w", err)
	}
	if len(rules) == 0 {
		return nil, "", fmt.Errorf("规则真源为空，请先初始化内置规则或导入规则物料")
	}
	if err := domainrule.Validate(rules); err != nil {
		return nil, "", fmt.Errorf("规则校验失败：%w", err)
	}
	version := domainrule.ComputeVersion(rules, "")
	for i := range rules {
		rules[i].Version = version
	}
	snap, serr := s.store.ListRulesByVersion(ctx, version)
	if serr == nil && !domainrule.SnapshotHasFullBody(snap) {
		// 新版本或旧版仅摘要快照补写正文，保证历史报告与规则版本可复现。
		_ = s.store.SaveRuleSnapshot(ctx, version, rules)
	}
	if hints, herr := s.store.ListColumnKeywords(ctx); herr == nil {
		domainrule.SetColumnHints(hints)
	} else {
		return nil, "", fmt.Errorf("读取列名关键词失败：%w", herr)
	}
	return rules, version, nil
}

// Upsert 新增或更新单条规则，返回最新规则集与版本。
func (s *Service) Upsert(ctx context.Context, r port.Rule) ([]port.Rule, string, error) {
	r.RuleID = strings.TrimSpace(r.RuleID)
	if r.RuleID == "" {
		return nil, "", fmt.Errorf("规则标识不能为空")
	}
	if err := domainrule.Validate([]port.Rule{r}); err != nil {
		return nil, "", err
	}
	existing, err := s.store.ListRuleDefinitions(ctx)
	if err != nil {
		return nil, "", err
	}
	// 内置规则只允许调整，不标记为自定义；新增规则恒为自定义。
	for _, old := range existing {
		if old.RuleID == r.RuleID {
			r.Custom = old.Custom
			break
		}
	}
	if r.SensitiveType == "" {
		r.SensitiveType = r.RuleID
	}
	if r.Threshold <= 0 {
		r.Threshold = 0.5
	}
	if err := s.store.UpsertRuleDefinitions(ctx, []port.Rule{r}); err != nil {
		return nil, "", fmt.Errorf("保存规则失败：%w", err)
	}
	return s.Load(ctx)
}

// Delete 删除自定义规则；内置规则禁止删除，仅可停用。
func (s *Service) Delete(ctx context.Context, ruleID string) ([]port.Rule, string, error) {
	existing, err := s.store.ListRuleDefinitions(ctx)
	if err != nil {
		return nil, "", err
	}
	found := false
	for _, r := range existing {
		if r.RuleID == ruleID {
			found = true
			if !r.Custom {
				return nil, "", fmt.Errorf("内置规则不允许删除，可将状态调整为停用")
			}
			break
		}
	}
	if !found {
		return nil, "", fmt.Errorf("指定的规则不存在")
	}
	if err := s.store.DeleteRuleDefinition(ctx, ruleID); err != nil {
		return nil, "", fmt.Errorf("删除规则失败：%w", err)
	}
	return s.Load(ctx)
}

// ImportYAML 将 rules.yaml 物料合并进 DB 真源（按 rule_id 覆盖或新增）。
func (s *Service) ImportYAML(ctx context.Context, data []byte) ([]port.Rule, string, error) {
	incoming, disabled, hints, err := domainrule.ParseYAMLFile(data)
	if err != nil {
		return nil, "", err
	}
	existing, err := s.store.ListRuleDefinitions(ctx)
	if err != nil {
		return nil, "", err
	}
	idx := make(map[string]port.Rule, len(existing))
	for _, r := range existing {
		idx[r.RuleID] = r
	}
	for _, r := range incoming {
		if old, ok := idx[r.RuleID]; ok {
			r.Custom = old.Custom
		}
		idx[r.RuleID] = r
	}
	disabledSet := map[string]bool{}
	for _, id := range disabled {
		if id = strings.TrimSpace(id); id != "" {
			disabledSet[id] = true
		}
	}
	merged := make([]port.Rule, 0, len(idx))
	for _, r := range idx {
		if disabledSet[r.RuleID] {
			r.Enabled = false
		}
		merged = append(merged, r)
	}
	if err := domainrule.Validate(merged); err != nil {
		return nil, "", err
	}
	if err := s.store.UpsertRuleDefinitions(ctx, merged); err != nil {
		return nil, "", fmt.Errorf("导入规则失败：%w", err)
	}
	// 物料声明了 column_match_keywords 段则整体替换关键词映射（未声明则保持现状）。
	if hints != nil {
		if err := s.store.ReplaceColumnKeywords(ctx, hints); err != nil {
			return nil, "", fmt.Errorf("导入列名关键词失败：%w", err)
		}
	}
	return s.Load(ctx)
}

// ExportYAML 从 DB 真源导出 rules.yaml 物料文本（含列名关键词映射）。
func (s *Service) ExportYAML(ctx context.Context) ([]byte, error) {
	rules, err := s.store.ListRuleDefinitions(ctx)
	if err != nil {
		return nil, err
	}
	hints, err := s.store.ListColumnKeywords(ctx)
	if err != nil {
		return nil, err
	}
	return domainrule.MarshalYAMLFile(rules, hints)
}

// ColumnKeywords 读取当前列名关键词映射（DB 为空时返回内置默认）。
func (s *Service) ColumnKeywords(ctx context.Context) (map[string][]string, error) {
	hints, err := s.store.ListColumnKeywords(ctx)
	if err != nil {
		return nil, err
	}
	if len(hints) == 0 {
		return domainrule.DefaultColumnHints(), nil
	}
	return hints, nil
}

// SetColumnKeywords 校验并替换列名关键词映射；空映射恢复内置默认。
// 返回替换后的生效映射。
func (s *Service) SetColumnKeywords(ctx context.Context, hints map[string][]string) (map[string][]string, error) {
	if len(hints) == 0 {
		hints = domainrule.DefaultColumnHints()
	}
	for t, kws := range hints {
		if t == "" {
			return nil, fmt.Errorf("关键词映射的敏感类型不能为空")
		}
		if len(kws) == 0 {
			return nil, fmt.Errorf("敏感类型 %s 的关键词列表不能为空", t)
		}
		for _, kw := range kws {
			if kw == "" {
				return nil, fmt.Errorf("敏感类型 %s 存在空白关键词", t)
			}
		}
	}
	if err := s.store.ReplaceColumnKeywords(ctx, hints); err != nil {
		return nil, fmt.Errorf("保存列名关键词失败：%w", err)
	}
	return s.ColumnKeywords(ctx)
}
