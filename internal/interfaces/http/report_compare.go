package httpapi

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"dbdlp/internal/domain/port"
)

// 本文件实现基线对比（资产漂移）报告：diff 两次扫描任务的字段台账，
// 输出新增敏感列、风险升级、已整改（不再命中）三类清单（docs/05 §4.1 口径延伸）。

// riskWeight 风险等级权重（升级判定）。
var riskWeight = map[string]int{
	string(port.RiskPendingReview): 1,
	string(port.RiskLow):           1,
	string(port.RiskMediumLow):     2,
	string(port.RiskMedium):        3,
	string(port.RiskMediumHigh):    4,
	string(port.RiskHigh):          5,
}

// findingKey 台账列键：数据源+模式+表+字段。
func findingKey(f port.ColumnFinding) string {
	return f.DataSourceID + "\x00" + f.SchemaName + "\x00" + f.TableName + "\x00" + f.ColumnName
}

// compareItemView 对比条目视图。
type compareItemView struct {
	DataSourceID   string   `json:"dataSourceId"`
	SchemaName     string   `json:"schemaName"`
	TableName      string   `json:"tableName"`
	ColumnName     string   `json:"columnName"`
	SensitiveTypes []string `json:"sensitiveTypes"`
	HitRatio       float64  `json:"hitRatio"`
	RiskLevel      string   `json:"riskLevel"`
	PrevRiskLevel  string   `json:"prevRiskLevel,omitempty"` // 仅 escalated 条目携带
}

// compareResultView 基线对比结果视图。
type compareResultView struct {
	BaseTaskID    string            `json:"baseTaskId"`
	TargetTaskID  string            `json:"targetTaskId"`
	BaseVersion   string            `json:"baseVersion"`
	TargetVersion string            `json:"targetVersion"`
	Added         []compareItemView `json:"added"`
	Escalated     []compareItemView `json:"escalated"`
	Resolved      []compareItemView `json:"resolved"`
	Summary       struct {
		Added     int `json:"added"`
		Escalated int `json:"escalated"`
		Resolved  int `json:"resolved"`
	} `json:"summary"`
}

// listAllFindings 循环分页拉取任务全部字段台账。
func (s *Server) listAllFindings(ctx context.Context, taskID string) ([]port.ColumnFinding, error) {
	var all []port.ColumnFinding
	for page := 1; ; page++ {
		res, err := s.store.ListFindings(ctx, port.FindingFilter{TaskID: taskID, Page: page, Limit: 500})
		if err != nil {
			return nil, err
		}
		all = append(all, res.Items...)
		if !res.HasMore || len(res.Items) == 0 {
			return all, nil
		}
	}
}

// toCompareItem 台账精简视图。
func toCompareItem(f port.ColumnFinding, prevRisk string) compareItemView {
	types := f.SensitiveTypes
	if types == nil {
		types = []string{}
	}
	return compareItemView{
		DataSourceID:   f.DataSourceID,
		SchemaName:     f.SchemaName,
		TableName:      f.TableName,
		ColumnName:     f.ColumnName,
		SensitiveTypes: types,
		HitRatio:       f.HitRatio,
		RiskLevel:      f.RiskLevel,
		PrevRiskLevel:  prevRisk,
	}
}

