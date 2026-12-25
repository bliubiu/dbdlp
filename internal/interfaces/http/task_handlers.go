package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"dbdlp/internal/application/scan"
	"dbdlp/internal/domain/port"
)

// 本文件实现扫描任务端点：列表、创建、详情、进度、暂停、恢复、重试、删除。

// createTaskRequest 新建扫描任务请求体。
// dataSourceId：单数据源（同步执行，返回 taskId）；
// dataSourceIds：多数据源（后台并发执行，默认并发数 3，返回受理/跳过明细），二者互斥。
type createTaskRequest struct {
	DataSourceID  string          `json:"dataSourceId"`
	DataSourceIDs []string        `json:"dataSourceIds"`
	Parallel      int             `json:"parallel"`
	Scope         *port.ScanScope `json:"scope"`
	SampleRows    int             `json:"sampleRows"`
	BatchSize     int             `json:"batchSize"`
	Concurrency   int             `json:"concurrency"`
	LowPeakWindow string          `json:"lowPeakWindow"`
}

// handleListTasks 任务列表（服务端分页）。
func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	page, limit, err := parsePageLimit(r)
	if err != nil {
		writeError(w, err)
		return
	}
	q := r.URL.Query()
	f := port.TaskFilter{
		DataSourceID: strings.TrimSpace(q.Get("dataSourceId")),
		Status:       port.TaskStatus(strings.TrimSpace(q.Get("status"))),
		Page:         page, Limit: limit,
	}
	res, serr := s.store.ListTasks(r.Context(), f)
	if serr != nil {
		writeAPIError(w, errInternal("查询任务列表失败"))
		return
	}
	writeData(w, pageDataOf(newTaskViews(res.Items, s.dataSourceNames(r.Context())), res.Total, res.Page, res.Limit, res.HasMore))
}

// handleCreateTask 新建扫描任务：同一数据源存在运行中任务时拒绝（3001）。
func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	if s.scanSvc == nil {
		writeAPIError(w, errInternal("扫描服务未初始化"))
		return
	}
	var req createTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.SampleRows != 0 && (req.SampleRows < 1 || req.SampleRows > 1000) {
		writeAPIError(w, errInvalid("采样行数必须为 1 到 1000 之间的整数"))
		return
	}
	if req.BatchSize != 0 && (req.BatchSize < 1 || req.BatchSize > 500) {
		writeAPIError(w, errInvalid("批大小必须为 1 到 500 之间的整数"))
		return
	}
	if req.Concurrency != 0 && (req.Concurrency < 1 || req.Concurrency > 4) {
		writeAPIError(w, errInvalid("并发度必须为 1 到 4 之间的整数"))
		return
	}
	if len(req.DataSourceIDs) > 0 {
		if strings.TrimSpace(req.DataSourceID) != "" {
			writeAPIError(w, errInvalid("dataSourceId 与 dataSourceIds 不能同时提供"))
			return
		}
		s.createBatchTasks(w, r, &req)
		return
	}
	dsID := strings.TrimSpace(req.DataSourceID)
	if dsID == "" {
		writeAPIError(w, errInvalid("数据源标识不能为空"))
		return
	}
	if _, err := s.store.GetDataSource(r.Context(), dsID); err != nil {
		writeAPIError(w, errNotFound("指定的数据源不存在或已删除"))
		return
	}
	running, cerr := s.store.CountRunningTasksBySource(r.Context(), dsID)
	if cerr != nil {
		writeAPIError(w, errInternal("校验运行中任务失败"))
		return
	}
	if running > 0 {
		s.audit(r.Context(), currentUser(r.Context()).Username, actionTaskStart, "scan_task", dsID,
			"启动被拒绝：该数据源存在运行中的任务", auditResultFailed, "", clientIP(r))
		writeAPIError(w, errTaskConflict("该数据源已有运行中的任务，不能重复启动"))
		return
	}
	actor := currentUser(r.Context()).Username
	opts := scan.RunOptions{
		SampleRows: req.SampleRows, BatchSize: req.BatchSize,
		Concurrency: req.Concurrency, LowPeakWindow: strings.TrimSpace(req.LowPeakWindow),
	}
	// 发起即异步执行并自动导出 HTML 审计报告：立即返回 taskId，执行在后台继续。
	taskID, err := s.scanSvc.Start(r.Context(), dsID, "html", s.reportOutDir, opts)
	if err != nil {
		s.audit(r.Context(), actor, actionTaskStart, "scan_task", dsID, "启动扫描任务失败", auditResultFailed, err.Error(), clientIP(r))
		s.log(r.Context(), port.LevelERROR, "启动扫描任务失败",
			port.Field{Key: "数据源ID", Value: dsID},
			port.Field{Key: "原因", Value: err.Error()})
		writeAPIError(w, errInternal("启动扫描任务失败："+err.Error()))
		return
	}
	detail := "启动扫描任务 " + taskID
	if req.SampleRows != 0 || req.BatchSize != 0 || req.Concurrency != 0 || opts.LowPeakWindow != "" {
		detail += fmt.Sprintf("（采样行数=%d，批大小=%d，并发度=%d，低峰窗口=%s）",
			req.SampleRows, req.BatchSize, req.Concurrency, opts.LowPeakWindow)
	}
	s.audit(r.Context(), actor, actionTaskStart, "scan_task", taskID, detail, auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "启动扫描任务",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "数据源ID", Value: dsID},
		port.Field{Key: "操作者", Value: actor})
	writeData(w, map[string]any{"taskId": taskID})
}

