package httpapi

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"dbdlp/internal/application"
	"dbdlp/internal/domain/port"
	domainrule "dbdlp/internal/domain/rule"
)

// 本文件实现规则、报告、仪表盘、审计日志与配置只读回显端点。

// handleListRules 规则清单：当前版本返回完整规则，指定历史版本返回快照（含正文；旧快照仅摘要）。
func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	version := strings.TrimSpace(r.URL.Query().Get("version"))
	if s.rulesLoader == nil {
		writeAPIError(w, errRuleLoad("规则加载器未初始化"))
		return
	}
	rules, currentVersion, err := s.rulesLoader()
	if err != nil {
		s.log(r.Context(), port.LevelERROR, "加载规则失败",
			port.Field{Key: "原因", Value: err.Error()})
		writeAPIError(w, errRuleLoad("规则文件校验失败："+err.Error()))
		return
	}
	if version == "" || version == currentVersion {
		writeData(w, map[string]any{
			"version": currentVersion,
			"rules":   newRuleViews(rules),
		})
		return
	}
	// 历史版本：新快照含完整规则正文；旧快照仅含正则摘要时按摘要回显。
	snap, serr := s.store.ListRulesByVersion(r.Context(), version)
	if serr != nil {
		writeAPIError(w, errInternal("查询规则版本快照失败"))
		return
	}
	if len(snap) == 0 {
		writeAPIError(w, errNotFound("指定的规则版本快照不存在"))
		return
	}
	if domainrule.SnapshotHasFullBody(snap) {
		writeData(w, map[string]any{
			"version": version,
			"rules":   newRuleViews(snap),
		})
		return
	}
	writeDataMessage(w, map[string]any{
		"version": version,
		"rules":   newRuleViews(snap),
	}, "历史规则版本为旧版快照，仅保留正则摘要（regexDigest），正则正文不可还原")
}

// handleListRuleSnapshots 规则版本快照列表。
func (s *Server) handleListRuleSnapshots(w http.ResponseWriter, r *http.Request) {
	page, limit, err := parsePageLimit(r)
	if err != nil {
		writeError(w, err)
		return
	}
	res, serr := s.store.ListRuleSnapshots(r.Context(), port.Pagination{Page: page, Limit: limit})
	if serr != nil {
		writeAPIError(w, errInternal("查询规则版本快照失败"))
		return
	}
	writeData(w, pageDataOf(res.Items, res.Total, res.Page, res.Limit, res.HasMore))
}

// createReportRequest 生成报告请求体。
type createReportRequest struct {
	TaskID  string   `json:"taskId"`
	Formats []string `json:"formats"`
}

// reportResultItem 单个格式的生成结果。
type reportResultItem struct {
	Format     string `json:"format"`
	ArtifactID string `json:"artifactId"`
	FilePath   string `json:"filePath"`
}