// handleCompareReports 基线对比端点：GET /api/v1/reports/compare?baseTaskId=&targetTaskId=
func (s *Server) handleCompareReports(w http.ResponseWriter, r *http.Request) {
	baseID := strings.TrimSpace(r.URL.Query().Get("baseTaskId"))
	targetID := strings.TrimSpace(r.URL.Query().Get("targetTaskId"))
	if baseID == "" || targetID == "" {
		writeAPIError(w, errInvalid("基线任务与目标任务的 taskId 均不能为空"))
		return
	}
	if baseID == targetID {
		writeAPIError(w, errInvalid("基线任务与目标任务不能相同"))
		return
	}
	baseTask, err := s.store.GetTask(r.Context(), baseID)
	if err != nil {
		writeAPIError(w, errNotFound("基线任务不存在或已删除"))
		return
	}
	targetTask, terr := s.store.GetTask(r.Context(), targetID)
	if terr != nil {
		writeAPIError(w, errNotFound("目标任务不存在或已删除"))
		return
	}
	if !isTerminalTaskStatus(baseTask.Status) || !isTerminalTaskStatus(targetTask.Status) {
		writeAPIError(w, errInvalid("对比要求两个任务均处于终态（完成/部分完成/失败）"))
		return
	}

	baseFindings, ferr := s.listAllFindings(r.Context(), baseID)
	if ferr != nil {
		writeAPIError(w, errInternal("读取基线任务台账失败"))
		return
	}
	targetFindings, tferr := s.listAllFindings(r.Context(), targetID)
	if tferr != nil {
		writeAPIError(w, errInternal("读取目标任务台账失败"))
		return
	}

	baseIdx := make(map[string]port.ColumnFinding, len(baseFindings))
	for _, f := range baseFindings {
		baseIdx[findingKey(f)] = f
	}
	targetIdx := make(map[string]port.ColumnFinding, len(targetFindings))
	for _, f := range targetFindings {
		targetIdx[findingKey(f)] = f
	}

	result := compareResultView{BaseTaskID: baseID, TargetTaskID: targetID,
		BaseVersion: baseTask.RuleVersion, TargetVersion: targetTask.RuleVersion,
		// 三清单必须初始化为空切片，避免无差异时序列化成 null 导致前端读取长度抛异常
		Added: []compareItemView{}, Escalated: []compareItemView{}, Resolved: []compareItemView{}}
	// 新增：target 有、base 无
	for _, f := range targetFindings {
		if _, ok := baseIdx[findingKey(f)]; !ok {
			result.Added = append(result.Added, toCompareItem(f, ""))
		}
	}
	// 已整改：base 有、target 无
	for _, f := range baseFindings {
		if _, ok := targetIdx[findingKey(f)]; !ok {
			result.Resolved = append(result.Resolved, toCompareItem(f, ""))
		}
	}
	// 风险升级：两边都有且目标风险权重更高
	for _, f := range targetFindings {
		prev, ok := baseIdx[findingKey(f)]
		if !ok {
			continue
		}
		if riskWeight[f.RiskLevel] > riskWeight[prev.RiskLevel] {
			result.Escalated = append(result.Escalated, toCompareItem(f, prev.RiskLevel))
		}
	}

	sort.Slice(result.Added, func(i, j int) bool {
		return compareOrder(result.Added[i]) < compareOrder(result.Added[j])
	})
	sort.Slice(result.Escalated, func(i, j int) bool {
		return compareOrder(result.Escalated[i]) < compareOrder(result.Escalated[j])
	})
	sort.Slice(result.Resolved, func(i, j int) bool {
		return compareOrder(result.Resolved[i]) < compareOrder(result.Resolved[j])
	})
	result.Summary.Added = len(result.Added)
	result.Summary.Escalated = len(result.Escalated)
	result.Summary.Resolved = len(result.Resolved)

	s.audit(r.Context(), currentUser(r.Context()).Username, "report.compare", "scan_task", baseID,
		"基线对比 "+baseID+" → "+targetID, auditResultOK, "", clientIP(r))
	writeData(w, result)
}

// isTerminalTaskStatus 任务是否处于终态（不再变化）。
func isTerminalTaskStatus(st port.TaskStatus) bool {
	switch st {
	case port.TaskStatusDone, port.TaskStatusFailed, port.TaskStatusPartial:
		return true
	}
	return false
}

// compareOrder 视图排序键：数据源/模式/表/字段。
func compareOrder(v compareItemView) string {
	return v.DataSourceID + "\x00" + v.SchemaName + "\x00" + v.TableName + "\x00" + v.ColumnName
}
