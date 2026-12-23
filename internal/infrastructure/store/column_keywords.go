package store

import (
	"context"
	"sort"
	"strings"

	"dbdlp/internal/domain/port"
)

// 本文件实现列名关键词映射表 column_keyword 的读写（规则真源的组成部分）。

// ListColumnKeywords 读取全部关键词，按敏感类型聚合、组内排序。
func (s *SQLiteStore) ListColumnKeywords(ctx context.Context) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT sensitive_type, keyword FROM column_keyword`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string][]string{}
	for rows.Next() {
		var t, kw string
		if err := rows.Scan(&t, &kw); err != nil {
			return nil, err
		}
		m[t] = append(m[t], kw)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for t := range m {
		sort.Strings(m[t])
	}
	return m, nil
}

// ReplaceColumnKeywords 原子替换全部关键词映射（空映射清空表，恢复内置默认）。
func (s *SQLiteStore) ReplaceColumnKeywords(ctx context.Context, hints map[string][]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM column_keyword`); err != nil {
		_ = tx.Rollback()
		return err
	}
	for t, kws := range hints {
		typ := strings.TrimSpace(t)
		if typ == "" {
			continue
		}
		for _, kw := range kws {
			kw = strings.TrimSpace(kw)
			if kw == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO column_keyword(sensitive_type, keyword) VALUES (?,?)`, typ, kw); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit()
}

// CountColumnKeywords 关键词总数（Seed 判断表是否已初始化）。
func (s *SQLiteStore) CountColumnKeywords(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM column_keyword`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

var _ port.Store = (*SQLiteStore)(nil)
