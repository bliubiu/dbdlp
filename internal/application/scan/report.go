// Package scan 扫描用例：元数据→采样→识别→聚合→台账→报告 的端到端编排。
package scan

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"dbdlp/internal/application"
	"dbdlp/internal/domain/port"
)

// 本文件实现扫描完成后的多格式报告导出。

func (s *Service) exportReport(ctx context.Context, taskID, dataSourceID, version string, findings []port.ColumnFinding, rules []port.Rule, format, outDir string) error {
	formats := splitReportFormats(format)
	if len(formats) == 0 {
		return nil
	}
	instanceName := dataSourceID
	if ds, err := s.store.GetDataSource(ctx, dataSourceID); err == nil {
		if n := strings.TrimSpace(ds.DisplayName); n != "" {
			instanceName = n
		} else if ds.Name != "" {
			instanceName = ds.Name
		}
	}
	for _, f := range formats {
		r, err := s.reporterFactory(port.ReportFormat(f))
		if err != nil {
			s.log(ctx, port.LevelERROR, "报告器构建失败",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "格式", Value: f},
				port.Field{Key: "原因", Value: err.Error()})
			return fmt.Errorf("构建 %s 报告器失败：%w", f, err)
		}
		bundle := port.ReportBundle{
			Task:     port.ScanTask{ID: taskID, DataSourceID: dataSourceID, DataSourceName: instanceName, Status: port.TaskStatusDone, RuleVersion: version},
			Findings: findings,
			Rules:    rules,
		}
		path, err := r.Export(ctx, bundle, outDir)
		if err != nil {
			s.log(ctx, port.LevelERROR, "报告导出失败",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "格式", Value: f},
				port.Field{Key: "原因", Value: err.Error()})
			return fmt.Errorf("导出 %s 报告失败：%w", f, err)
		}
		artifact := port.ReportArtifact{
			ID: application.GenID(), TaskID: taskID, Format: f, FilePath: path, GeneratedBy: "scan", CreatedAt: nowText(), UpdatedAt: nowText(),
		}
		if info, serr := os.Stat(path); serr == nil {
			artifact.FileSize = info.Size()
		}
		if err := s.store.SaveReportArtifact(ctx, artifact); err != nil {
			// 产物已落盘，仅登记失败：记 WARN 不影响交付。
			s.log(ctx, port.LevelWARN, "报告产物登记失败",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "文件", Value: path},
				port.Field{Key: "原因", Value: err.Error()})
		}
		s.log(ctx, port.LevelINFO, "报告导出完成",
			port.Field{Key: "任务", Value: taskID},
			port.Field{Key: "格式", Value: f},
			port.Field{Key: "文件", Value: path})
	}
	return nil
}

// splitReportFormats 解析逗号分隔的报告格式列表（大小写不敏感，忽略空项）。

func splitReportFormats(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func nowText() string { return time.Now().Format("2006-01-02 15:04:05.000") }

// loadAllFindings 分页拉取任务的全部字段台账（避免固定 Limit 截断报告数据）。
func (s *Service) loadAllFindings(ctx context.Context, taskID string) ([]port.ColumnFinding, error) {
	const pageSize = 1000
	var all []port.ColumnFinding
	for page := 1; ; page++ {
		p, err := s.store.ListFindings(ctx, port.FindingFilter{TaskID: taskID, Page: page, Limit: pageSize})
		if err != nil {
			return nil, fmt.Errorf("读取台账失败：%w", err)
		}
		all = append(all, p.Items...)
		if !p.HasMore || len(p.Items) == 0 {
			break
		}
	}
	return all, nil
}