// batchSkip 批量发起时单个数据源的跳过明细。
type batchSkip struct {
	DataSourceID string `json:"dataSourceId"`
	Reason       string `json:"reason"`
}

// maxBatchDataSources 单次批量发起的数据源数量上限。
const maxBatchDataSources = 20

// maxBatchParallel 批量并发数上限。
const maxBatchParallel = 8

// createBatchTasks 批量发起扫描：逐个校验存在性与运行互斥，受理项后台并发执行（默认并发数 3）。
// 校验不通过的项逐条给出中文原因，不阻断其余数据源。
func (s *Server) createBatchTasks(w http.ResponseWriter, r *http.Request, req *createTaskRequest) {
	seen := make(map[string]bool, len(req.DataSourceIDs))
	var ids []string
	for _, raw := range req.DataSourceIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		writeAPIError(w, errInvalid("数据源标识不能为空"))
		return
	}
	if len(ids) > maxBatchDataSources {
		writeAPIError(w, errInvalid(fmt.Sprintf("单次批量发起最多支持 %d 个数据源", maxBatchDataSources)))
		return
	}
	parallel := req.Parallel
	if parallel == 0 {
		parallel = scan.DefaultBatchParallel
	}
	if parallel < 1 || parallel > maxBatchParallel {
		writeAPIError(w, errInvalid(fmt.Sprintf("任务并发数必须为 1 到 %d 之间的整数", maxBatchParallel)))
		return
	}
	actor := currentUser(r.Context()).Username
	var runnable []string
	var skipped []batchSkip
	for _, id := range ids {
		if _, err := s.store.GetDataSource(r.Context(), id); err != nil {
			skipped = append(skipped, batchSkip{DataSourceID: id, Reason: "数据源不存在或已删除"})
			continue
		}
		running, cerr := s.store.CountRunningTasksBySource(r.Context(), id)
		if cerr != nil {
			writeAPIError(w, errInternal("校验运行中任务失败"))
			return
		}
		if running > 0 {
			s.audit(r.Context(), actor, actionTaskStart, "scan_task", id,
				"批量发起被拒绝：该数据源存在运行中的任务", auditResultFailed, "", clientIP(r))
			skipped = append(skipped, batchSkip{DataSourceID: id, Reason: "该数据源已有运行中的任务，不能重复启动"})
			continue
		}
		runnable = append(runnable, id)
	}
	// 受理项后台并发执行：任务创建与执行不阻塞本次响应；完成后自动导出 HTML 报告。
	opts := scan.RunOptions{
		SampleRows: req.SampleRows, BatchSize: req.BatchSize,
		Concurrency: req.Concurrency, LowPeakWindow: strings.TrimSpace(req.LowPeakWindow),
	}
	s.scanSvc.RunBatchWithOptions(r.Context(), runnable, parallel, "html", s.reportOutDir, opts)
	s.audit(r.Context(), actor, actionTaskStart, "scan_task", "",
		fmt.Sprintf("批量发起扫描任务：受理 %d 个数据源，跳过 %d 个，任务并发数 %d", len(runnable), len(skipped), parallel),
		auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "批量发起扫描任务",
		port.Field{Key: "受理数", Value: fmt.Sprintf("%d", len(runnable))},
		port.Field{Key: "跳过数", Value: fmt.Sprintf("%d", len(skipped))},
		port.Field{Key: "任务并发数", Value: fmt.Sprintf("%d", parallel)},
		port.Field{Key: "操作者", Value: actor})
	message := "批量扫描任务已受理"
	if len(runnable) == 0 {
		message = "没有可发起的数据源"
	} else {
		message = fmt.Sprintf("已受理 %d 个扫描任务，按任务并发数 %d 依次执行；同一数据源同时仅允许一个运行中任务", len(runnable), parallel)
	}
	writeData(w, map[string]any{
		"accepted": runnable,
		"skipped":  skipped,
		"parallel": parallel,
		"message":  message,
	})
}

