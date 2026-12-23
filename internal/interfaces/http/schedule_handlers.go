package httpapi

import (
	"net/http"
	"strings"
	"time"

	application "dbdlp/internal/application"
	"dbdlp/internal/application/schedule"
	"dbdlp/internal/domain/port"
)

// 本文件实现定时扫描计划的增删改查与启停（周期调度）。

type scheduleWriteRequest struct {
	Name          string   `json:"name"`
	DataSourceIDs []string `json:"dataSourceIds"`
	Parallel      int      `json:"parallel"`
	CronExpr      string   `json:"cronExpr"`
	Enabled       bool     `json:"enabled"`
}

// validateSchedule 计划写入参数校验；返回归一化后的字段。
func validateSchedule(req scheduleWriteRequest) (string, []string, int, string, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return "", nil, 0, "", errInvalid("计划名称不能为空")
	}
	ids := make([]string, 0, len(req.DataSourceIDs))
	seen := map[string]bool{}
	for _, id := range req.DataSourceIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return "", nil, 0, "", errInvalid("至少选择一个数据源")
	}
	if len(ids) > 20 {
		return "", nil, 0, "", errInvalid("单个计划最多关联 20 个数据源")
	}
	parallel := req.Parallel
	if parallel <= 0 {
		parallel = 3
	}
	if parallel < 1 || parallel > 8 {
		return "", nil, 0, "", errInvalid("任务并发数必须为 1 到 8 之间的整数")
	}
	cron := strings.TrimSpace(req.CronExpr)
	if _, cerr := schedule.ParseCron(cron, time.Now()); cerr != nil {
		return "", nil, 0, "", errInvalid(cerr.Error())
	}
	return name, ids, parallel, cron, nil
}

func scheduleView(p port.ScanSchedule) map[string]any {
	return map[string]any{
		"id": p.ID, "name": p.Name, "dataSourceIds": p.DataSourceIDs,
		"parallel": p.Parallel, "cronExpr": p.CronExpr, "enabled": p.Enabled,
		"lastRunAt": p.LastRunAt, "nextRunAt": p.NextRunAt,
		"createdAt": p.CreatedAt, "updatedAt": p.UpdatedAt,
	}
}

func (s *Server) requireScheduleSvc(w http.ResponseWriter) bool {
	if s.scheduleSvc == nil {
		writeAPIError(w, errInternal("调度服务未初始化"))
		return false
	}
	return true
}

// handleListSchedules 计划列表。
func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	if !s.requireScheduleSvc(w) {
		return
	}
	plans, err := s.store.ListSchedules(r.Context())
	if err != nil {
		writeAPIError(w, errInternal("读取扫描计划失败"))
		return
	}
	items := make([]map[string]any, 0, len(plans))
	for _, p := range plans {
		items = append(items, scheduleView(p))
	}
	writeData(w, items)
}

// handleCreateSchedule 新建计划（校验数据源存在性，计算首次触发时间）。
func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	if !s.requireScheduleSvc(w) {
		return
	}
	var req scheduleWriteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	name, ids, parallel, cron, verr := validateSchedule(req)
	if verr != nil {
		writeError(w, verr)
		return
	}
	for _, id := range ids {
		if _, gerr := s.store.GetDataSource(r.Context(), id); gerr != nil {
			writeAPIError(w, errInvalid("数据源不存在或已删除："+id))
			return
		}
	}
	next, cerr := schedule.ParseCron(cron, time.Now())
	if cerr != nil {
		writeAPIError(w, errInvalid(cerr.Error()))
		return
	}
	plan := port.ScanSchedule{
		ID: application.GenID(), Name: name, DataSourceIDs: ids, Parallel: parallel,
		CronExpr: cron, Enabled: req.Enabled, NextRunAt: next.Format("2006-01-02 15:04:05"),
	}
	if err := s.store.CreateSchedule(r.Context(), plan); err != nil {
		writeAPIError(w, errInternal("保存扫描计划失败"))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "schedule.create", "scan_schedule", plan.ID,
		"新建扫描计划 "+name, auditResultOK, "", clientIP(r))
	writeData(w, scheduleView(plan))
}

// handleUpdateSchedule 调整计划（含启停；启停只改 enabled 字段）。
func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	if !s.requireScheduleSvc(w) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	plan, err := s.store.GetSchedule(r.Context(), id)
	if err != nil {
		writeAPIError(w, errNotFound("扫描计划不存在或已删除"))
		return
	}
	var req scheduleWriteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	// 局部启停：仅 enabled 字段的请求体
	if req.Name == "" && len(req.DataSourceIDs) == 0 && req.CronExpr == "" {
		plan.Enabled = req.Enabled
	} else {
		name, ids, parallel, cron, verr := validateSchedule(req)
		if verr != nil {
			writeError(w, verr)
			return
		}
		plan.Name = name
		plan.DataSourceIDs = ids
		plan.Parallel = parallel
		plan.CronExpr = cron
		plan.Enabled = req.Enabled
		if next, cerr := schedule.ParseCron(cron, time.Now()); cerr == nil {
			plan.NextRunAt = next.Format("2006-01-02 15:04:05")
		}
	}
	if err := s.store.UpdateSchedule(r.Context(), plan); err != nil {
		writeAPIError(w, errInternal("更新扫描计划失败"))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "schedule.update", "scan_schedule", id,
		"调整扫描计划 "+plan.Name, auditResultOK, "", clientIP(r))
	writeData(w, scheduleView(plan))
}

// handleDeleteSchedule 删除计划。
func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if !s.requireScheduleSvc(w) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if _, err := s.store.GetSchedule(r.Context(), id); err != nil {
		writeAPIError(w, errNotFound("扫描计划不存在或已删除"))
		return
	}
	if err := s.store.DeleteSchedule(r.Context(), id); err != nil {
		writeAPIError(w, errInternal("删除扫描计划失败"))
		return
	}
	s.audit(r.Context(), currentUser(r.Context()).Username, "schedule.delete", "scan_schedule", id,
		"删除扫描计划 "+id, auditResultOK, "", clientIP(r))
	writeData(w, map[string]any{"deleted": id})
}

// handleRunSchedule 立即触发一次计划（下次触发时间顺延）。
func (s *Server) handleRunSchedule(w http.ResponseWriter, r *http.Request) {
	if !s.requireScheduleSvc(w) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	plan, err := s.store.GetSchedule(r.Context(), id)
	if err != nil {
		writeAPIError(w, errNotFound("扫描计划不存在或已删除"))
		return
	}
	next, cerr := schedule.ParseCron(plan.CronExpr, time.Now())
	if cerr == nil {
		plan.NextRunAt = next.Format("2006-01-02 15:04:05")
		_ = s.store.UpdateSchedule(r.Context(), plan)
	}
	s.scanSvc.RunBatch(r.Context(), plan.DataSourceIDs, plan.Parallel, "html", s.reportOutDir)
	s.audit(r.Context(), currentUser(r.Context()).Username, "schedule.run", "scan_schedule", id,
		"手动触发扫描计划 "+plan.Name, auditResultOK, "", clientIP(r))
	writeData(w, map[string]any{"triggered": id, "dataSourceCount": len(plan.DataSourceIDs)})
}