// handleCreateReport 生成报告：写 report_artifact 并记审计。
func (s *Server) handleCreateReport(w http.ResponseWriter, r *http.Request) {
	var req createReportRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	taskID := strings.TrimSpace(req.TaskID)
	if taskID == "" {
		writeAPIError(w, errInvalid("任务标识不能为空"))
		return
	}
	if _, err := s.store.GetTask(r.Context(), taskID); err != nil {
		writeAPIError(w, errNotFound("指定的扫描任务不存在"))
		return
	}
	if len(req.Formats) == 0 {
		writeAPIError(w, errInvalid("报告格式不能为空，可选值：excel、html、json"))
		return
	}
	if s.reporterFactory == nil {
		writeAPIError(w, errInternal("报告器工厂未初始化"))
		return
	}
	bundle, berr := s.buildReportBundle(r, taskID)
	if berr != nil {
		writeError(w, berr)
		return
	}
	actor := currentUser(r.Context()).Username
	results := make([]reportResultItem, 0, len(req.Formats))
	for _, format := range req.Formats {
		f := strings.ToLower(strings.TrimSpace(format))
		switch port.ReportFormat(f) {
		case port.FormatExcel, port.FormatHTML, port.FormatJSON:
		default:
			s.audit(r.Context(), actor, actionReportExp, "scan_task", taskID,
				"生成报告失败：格式不支持 "+f, auditResultFailed, "", clientIP(r))
			writeAPIError(w, errInvalid("报告格式不支持，可选值：excel、html、json"))
			return
		}
		reporter, rerr := s.reporterFactory(port.ReportFormat(f))
		if rerr != nil {
			writeAPIError(w, errInternal("构建报告器失败："+rerr.Error()))
			return
		}
		path, eerr := reporter.Export(r.Context(), bundle, s.reportOutDir)
		if eerr != nil {
			s.audit(r.Context(), actor, actionReportExp, "scan_task", taskID,
				"生成报告失败："+f, auditResultFailed, eerr.Error(), clientIP(r))
			writeAPIError(w, errInternal("生成报告失败："+eerr.Error()))
			return
		}
		artifact := port.ReportArtifact{
			ID: application.GenID(), TaskID: taskID, Format: f, FilePath: path, GeneratedBy: actor,
			CreatedAt: port.NowText(), UpdatedAt: port.NowText(),
		}
		if info, serr := os.Stat(path); serr == nil {
			artifact.FileSize = info.Size()
		}
		if err := s.store.SaveReportArtifact(r.Context(), artifact); err != nil {
			writeAPIError(w, errInternal("保存报告产物记录失败"))
			return
		}
		results = append(results, reportResultItem{Format: f, ArtifactID: artifact.ID, FilePath: path})
	}
	s.audit(r.Context(), actor, actionReportExp, "scan_task", taskID,
		fmt.Sprintf("导出报告 %d 个格式", len(results)), auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "导出报告",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "格式数", Value: fmt.Sprintf("%d", len(results))},
		port.Field{Key: "操作者", Value: actor})
	writeData(w, results)
}

// reportArtifactView 报告列表视图：camelCase 字段 + 文件存在性标记。
type reportArtifactView struct {
	ID          string `json:"id"`
	TaskID      string `json:"taskId"`
	Format      string `json:"format"`
	FilePath    string `json:"filePath"`
	FileSize    int64  `json:"fileSize"`
	GeneratedBy string `json:"generatedBy"`
	CreatedAt   string `json:"createdAt"`
	Status      string `json:"status"`
	FileMissing bool   `json:"fileMissing"`
}

// handleListReports 报告列表：逐条检测产物文件是否存在，失效记录标记 fileMissing。
func (s *Server) handleListReports(w http.ResponseWriter, r *http.Request) {
	page, limit, err := parsePageLimit(r)
	if err != nil {
		writeError(w, err)
		return
	}
	taskID := strings.TrimSpace(r.URL.Query().Get("taskId"))
	res, rerr := s.store.ListReports(r.Context(), taskID, port.Pagination{Page: page, Limit: limit})
	if rerr != nil {
		writeAPIError(w, errInternal("查询报告列表失败"))
		return
	}
	views := make([]reportArtifactView, 0, len(res.Items))
	for _, item := range res.Items {
		view := reportArtifactView{
			ID: item.ID, TaskID: item.TaskID, Format: item.Format,
			FilePath: item.FilePath, FileSize: item.FileSize,
			GeneratedBy: item.GeneratedBy, CreatedAt: item.CreatedAt,
			Status: "done",
		}
		if info, serr := os.Stat(item.FilePath); serr != nil || info.IsDir() {
			view.FileMissing = true
			view.Status = "failed"
		} else if view.FileSize <= 0 {
			// 历史自动报告记录可能未写入文件大小，列表以磁盘实际大小兜底展示。
			view.FileSize = info.Size()
		}
		views = append(views, view)
	}
	writeData(w, pageDataOf(views, res.Total, res.Page, res.Limit, res.HasMore))
}

