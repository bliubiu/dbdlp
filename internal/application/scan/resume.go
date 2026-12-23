package scan

import (
	"context"
	"errors"
	"fmt"

	"dbdlp/internal/domain/port"
)

// 本文件实现「断点续扫」用例：从断点继续未完成的表。

// Resume 断点续扫：重扫未完成的表（会注册可暂停/超时的运行上下文）。
func (s *Service) Resume(parent context.Context, taskID, reportFormat, outDir string) (RetryResult, error) {
	ctx, run, cleanup := s.beginRun(parent, taskID)
	defer cleanup()
	res, err := s.resumeImpl(ctx, run, taskID, reportFormat, outDir)
	if errors.Is(err, errTaskPaused) {
		return res, nil
	}
	return s.runRetryResult(ctx, "task.resume", taskID, res, err)
}

func (s *Service) resumeImpl(ctx context.Context, run *serviceRun, taskID, reportFormat, outDir string) (RetryResult, error) {
	res := RetryResult{TaskID: taskID}
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return res, fmt.Errorf("读取任务失败：%w", err)
	}
	if task.Status == port.TaskStatusDone {
		return res, fmt.Errorf("%w：任务已完成，没有未完成的表可续扫", ErrTaskNotRetryable)
	}
	opts := s.optionsFromTask(task)
	doneSet, err := s.doneTableKeys(ctx, taskID)
	if err != nil {
		return res, err
	}
	ds, err := s.store.GetDataSource(ctx, task.DataSourceID)
	if err != nil {
		return res, fmt.Errorf("读取数据源失败：%w", err)
	}
	scope := port.ScanScope{
		IncludeSchemas: ds.IncludeSchemas,
		ExcludeTables:  ds.ExcludeTables,
		ExcludeColumns: ds.ExcludeColumns,
	}
	env, err := s.newScanEnv(ctx, task)
	if err != nil {
		return res, err
	}
	defer env.Close()

	s.log(ctx, port.LevelINFO, "开始断点续扫",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "已完成表数", Value: fmt.Sprintf("%d", len(doneSet))})

	if err := s.waitLowPeakWindow(ctx, opts.lowPeakWindow); err != nil {
		return s.resumeInterrupted(ctx, run, task, env, res, 0, scanOutcome{}, nil)
	}
	schemas, err := env.driver.ListSchemas(ctx, env.conn)
	if err != nil {
		if ctx.Err() != nil {
			return s.resumeInterrupted(ctx, run, task, env, res, 0, scanOutcome{}, nil)
		}
		return res, fmt.Errorf("列举模式失败：%v", err)
	}
	kept := filterSchemas(schemas, scope)
	out := s.scanTables(ctx, env.driver, env.conn, env.det, taskID, env.cfg.ID, kept, scope, doneSet, opts)
	if ctx.Err() != nil || s.taskPaused(run) {
		return s.resumeInterrupted(ctx, run, task, env, res, len(kept), out, kept)
	}

	failed, err := s.tableCountByState(ctx, taskID, checkpointStateFailed)
	if err != nil {
		return res, err
	}
	pending, err := s.tableCountByState(ctx, taskID, checkpointStatePending)
	if err != nil {
		return res, err
	}
	res.Retried = out.Scanned
	res.NewFindings = len(out.Findings)
	res.Remaining = failed + pending
	status := port.TaskStatusDone
	if res.Remaining > 0 {
		status = port.TaskStatusPartial
	}
	res.Status = status

	summary := taskSummaryOf(task)
	summary.SchemaCount = len(kept)
	summary.TableCount = len(out.Tables)
	summary.ColumnCount = len(out.Columns)
	summary.FailedCount = failed
	summary.Message = fmt.Sprintf("续扫完成，新增 %d 条台账，未完成表 %d 张", res.NewFindings, res.Remaining)
	if page, ferr := s.store.ListFindings(ctx, port.FindingFilter{TaskID: taskID}); ferr == nil {
		summary.HitColumnCount = int(page.Total)
	}
	if err := s.store.UpdateTaskStatus(ctx, taskID, status, summary); err != nil {
		return res, fmt.Errorf("更新任务状态失败：%w", err)
	}
	s.notifyTaskFinished(ctx, taskID, env.cfg.ID, env.cfg.Name, status, summary, env.ver)
	s.log(ctx, port.LevelINFO, "断点续扫完成",
		port.Field{Key: "任务", Value: taskID},
		port.Field{Key: "状态", Value: string(status)},
		port.Field{Key: "续扫表数", Value: fmt.Sprintf("%d", res.Retried)},
		port.Field{Key: "新增台账", Value: fmt.Sprintf("%d", res.NewFindings)},
		port.Field{Key: "未完成表", Value: fmt.Sprintf("%d", res.Remaining)})

	if reportFormat != "" && outDir != "" {
		if findings, ferr := s.loadAllFindings(ctx, taskID); ferr == nil {
			reportVersion := task.RuleVersion
			if reportVersion == "" {
				reportVersion = env.ver
			}
			if err := s.exportReport(ctx, taskID, env.cfg.ID, reportVersion, findings, env.rules, reportFormat, outDir); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// resumeInterrupted 续扫被暂停或超时中断：暂停保留可续扫状态，超时标记失败。
func (s *Service) resumeInterrupted(ctx context.Context, run *serviceRun, task port.ScanTask, env *scanEnv,
	res RetryResult, schemas int, out scanOutcome, kept []port.Schema) (RetryResult, error) {
	saveCtx := context.WithoutCancel(ctx)
	if s.taskPaused(run) {
		summary := taskSummaryOf(task)
		summary.SchemaCount = schemas
		summary.TableCount = len(out.Tables)
		summary.ColumnCount = len(out.Columns)
		summary.FailedCount = len(out.Failed)
		summary.Message = fmt.Sprintf("任务已暂停，续扫中断，已完成 %d 张表", out.Scanned)
		_ = s.store.UpdateTaskStatus(saveCtx, task.ID, port.TaskStatusPaused, summary)
		s.log(saveCtx, port.LevelINFO, "断点续扫已暂停", port.Field{Key: "任务", Value: task.ID})
		return res, errTaskPaused
	}
	reason := "续扫任务执行中断"
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		reason = fmt.Sprintf("任务执行超时（上限 %s）", s.taskTimeout)
	}
	_ = s.store.UpdateTaskStatus(saveCtx, task.ID, port.TaskStatusFailed, port.TaskSummary{Message: reason})
	s.log(saveCtx, port.LevelERROR, "断点续扫中断", port.Field{Key: "任务", Value: task.ID}, port.Field{Key: "原因", Value: reason})
	return res, fmt.Errorf("%s", reason)
}

// doneTableKeys 读取任务已完成的表（断点为 done）。
func (s *Service) doneTableKeys(ctx context.Context, taskID string) (map[string]bool, error) {
	cps, err := s.store.ListCheckpoints(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("读取断点失败：%w", err)
	}
	out := map[string]bool{}
	for _, cp := range cps {
		if cp.State == checkpointStateDone && cp.TableMetaID != "" {
			out[cp.TableMetaID] = true
		}
	}
	return out, nil
}