// handleGetTask 任务详情（含解析后的汇总与失败对象清单，供控制台重试用）。
func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.mustTask(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, s.enrichTaskDetailView(r.Context(), t.ID, newTaskView(t, s.dataSourceNames(r.Context()))))
}

// handleTaskProgress 任务进度。
func (s *Server) handleTaskProgress(w http.ResponseWriter, r *http.Request) {
	t, err := s.mustTask(r)
	if err != nil {
		writeError(w, err)
		return
	}
	view := newTaskView(t, s.dataSourceNames(r.Context()))
	stats, serr := s.store.CountTaskProgress(r.Context(), t.ID)
	if serr != nil {
		writeAPIError(w, errInternal("统计任务进度失败"))
		return
	}
	totalTables := view.Summary.TableCount
	if totalTables <= 0 {
		totalTables = stats.Tables
	}
	totalColumns := view.Summary.ColumnCount
	if totalColumns <= 0 {
		totalColumns = stats.Columns
	}
	// 已完成表数取真实 done 断点数，不能用元数据表数代替（否则运行中进度虚高）。
	doneTables := stats.CheckpointsDone
	writeData(w, map[string]any{
		"status":       view.Status,
		"doneTables":   minInt(doneTables, totalTables),
		"totalTables":  totalTables,
		"doneColumns":  minInt(stats.Columns, totalColumns),
		"totalColumns": totalColumns,
		"failedCount":  view.Summary.FailedCount,
	})
}

// handlePauseTask 暂停任务：仅运行中任务可暂停。
func (s *Server) handlePauseTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.mustTask(r)
	if err != nil {
		writeError(w, err)
		return
	}
	actor := currentUser(r.Context()).Username
	if s.scanSvc == nil {
		writeAPIError(w, errInternal("扫描服务未初始化"))
		return
	}
	if err := s.scanSvc.PauseTask(r.Context(), t.ID); err != nil {
		s.audit(r.Context(), actor, actionTaskPause, "scan_task", t.ID,
			"暂停任务失败", auditResultFailed, err.Error(), clientIP(r))
		if errors.Is(err, scan.ErrTaskNotRetryable) {
			writeAPIError(w, errTaskConflict(err.Error()))
			return
		}
		writeAPIError(w, errInternal("暂停任务失败："+err.Error()))
		return
	}
	s.audit(r.Context(), actor, actionTaskPause, "scan_task", t.ID,
		"暂停扫描任务并保留断点", auditResultOK, "", clientIP(r))
	writeDataMessage(w, map[string]any{"status": string(port.TaskStatusPaused)},
		"任务已暂停，已完成的表与断点已保留，可在任务详情页继续扫描")
}