// handleDownloadReport 下载报告文件（记审计）。
func (s *Server) handleDownloadReport(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, errInvalid("报告标识不能为空"))
		return
	}
	artifact, aerr := s.store.GetReportArtifact(r.Context(), id)
	if aerr != nil {
		writeAPIError(w, errNotFound("指定的报告产物不存在"))
		return
	}
	info, serr := os.Stat(artifact.FilePath)
	if serr != nil || info.IsDir() {
		s.audit(r.Context(), currentUser(r.Context()).Username, actionReportDown, "report_artifact", id,
			"下载报告失败：文件不存在", auditResultFailed, "", clientIP(r))
		writeAPIError(w, errNotFound("报告文件不存在或已被清理"))
		return
	}
	f, oerr := os.Open(artifact.FilePath)
	if oerr != nil {
		writeAPIError(w, errInternal("打开报告文件失败"))
		return
	}
	defer f.Close()
	actor := currentUser(r.Context()).Username
	s.audit(r.Context(), actor, actionReportDown, "report_artifact", id,
		fmt.Sprintf("下载报告 %s", artifact.Format), auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "下载报告",
		port.Field{Key: "报告ID", Value: id},
		port.Field{Key: "格式", Value: artifact.Format},
		port.Field{Key: "操作者", Value: actor})
	w.Header().Set("Content-Type", contentTypeByFormat(artifact.Format))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", downloadName(artifact)))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	http.ServeContent(w, r, artifact.FilePath, info.ModTime(), f)
}

// handleDeleteReport 删除报告产物：先删记录，再清理磁盘文件（文件缺失不阻断），记审计。
func (s *Server) handleDeleteReport(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, errInvalid("报告标识不能为空"))
		return
	}
	artifact, aerr := s.store.GetReportArtifact(r.Context(), id)
	if aerr != nil {
		writeAPIError(w, errNotFound("指定的报告产物不存在"))
		return
	}
	actor := currentUser(r.Context()).Username
	if derr := s.store.DeleteReportArtifact(r.Context(), id); derr != nil {
		s.audit(r.Context(), actor, actionReportDelete, "report_artifact", id,
			"删除报告失败", auditResultFailed, derr.Error(), clientIP(r))
		s.log(r.Context(), port.LevelERROR, "删除报告失败",
			port.Field{Key: "报告ID", Value: id},
			port.Field{Key: "操作者", Value: actor},
			port.Field{Key: "原因", Value: derr.Error()})
		writeAPIError(w, errInternal("删除报告失败，请稍后重试"))
		return
	}
	if artifact.FilePath != "" {
		if rerr := os.Remove(artifact.FilePath); rerr != nil && !os.IsNotExist(rerr) {
			s.log(r.Context(), port.LevelWARN, "删除报告文件失败",
				port.Field{Key: "报告ID", Value: id},
				port.Field{Key: "文件", Value: artifact.FilePath},
				port.Field{Key: "原因", Value: rerr.Error()})
		}
	}
	s.audit(r.Context(), actor, actionReportDelete, "report_artifact", id,
		fmt.Sprintf("删除报告 %s", artifact.Format), auditResultOK, "", clientIP(r))
	s.log(r.Context(), port.LevelINFO, "删除报告",
		port.Field{Key: "报告ID", Value: id},
		port.Field{Key: "格式", Value: artifact.Format},
		port.Field{Key: "操作者", Value: actor})
	writeData(w, map[string]any{})
}

