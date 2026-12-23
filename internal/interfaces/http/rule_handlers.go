package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"dbdlp/internal/domain/port"
)

// 本文件实现规则真源（DB）的增删改与 rules.yaml 物料导入导出。

type ruleWriteRequest struct {
	RuleID        string       `json:"ruleId"`
	SensitiveType string       `json:"sensitiveType"`
	Enabled       bool         `json:"enabled"`
	Regex         string       `json:"regex"`
	Verifier      string       `json:"verifier"`
	Threshold     float64      `json:"threshold"`
	Bytescan      BytescanView `json:"bytescan"`
	Dictionary    []string     `json:"dictionary"`
	DictKind      string       `json:"dictKind"`
}

func (in ruleWriteRequest) toRule(custom bool) port.Rule {
	return port.Rule{
		RuleID:        strings.TrimSpace(in.RuleID),
		SensitiveType: strings.TrimSpace(in.SensitiveType),
		Enabled:       in.Enabled,
		Custom:        custom,
		Regex:         in.Regex,
		Verifier:      strings.TrimSpace(in.Verifier),
		Threshold:     in.Threshold,
		Bytescan: port.BytescanSpec{
			MinLen: in.Bytescan.MinLen, MaxLen: in.Bytescan.MaxLen,
			DigitsOnly: in.Bytescan.DigitsOnly, PrefixBytes: in.Bytescan.PrefixBytes,
		},
		Dictionary: in.Dictionary,
		DictKind:   strings.TrimSpace(in.DictKind),
	}
}

func (s *Server) writeRuleResult(w http.ResponseWriter, rules []port.Rule, version string) {
	writeData(w, map[string]any{"version": version, "rules": newRuleViews(rules)})
}

func (s *Server) requireRuleSvc(w http.ResponseWriter) bool {
	if s.ruleSvc == nil {
		writeAPIError(w, errInternal("规则服务未初始化"))
		return false
	}
	return true
}

// handleCreateRule 新增自定义规则。
func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	var req ruleWriteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	rules, version, err := s.ruleSvc.Upsert(r.Context(), req.toRule(true))
	if err != nil {
		writeAPIError(w, errInvalid("保存规则失败："+err.Error()))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "rule.create", "rule_definition", req.RuleID,
		"新增或更新规则 "+req.RuleID, auditResultOK, "", clientIP(r))
	s.writeRuleResult(w, rules, version)
}

// handleUpdateRule 调整已有规则（启停、正则、阈值、校验器等）。
func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, errInvalid("规则标识不能为空"))
		return
	}
	var req ruleWriteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	req.RuleID = id
	rules, version, err := s.ruleSvc.Upsert(r.Context(), req.toRule(false))
	if err != nil {
		writeAPIError(w, errInvalid("调整规则失败："+err.Error()))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "rule.update", "rule_definition", id,
		"调整规则 "+id, auditResultOK, "", clientIP(r))
	s.writeRuleResult(w, rules, version)
}

// handleDeleteRule 删除自定义规则（内置规则仅可停用）。
func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, errInvalid("规则标识不能为空"))
		return
	}
	rules, version, err := s.ruleSvc.Delete(r.Context(), id)
	if err != nil {
		writeAPIError(w, errInvalid("删除规则失败："+err.Error()))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "rule.delete", "rule_definition", id,
		"删除规则 "+id, auditResultOK, "", clientIP(r))
	s.writeRuleResult(w, rules, version)
}

// handleGetColumnKeywords 读取列名关键词映射（DB 为空回内置默认）。
func (s *Server) handleGetColumnKeywords(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	hints, err := s.ruleSvc.ColumnKeywords(r.Context())
	if err != nil {
		writeAPIError(w, errInternal("读取列名关键词失败"))
		return
	}
	writeData(w, map[string]any{"keywords": hints})
}

// handleSetColumnKeywords 替换列名关键词映射；空映射恢复内置默认。
func (s *Server) handleSetColumnKeywords(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	var req struct {
		Keywords map[string][]string `json:"keywords"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	hints, err := s.ruleSvc.SetColumnKeywords(r.Context(), req.Keywords)
	if err != nil {
		writeAPIError(w, errInvalid("保存列名关键词失败："+err.Error()))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "rule.keywords.update", "column_keyword", "",
		"更新列名关键词映射", auditResultOK, "", clientIP(r))
	writeData(w, map[string]any{"keywords": hints})
}

// handleImportRules 导入 rules.yaml 物料到 DB 真源。
func (s *Server) handleImportRules(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeAPIError(w, errInvalid("规则物料内容不能为空"))
		return
	}
	rules, version, err := s.ruleSvc.ImportYAML(r.Context(), []byte(req.Content))
	if err != nil {
		writeAPIError(w, errInvalid("导入规则失败："+err.Error()))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "rule.import", "rule_definition", "",
		"导入规则物料，当前版本 "+version, auditResultOK, "", clientIP(r))
	s.writeRuleResult(w, rules, version)
}

// handleExportRules 从 DB 真源导出 rules.yaml 物料。
func (s *Server) handleExportRules(w http.ResponseWriter, r *http.Request) {
	if !s.requireRuleSvc(w) {
		return
	}
	data, err := s.ruleSvc.ExportYAML(r.Context())
	if err != nil {
		writeAPIError(w, errInternal("导出规则物料失败"))
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rules.yaml"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		s.log(r.Context(), port.LevelWARN, "写出规则物料失败",
			port.Field{Key: "原因", Value: fmt.Sprint(err)})
	}
}