// handleResumeTask 恢复任务：暂停或失败的任务可恢复。
func (s *Server) handleResumeTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.mustTask(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if t.Status != port.TaskStatusPaused && t.Status != port.TaskStatusFailed && t.Status != port.TaskStatusPartial {
		s.audit(r.Context(), currentUser(r.Context()).Username, actionTaskResume, "scan_task", t.ID,
			"恢复被拒绝：任务状态不允许恢复", auditResultFailed, "", clientIP(r))
		writeAPIError(w, errTaskConflict(fmt.Sprintf("任务当前状态为 %s，只有暂停或失败的任务可以恢复", t.Status)))
		return
	}
	actor := currentUser(r.Context()).Username
	if s.scanSvc == nil {
		writeAPIError(w, errInternal("扫描服务未初始化"))
		return
	}
	if err := s.scanSvc.StartResume(r.Context(), t.ID, "html", s.reportOutDir); err != nil {
		s.audit(r.Context(), actor, actionTaskResume, "scan_task", t.ID,
			"恢复任务失败", auditResultFailed, err.Error(), clientIP(r))
		if errors.Is(err, scan.ErrTaskNotRetryable) {
			writeAPIError(w, errTaskConflict(err.Error()))
			return
		}
		writeAPIError(w, errInternal("恢复任务失败："+err.Error()))
		return
	}
	s.audit(r.Context(), actor, actionTaskResume, "scan_task", t.ID,
		"恢复扫描任务并从断点续扫", auditResultOK, "", clientIP(r))
	writeDataMessage(w, map[string]any{"status": string(port.TaskStatusRunning)},
		"任务已恢复执行，正在从断点继续扫描未完成的表")
}

// handleRetryTask 重试失败对象：仅重扫失败表，已成功的表不重复扫描、不重复入库。
//
// 请求体可选 targetIds：指定要重试的表（形如「模式/表」）；为空表示重试全部失败表。
func (s *Server) handleRetryTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.mustTask(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		TargetIDs []string `json:"targetIds"`
	}
	if r.ContentLength > 0 {
		if derr := decodeJSON(w, r, &req); derr != nil {
			writeError(w, derr)
			return
		}
	}
	if s.scanSvc == nil {
		writeAPIError(w, errInternal("扫描服务未初始化"))
		return
	}
	if t.Status != port.TaskStatusFailed && t.Status != port.TaskStatusPartial {
		s.audit(r.Context(), currentUser(r.Context()).Username, actionTaskRetry, "scan_task", t.ID,
			"重试被拒绝：任务状态不允许重试", auditResultFailed, "", clientIP(r))
		writeAPIError(w, errTaskConflict(fmt.Sprintf("任务当前状态为 %s，只有失败或部分失败的任务可以重试", t.Status)))
		return
	}
	actor := currentUser(r.Context()).Username
	res, rerr := s.scanSvc.RetryFailedTables(r.Context(), t.ID, req.TargetIDs, "html", s.reportOutDir)
	if rerr != nil {
		s.audit(r.Context(), actor, actionTaskRetry, "scan_task", t.ID, "重试失败对象失败", auditResultFailed, rerr.Error(), clientIP(r))
		s.log(r.Context(), port.LevelERROR, "重试失败对象失败",
			port.Field{Key: "任务", Value: t.ID},
			port.Field{Key: "操作者", Value: actor},
			port.Field{Key: "原因", Value: rerr.Error()})
		writeAPIError(w, retryErrorOf(rerr))
		return
	}
	s.audit(r.Context(), actor, actionTaskRetry, "scan_task", t.ID,
		fmt.Sprintf("重试失败对象 %d 个，新增台账 %d 条，剩余失败 %d 张", res.Retried, res.NewFindings, res.Remaining),
		auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "重试失败对象",
		port.Field{Key: "任务", Value: t.ID},
		port.Field{Key: "操作者", Value: actor},
		port.Field{Key: "重试表数", Value: fmt.Sprintf("%d", res.Retried)},
		port.Field{Key: "剩余失败表", Value: fmt.Sprintf("%d", res.Remaining)})
	writeData(w, map[string]any{
		"retried":     res.Retried,
		"newFindings": res.NewFindings,
		"remaining":   res.Remaining,
		"status":      string(res.Status),
	})
}

