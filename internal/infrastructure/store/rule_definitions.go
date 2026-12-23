package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"dbdlp/internal/domain/port"
)

// 本文件实现规则真源表 rule_definition 的读写。

type ruleBytescan struct {
	MinLen      int      `json:"min_len"`
	MaxLen      int      `json:"max_len"`
	DigitsOnly  bool     `json:"digits_only"`
	PrefixBytes []string `json:"prefix_bytes"`
}

func (s *SQLiteStore) ListRuleDefinitions(ctx context.Context) ([]port.Rule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rule_id,sensitive_type,enabled,custom,regex,verifier,threshold,bytescan,dictionary,dict_kind
		FROM rule_definition ORDER BY rule_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []port.Rule
	for rows.Next() {
		var r port.Rule
		var enabled, custom int
		var verifier, dictKind sql.NullString
		var bsJSON, dictJSON string
		if err := rows.Scan(&r.RuleID, &r.SensitiveType, &enabled, &custom, &r.Regex,
			&verifier, &r.Threshold, &bsJSON, &dictJSON, &dictKind); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
		r.Custom = custom != 0
		r.Verifier = verifier.String
		r.DictKind = dictKind.String
		var bs ruleBytescan
		if err := json.Unmarshal([]byte(bsJSON), &bs); err != nil {
			return nil, fmt.Errorf("解析规则 %s 字节扫描参数失败：%w", r.RuleID, err)
		}
		r.Bytescan = port.BytescanSpec{MinLen: bs.MinLen, MaxLen: bs.MaxLen, DigitsOnly: bs.DigitsOnly, PrefixBytes: bs.PrefixBytes}
		r.Dictionary = []string{}
		if err := json.Unmarshal([]byte(dictJSON), &r.Dictionary); err != nil {
			return nil, fmt.Errorf("解析规则 %s 词典失败：%w", r.RuleID, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func marshalRuleBytescan(r port.Rule) ([]byte, error) {
	return json.Marshal(ruleBytescan{
		MinLen: r.Bytescan.MinLen, MaxLen: r.Bytescan.MaxLen,
		DigitsOnly: r.Bytescan.DigitsOnly, PrefixBytes: r.Bytescan.PrefixBytes,
	})
}

func (s *SQLiteStore) UpsertRuleDefinitions(ctx context.Context, rules []port.Rule) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	now := nowText()
	for _, r := range rules {
		bs, err := marshalRuleBytescan(r)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		dict := r.Dictionary
		if dict == nil {
			dict = []string{}
		}
		dictJSON, err := json.Marshal(dict)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO rule_definition
			(rule_id,sensitive_type,enabled,custom,regex,verifier,threshold,bytescan,dictionary,dict_kind,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(rule_id) DO UPDATE SET
				sensitive_type=excluded.sensitive_type,enabled=excluded.enabled,custom=excluded.custom,
				regex=excluded.regex,verifier=excluded.verifier,threshold=excluded.threshold,
				bytescan=excluded.bytescan,dictionary=excluded.dictionary,dict_kind=excluded.dict_kind,updated_at=excluded.updated_at`,
			r.RuleID, r.SensitiveType, boolToInt(r.Enabled), boolToInt(r.Custom), r.Regex,
			nullIfEmpty(r.Verifier), r.Threshold, string(bs), string(dictJSON), nullIfEmpty(r.DictKind), now, now)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) DeleteRuleDefinition(ctx context.Context, ruleID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM rule_definition WHERE rule_id=?`, ruleID)
	return err
}

func nullIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}