// handlePreviewReport 返回 HTML 报告原文（在线预览，与下载文件同源；不记下载审计）。
func (s *Server) handlePreviewReport(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, errInvalid("报告标识不能为空"))
		return
	}
	artifact, aerr := s.store.GetReportArtifact(r.Context(), id)
	if aerr != nil {
		writeAPIError(w, errNotFound("指定的报告产物不存在"))
		return
	}
	if artifact.Format != "html" {
		writeAPIError(w, errInvalid("仅 HTML 报告支持在线预览，请下载查看该格式报告"))
		return
	}
	info, serr := os.Stat(artifact.FilePath)
	if serr != nil || info.IsDir() {
		writeAPIError(w, errNotFound("报告文件不存在或已被清理"))
		return
	}
	data, rerr := os.ReadFile(artifact.FilePath)
	if rerr != nil {
		writeAPIError(w, errInternal("读取报告文件失败"))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// buildReportBundle 组装报告数据包。
func (s *Server) buildReportBundle(r *http.Request, taskID string) (port.ReportBundle, error) {
	t, terr := s.store.GetTask(r.Context(), taskID)
	if terr != nil {
		return port.ReportBundle{}, errNotFound("指定的扫描任务不存在")
	}
	// 实例名优先取实例名称（display_name），为空再回退实例标识。
	if ds, derr := s.store.GetDataSource(r.Context(), t.DataSourceID); derr == nil {
		if n := strings.TrimSpace(ds.DisplayName); n != "" {
			t.DataSourceName = n
		} else if ds.Name != "" {
			t.DataSourceName = ds.Name
		}
	}
	// 分页拉取全量台账，避免单页条数截断报告明细。
	var findings []port.ColumnFinding
	for pageNo := 1; ; pageNo++ {
		page, ferr := s.store.ListFindings(r.Context(), port.FindingFilter{TaskID: taskID, Page: pageNo, Limit: 200})
		if ferr != nil {
			return port.ReportBundle{}, errInternal("读取字段台账失败")
		}
		findings = append(findings, page.Items...)
		if !page.HasMore || len(page.Items) == 0 {
			break
		}
	}
	// 只带入当前任务台账关联的复核记录，避免混入其他任务/数据源的复核数据。
	var reviews []port.ReviewRecord
	for _, f := range findings {
		for pageNo := 1; ; pageNo++ {
			page, rerr := s.store.ListReviews(r.Context(), f.ID, port.Pagination{Page: pageNo, Limit: 500})
			if rerr != nil {
				return port.ReportBundle{}, errInternal("读取复核记录失败")
			}
			reviews = append(reviews, page.Items...)
			if !page.HasMore || len(page.Items) == 0 {
				break
			}
		}
	}
	checkpoints, cerr := s.store.ListPendingCheckpoints(r.Context(), taskID)
	if cerr != nil {
		return port.ReportBundle{}, errInternal("读取断点记录失败")
	}
	// 优先使用任务规则版本快照，保证历史报告按当时规则复现，不受当前规则变更影响。
	var rules []port.Rule
	if t.RuleVersion != "" {
		snap, serr := s.store.ListRulesByVersion(r.Context(), t.RuleVersion)
		if serr != nil {
			return port.ReportBundle{}, errInternal("读取规则版本快照失败")
		}
		if len(snap) > 0 {
			rules = snap
		}
	}
	if len(rules) == 0 && s.rulesLoader != nil {
		loaded, _, lerr := s.rulesLoader()
		if lerr != nil {
			return port.ReportBundle{}, errRuleLoad("加载规则失败：" + lerr.Error())
		}
		rules = loaded
	}
	return port.ReportBundle{
		Task: t, Findings: findings, Rules: rules, Reviews: reviews, Checkpoints: checkpoints,
	}, nil
}

// contentTypeByFormat 按报告格式给出下载内容类型。
func contentTypeByFormat(format string) string {
	switch format {
	case "excel":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "html":
		return "text/html; charset=utf-8"
	default:
		return "application/json; charset=utf-8"
	}
}

// downloadName 生成下载文件名。
func downloadName(a port.ReportArtifact) string {
	base := "report"
	if a.TaskID != "" {
		base = a.TaskID
	}
	ext := a.Format
	if ext == "" {
		ext = "json"
	}
	return filepath.Base(fmt.Sprintf("%s.%s", base, ext))
}