// handleDeleteTask 删除扫描任务及其产出（元数据、字段台账、断点、报告记录与文件）；
// 运行中的任务拒绝删除，需先暂停或等待结束。
func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.mustTask(r)
	if err != nil {
		writeError(w, err)
		return
	}
	actor := currentUser(r.Context()).Username
	if t.Status == port.TaskStatusRunning || t.Status == port.TaskStatusPending {
		s.audit(r.Context(), actor, actionTaskDelete, "scan_task", t.ID,
			"删除被拒绝：任务正在运行", auditResultFailed, "", clientIP(r))
		writeAPIError(w, errTaskConflict(fmt.Sprintf("任务当前状态为 %s，请先暂停或等待任务结束后再删除", t.Status)))
		return
	}
	files, derr := s.store.DeleteTask(r.Context(), t.ID)
	if derr != nil {
		s.audit(r.Context(), actor, actionTaskDelete, "scan_task", t.ID,
			"删除扫描任务失败", auditResultFailed, derr.Error(), clientIP(r))
		s.log(r.Context(), port.LevelERROR, "删除扫描任务失败",
			port.Field{Key: "任务", Value: t.ID},
			port.Field{Key: "操作者", Value: actor},
			port.Field{Key: "原因", Value: derr.Error()})
		writeAPIError(w, errInternal("删除扫描任务失败，请稍后重试"))
		return
	}
	for _, path := range files {
		if rerr := os.Remove(path); rerr != nil && !os.IsNotExist(rerr) {
			s.log(r.Context(), port.LevelWARN, "清理任务报告文件失败",
				port.Field{Key: "任务", Value: t.ID},
				port.Field{Key: "文件", Value: path},
				port.Field{Key: "原因", Value: rerr.Error()})
		}
	}
	s.audit(r.Context(), actor, actionTaskDelete, "scan_task", t.ID,
		fmt.Sprintf("删除扫描任务及其产出，清理报告文件 %d 个", len(files)), auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "删除扫描任务",
		port.Field{Key: "任务", Value: t.ID},
		port.Field{Key: "操作者", Value: actor},
		port.Field{Key: "清理报告文件数", Value: fmt.Sprintf("%d", len(files))})
	writeData(w, map[string]any{})
}

// retryErrorOf 把应用层错误映射为业务错误码：状态冲突 3001、无失败表/对象不存在 1004、其余 5000。
func retryErrorOf(err error) *apiError {
	switch {
	case errors.Is(err, scan.ErrTaskNotRetryable):
		return errTaskConflict(err.Error())
	case errors.Is(err, scan.ErrNoFailedTable), errors.Is(err, scan.ErrTargetNotFailed):
		return errNotFound(err.Error())
	default:
		return errInternal("重试失败：" + err.Error())
	}
}

// mustTask 按路径参数读取任务；不存在返回 1004。
func (s *Server) mustTask(r *http.Request) (port.ScanTask, error) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		return port.ScanTask{}, errInvalid("任务标识不能为空")
	}
	t, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		return port.ScanTask{}, errNotFound("指定的扫描任务不存在")
	}
	return t, nil
}

// minInt 返回两数较小值。
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
