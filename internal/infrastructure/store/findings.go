package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"dbdlp/internal/domain/port"
)

// 本文件实现元数据、字段台账与命中明细的持久化。

// SaveMetadata 保存扫描元数据（模式／表／字段）。
//
// 幂等：同一任务重复保存不会产生重复行——先复用该任务已存在的模式 ID 与表 ID，
// 字段行按 (task_id, table_meta_id, column_name) 唯一约束更新。
// 续扫场景需要重复保存元数据，这是幂等性的前提。
func (s *SQLiteStore) SaveMetadata(ctx context.Context, taskID string, schemas []port.Schema, tables []port.TableMeta, columns []port.ColumnMeta) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	schemaIDs, err := loadSchemaIDs(ctx, tx, taskID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, sc := range schemas {
		if _, ok := schemaIDs[sc.Name]; ok {
			continue
		}
		id := newID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_meta (id,task_id,data_source_id,schema_name,is_system,table_count,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?)`, id, taskID, "", sc.Name, boolToInt(sc.IsSystem), 0, nowText(), nowText()); err != nil {
			_ = tx.Rollback()
			return err
		}
		schemaIDs[sc.Name] = id
	}
	tableIDs, err := loadTableIDs(ctx, tx, taskID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, tb := range tables {
		sid := schemaIDs[tb.SchemaName]
		key := sid + "/" + tb.TableName
		if _, ok := tableIDs[key]; ok {
			continue
		}
		id := newID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO table_meta (id,task_id,schema_meta_id,table_name,table_comment,est_rows,primary_key,is_large,is_huge,degraded,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, id, taskID, sid, tb.TableName, tb.TableComment, tb.EstRows, tb.PrimaryKey, boolToInt(tb.IsLarge), boolToInt(tb.IsHuge), boolToInt(tb.Degraded), nowText(), nowText()); err != nil {
			_ = tx.Rollback()
			return err
		}
		tableIDs[key] = id
	}
	for _, c := range columns {
		sid := schemaIDs[c.SchemaName]
		tid := tableIDs[sid+"/"+c.TableName]
		if _, err := tx.ExecContext(ctx, `INSERT INTO column_meta (id,task_id,table_meta_id,column_name,data_type,data_length,column_comment,nullable,is_encrypted,is_binary,scan_state,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(task_id,table_meta_id,column_name) DO UPDATE SET data_type=excluded.data_type,data_length=excluded.data_length,
			column_comment=excluded.column_comment,nullable=excluded.nullable,is_encrypted=excluded.is_encrypted,is_binary=excluded.is_binary,updated_at=excluded.updated_at`,
			newID(), taskID, tid, c.ColumnName, c.DataType, c.DataLength, c.Comment, boolToInt(c.Nullable), boolToInt(c.IsEncrypted), boolToInt(c.IsBinary), "pending", nowText(), nowText()); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// loadSchemaIDs 读取任务已存在的模式 ID（模式名 → ID）。
func loadSchemaIDs(ctx context.Context, tx *sql.Tx, taskID string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := tx.QueryContext(ctx, `SELECT id, schema_name FROM schema_meta WHERE task_id=?`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[name] = id
	}
	return out, rows.Err()
}

// loadTableIDs 读取任务已存在的表 ID（模式 ID／表名 → ID）。
func loadTableIDs(ctx context.Context, tx *sql.Tx, taskID string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := tx.QueryContext(ctx, `SELECT id,schema_meta_id,table_name FROM table_meta WHERE task_id=?`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, sid, name string
		if err := rows.Scan(&id, &sid, &name); err != nil {
			return nil, err
		}
		out[sid+"/"+name] = id
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SaveFindings(ctx context.Context, findings []port.ColumnFinding) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, f := range findings {
		if f.TaskID == "" {
			_ = tx.Rollback()
			return fmt.Errorf("字段台账缺少 task_id")
		}
		findingID := f.ID
		if findingID == "" {
			findingID = newID()
		}
		reviewStatus := f.ReviewStatus
		if reviewStatus == "" {
			reviewStatus = "pending"
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO finding_column
			(id,task_id,column_meta_id,data_source_id,schema_name,table_name,column_name,data_type,column_comment,sensitive_types,
			 sample_total,sample_hit,hit_ratio,verify_passed,confidence,storage_form,risk_level,review_status,sample_masked,is_encrypted,is_huge,note,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			findingID, f.TaskID, f.ColumnMetaID, f.DataSourceID, f.SchemaName, f.TableName, f.ColumnName, f.DataType, f.ColumnComment,
			strings.Join(f.SensitiveTypes, ","), f.SampleTotal, f.SampleHit, f.HitRatio, boolToInt(f.VerifyPassed), f.Confidence,
			f.StorageForm, f.RiskLevel, reviewStatus, f.SampleMasked, boolToInt(false), boolToInt(false), "", nowText(), nowText())
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		for _, h := range f.Hits {
			if _, err := tx.ExecContext(ctx, `INSERT INTO finding_hit
				(id,finding_id,task_id,rule_id,sensitive_type,verify_passed,confidence,masked_value,source_form,created_at,updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
				newID(), findingID, f.TaskID, h.RuleID, h.SensitiveType, boolToInt(h.VerifyPassed), h.Confidence, h.MaskedValue, h.SourceForm, nowText(), nowText()); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) ListFindings(ctx context.Context, f port.FindingFilter) (port.Page[port.ColumnFinding], error) {
	where := "WHERE fc.deleted_at IS NULL"
	args := []any{}
	if f.TaskID != "" {
		where += " AND fc.task_id=?"
		args = append(args, f.TaskID)
	}
	if f.RiskLevel != "" {
		where += " AND fc.risk_level=?"
		args = append(args, string(f.RiskLevel))
	}
	if f.ReviewStatus != "" {
		if f.ReviewStatus == "pending" {
			// 历史数据初始复核状态有 pending / pending_review 两种，筛选「待复核」需同时命中。
			where += " AND fc.review_status IN ('pending','pending_review')"
		} else {
			where += " AND fc.review_status=?"
			args = append(args, f.ReviewStatus)
		}
	}
	if f.Keyword != "" {
		where += " AND (fc.schema_name LIKE ? OR fc.table_name LIKE ? OR fc.column_name LIKE ?)"
		args = append(args, "%"+f.Keyword+"%", "%"+f.Keyword+"%", "%"+f.Keyword+"%")
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finding_column fc "+where, args...).Scan(&total); err != nil {
		return port.Page[port.ColumnFinding]{}, err
	}
	limit, offset := pageLimitOffset(f.Page, f.Limit)
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT fc.id,fc.task_id,fc.column_meta_id,fc.data_source_id,fc.schema_name,fc.table_name,fc.column_name,fc.data_type,fc.column_comment,fc.sensitive_types,
		fc.sample_total,fc.sample_hit,fc.hit_ratio,fc.verify_passed,fc.confidence,fc.storage_form,fc.risk_level,fc.review_status,fc.sample_masked
		FROM finding_column fc LEFT JOIN data_source ds ON ds.id=fc.data_source_id `+where+` ORDER BY `+findingOrderBy(f.Sort, f.Order)+` LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return port.Page[port.ColumnFinding]{}, err
	}
	defer rows.Close()
	var items []port.ColumnFinding
	for rows.Next() {
		var f port.ColumnFinding
		var sens, cm string
		var vp int
		if err := rows.Scan(&f.ID, &f.TaskID, &f.ColumnMetaID, &f.DataSourceID, &f.SchemaName, &f.TableName, &f.ColumnName, &f.DataType, &cm, &sens,
			&f.SampleTotal, &f.SampleHit, &f.HitRatio, &vp, &f.Confidence, &f.StorageForm, &f.RiskLevel, &f.ReviewStatus, &f.SampleMasked); err != nil {
			return port.Page[port.ColumnFinding]{}, err
		}
		f.ColumnComment = cm
		f.VerifyPassed = vp != 0
		if sens != "" {
			f.SensitiveTypes = strings.Split(sens, ",")
		}
		items = append(items, f)
	}
	return port.Page[port.ColumnFinding]{Items: items, Total: total, Page: f.Page, Limit: limit, HasMore: offset+int64(len(items)) < total}, nil
}

// findingOrderBy 将台账列标识映射为白名单 ORDER BY 子句，禁止拼接用户输入。
// 等级/置信度/复核状态列按权重排序（禁字符串序），匹配前端 FINDING_COLUMNS 的 canSort 列。
func findingOrderBy(sort, order string) string {
	dir := "ASC"
	if strings.EqualFold(strings.TrimSpace(order), "desc") {
		dir = "DESC"
	}
	var expr string
	switch sort {
	case "instanceId":
		expr = "COALESCE(NULLIF(ds.display_name,''), ds.name, fc.data_source_id)"
	case "schemaName":
		expr = "fc.schema_name"
	case "tableName":
		expr = "fc.table_name"
	case "columnName":
		expr = "fc.column_name"
	case "dataType":
		expr = "fc.data_type"
	case "hitRatio":
		expr = "fc.hit_ratio"
	case "sampleHit":
		expr = "fc.sample_hit"
	case "confidence":
		expr = "CASE fc.confidence WHEN 'high' THEN 3 WHEN 'medium' THEN 2 WHEN 'low' THEN 1 ELSE 0 END"
	case "riskLevel":
		expr = "CASE fc.risk_level WHEN 'high' THEN 4 WHEN 'medium_high' THEN 3 WHEN 'medium' THEN 3 WHEN 'medium_low' THEN 3 WHEN 'low' THEN 2 WHEN 'pending_review' THEN 1 ELSE 0 END"
	case "reviewStatus":
		expr = "CASE fc.review_status WHEN 'pending' THEN 1 WHEN 'pending_review' THEN 1 WHEN 'confirmed' THEN 2 WHEN 'false_positive' THEN 3 WHEN 'ignored' THEN 4 ELSE 0 END"
	case "updatedAt":
		expr = "fc.updated_at"
	}
	if expr == "" {
		return "fc.risk_level, fc.schema_name, fc.table_name"
	}
	return expr + " " + dir + ", fc.schema_name ASC, fc.table_name ASC, fc.column_name ASC"
}

func (s *SQLiteStore) ListHits(ctx context.Context, findingID string, p port.Pagination) (port.Page[port.Hit], error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finding_hit WHERE finding_id=?", findingID).Scan(&total); err != nil {
		return port.Page[port.Hit]{}, err
	}
	limit, offset := pageLimitOffset(p.Page, p.Limit)
	rows, err := s.db.QueryContext(ctx, `SELECT id,finding_id,task_id,rule_id,sensitive_type,verify_passed,confidence,masked_value,source_form
		FROM finding_hit WHERE finding_id=? LIMIT ? OFFSET ?`, findingID, limit, offset)
	if err != nil {
		return port.Page[port.Hit]{}, err
	}
	defer rows.Close()
	var items []port.Hit
	for rows.Next() {
		var h port.Hit
		var id, fid, tid, ruleID, sens, conf, masked, source string
		var vp int
		if err := rows.Scan(&id, &fid, &tid, &ruleID, &sens, &vp, &conf, &masked, &source); err != nil {
			return port.Page[port.Hit]{}, err
		}
		h.RuleID = ruleID
		h.SensitiveType = sens
		h.Confidence = conf
		h.MaskedValue = masked
		h.SourceForm = source
		h.VerifyPassed = vp != 0
		items = append(items, h)
	}
	return port.Page[port.Hit]{Items: items, Total: total, Page: p.Page, Limit: limit, HasMore: offset+int64(len(items)) < total}, nil
}
