package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"dbdlp/internal/domain/port"
)

// 本文件实现定时扫描计划表 scan_schedule 的读写（周期调度）。

func scheduleFromRow(id, name, idsJSON string, parallel int, cron string, enabled int,
	lastRun, nextRun sql.NullString, createdAt, updatedAt string) (port.ScanSchedule, error) {
	var ids []string
	if err := json.Unmarshal([]byte(idsJSON), &ids); err != nil {
		return port.ScanSchedule{}, fmt.Errorf("解析计划 %s 数据源列表失败：%w", id, err)
	}
	if ids == nil {
		ids = []string{}
	}
	return port.ScanSchedule{
		ID: id, Name: name, DataSourceIDs: ids, Parallel: parallel, CronExpr: cron,
		Enabled: enabled != 0, LastRunAt: lastRun.String, NextRunAt: nextRun.String,
		CreatedAt: createdAt, UpdatedAt: updatedAt,
	}, nil
}

func (s *SQLiteStore) ListSchedules(ctx context.Context) ([]port.ScanSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,data_source_ids,parallel,cron_expr,enabled,last_run_at,next_run_at,created_at,updated_at
		FROM scan_schedule ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []port.ScanSchedule
	for rows.Next() {
		var id, name, idsJSON, cron, createdAt, updatedAt string
		var parallel, enabled int
		var lastRun, nextRun sql.NullString
		if err := rows.Scan(&id, &name, &idsJSON, &parallel, &cron, &enabled, &lastRun, &nextRun, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item, err := scheduleFromRow(id, name, idsJSON, parallel, cron, enabled, lastRun, nextRun, createdAt, updatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetSchedule(ctx context.Context, id string) (port.ScanSchedule, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,name,data_source_ids,parallel,cron_expr,enabled,last_run_at,next_run_at,created_at,updated_at
		FROM scan_schedule WHERE id=?`, id)
	var sid, name, idsJSON, cron, createdAt, updatedAt string
	var parallel, enabled int
	var lastRun, nextRun sql.NullString
	if err := row.Scan(&sid, &name, &idsJSON, &parallel, &cron, &enabled, &lastRun, &nextRun, &createdAt, &updatedAt); err != nil {
		return port.ScanSchedule{}, err
	}
	return scheduleFromRow(sid, name, idsJSON, parallel, cron, enabled, lastRun, nextRun, createdAt, updatedAt)
}

func (s *SQLiteStore) CreateSchedule(ctx context.Context, plan port.ScanSchedule) error {
	ids, err := json.Marshal(plan.DataSourceIDs)
	if err != nil {
		return err
	}
	now := nowText()
	_, err = s.db.ExecContext(ctx, `INSERT INTO scan_schedule
		(id,name,data_source_ids,parallel,cron_expr,enabled,last_run_at,next_run_at,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		plan.ID, plan.Name, string(ids), plan.Parallel, plan.CronExpr, boolToInt(plan.Enabled),
		nullIfEmpty(plan.LastRunAt), nullIfEmpty(plan.NextRunAt), now, now)
	return err
}

func (s *SQLiteStore) UpdateSchedule(ctx context.Context, plan port.ScanSchedule) error {
	ids, err := json.Marshal(plan.DataSourceIDs)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE scan_schedule SET
		name=?,data_source_ids=?,parallel=?,cron_expr=?,enabled=?,last_run_at=?,next_run_at=?,updated_at=?
		WHERE id=?`,
		plan.Name, string(ids), plan.Parallel, plan.CronExpr, boolToInt(plan.Enabled),
		nullIfEmpty(plan.LastRunAt), nullIfEmpty(plan.NextRunAt), nowText(), plan.ID)
	return err
}

func (s *SQLiteStore) DeleteSchedule(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM scan_schedule WHERE id=?`, id)
	return err
}
