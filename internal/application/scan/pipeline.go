// Package scan 扫描用例：元数据→采样→识别→聚合→台账→报告 的端到端编排。
package scan

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"dbdlp/internal/application"
	"dbdlp/internal/domain/aggregator"
	"dbdlp/internal/domain/port"
)

// 本文件实现按「模式→表」的扫描编排：
// 单表失败不阻断整体，失败表留存断点（failed），未完成表留存断点（pending），两者均可重试／续扫。

// scanOutcome 一次扫描的产出。
type scanOutcome struct {
	Tables   []port.TableMeta      // 表元数据（含失败表，保证 column_meta 可关联）
	Columns  []port.ColumnMeta     // 字段元数据
	Findings []port.ColumnFinding  // 字段台账（仅含整表扫描成功的表）
	Failed   []port.ScanCheckpoint // 失败表断点
	Scanned  int                   // 整表扫描成功的表数
}

// tableScanResult 单表扫描结果（并发执行时按表顺序槽位回填，避免结果乱序）。
type tableScanResult struct {
	key      string
	tbl      port.TableMeta
	cols     []port.ColumnMeta
	findings []port.ColumnFinding
	reason   string
	canceled bool
	hasTable bool
}

// schemaFailedKey 模式级失败断点键：无法列举字段时记录「模式/*」，重试时重新列举整个模式。
func schemaFailedKey(schemaName string) string { return schemaName + "/*" }

// scanTables 逐模式逐表扫描（表级可按 opts.concurrency 并发）。
//
// doneSet 非空时跳过其中已完成的表（续扫场景）：已完成的表其台账已按表增量落库，
// 不得重复扫描、重复入库。
//
// 断点写入策略：扫描前落 pending（进程中断后可续扫识别出未完成的表），
// 台账写入成功后才置 done，失败则置 failed 并记录原因（可单独重试）。
// 暂停/取消时保留 pending，不把未完成的表误标为失败。
//
// 台账写入策略：按表增量落库；先 SaveFindings 成功再标 done，保证「done 即已落账」。
func (s *Service) scanTables(ctx context.Context, driver port.Driver, conn port.ReadOnlyConn,
	det port.Detector, taskID, dataSourceID string, kept []port.Schema, scope port.ScanScope,
	doneSet map[string]bool, opts scanOptions) scanOutcome {
	var out scanOutcome
	saveCtx := context.WithoutCancel(ctx)
	workers := opts.concurrency
	if workers <= 0 {
		workers = 1
	}
	// 记录历史模式级失败（「模式/*」），仅在重新列举成功时清除对应断点。
	schemaFailed := map[string]bool{}
	if cps, err := s.store.ListCheckpoints(saveCtx, taskID); err == nil {
		for _, cp := range cps {
			if cp.State == checkpointStateFailed && strings.HasSuffix(cp.TableMetaID, "/*") {
				schemaFailed[strings.TrimSuffix(cp.TableMetaID, "/*")] = true
			}
		}
	}
	for _, sc := range kept {
		if ctx.Err() != nil {
			break
		}
		cols, err := driver.ListColumns(ctx, conn, sc.Name)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			// 模式级失败：记录 failed 断点并可参与重试，避免整体任务误报成功。
			key := schemaFailedKey(sc.Name)
			reason := fmt.Sprintf("列举字段失败：%v", err)
			s.markCheckpoint(saveCtx, taskID, key, checkpointStateFailed, reason)
			out.Failed = append(out.Failed, port.ScanCheckpoint{
				TaskID: taskID, TableMetaID: key, ColumnName: "",
				State: checkpointStateFailed, ErrorMessage: reason,
			})
			s.log(ctx, port.LevelWARN, "列举字段失败，已记录失败断点",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "模式", Value: sc.Name},
				port.Field{Key: "原因", Value: err.Error()})
			continue
		}
		// 列举成功：若上次存在模式级失败断点则清除为 done。
		if schemaFailed[sc.Name] {
			s.markCheckpoint(saveCtx, taskID, schemaFailedKey(sc.Name), checkpointStateDone, "")
			schemaFailed[sc.Name] = false
		}

		byTable, order := groupColumns(cols, scope)
		var schemaTables []port.TableMeta
		var schemaCols []port.ColumnMeta

		// 已完成表直接补齐元数据；待扫表进入并发队列。
		var pending []string
		for _, tkey := range order {
			if _, done := doneSet[tkey]; done {
				schemaName, tableName := splitTableKey(tkey)
				tblMeta := port.TableMeta{SchemaName: schemaName, TableName: tableName}
				schemaTables = append(schemaTables, tblMeta)
				schemaCols = append(schemaCols, byTable[tkey]...)
				out.Tables = append(out.Tables, tblMeta)
				out.Columns = append(out.Columns, byTable[tkey]...)
				out.Scanned++
				continue
			}
			pending = append(pending, tkey)
		}

		results := make([]tableScanResult, len(pending))
		work := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range work {
					tkey := pending[idx]
					res := tableScanResult{key: tkey}
					if ctx.Err() != nil {
						res.canceled = true
						results[idx] = res
						continue
					}
					// 先落 pending 断点：进程中断时该表可被续扫识别出来。
					s.markCheckpoint(saveCtx, taskID, tkey, checkpointStatePending, "")
					tbl, tableCols, findings, reason := s.scanTable(ctx, driver, conn, det, taskID, dataSourceID, byTable[tkey], opts)
					res.tbl, res.cols, res.hasTable = tbl, tableCols, tbl.TableName != ""
					if ctx.Err() != nil {
						// 暂停/超时：保留 pending，不记失败，待续扫或重试。
						res.canceled = true
						results[idx] = res
						continue
					}
					if reason != "" {
						res.reason = reason
						s.markCheckpoint(saveCtx, taskID, tkey, checkpointStateFailed, reason)
						results[idx] = res
						continue
					}
					// 先写台账，写入成功后才标 done，避免「标 done 但台账丢失」。
					if len(findings) > 0 {
						if err := s.store.SaveFindings(saveCtx, findings); err != nil {
							reason = fmt.Sprintf("台账写入失败：%v", err)
							res.reason = reason
							s.markCheckpoint(saveCtx, taskID, tkey, checkpointStateFailed, reason)
							s.log(saveCtx, port.LevelERROR, "台账写入失败",
								port.Field{Key: "任务", Value: taskID},
								port.Field{Key: "表", Value: tkey},
								port.Field{Key: "原因", Value: err.Error()})
							results[idx] = res
							continue
						}
					}
					s.markCheckpoint(saveCtx, taskID, tkey, checkpointStateDone, "")
					res.findings = findings
					results[idx] = res
				}
			}()
		}
		for i := range pending {
			work <- i
		}
		close(work)
		wg.Wait()

		for _, r := range results {
			if r.hasTable {
				out.Tables = append(out.Tables, r.tbl)
				out.Columns = append(out.Columns, r.cols...)
				schemaTables = append(schemaTables, r.tbl)
				schemaCols = append(schemaCols, r.cols...)
			}
			if r.canceled {
				continue
			}
			if r.reason != "" {
				out.Failed = append(out.Failed, port.ScanCheckpoint{
					TaskID: taskID, TableMetaID: r.key, ColumnName: "",
					State: checkpointStateFailed, ErrorMessage: r.reason,
				})
				s.log(saveCtx, port.LevelWARN, "表扫描失败，已跳过并留存断点",
					port.Field{Key: "任务", Value: taskID},
					port.Field{Key: "表", Value: r.key},
					port.Field{Key: "原因", Value: r.reason})
				continue
			}
			out.Scanned++
			out.Findings = append(out.Findings, r.findings...)
		}

		// 模式级元数据落库（幂等）：进程中断后续扫可据此补齐缺失的元数据。
		if len(schemaTables) > 0 {
			if err := s.store.SaveMetadata(saveCtx, taskID, []port.Schema{sc}, schemaTables, schemaCols); err != nil {
				s.log(saveCtx, port.LevelWARN, "元数据保存失败",
					port.Field{Key: "任务", Value: taskID},
					port.Field{Key: "模式", Value: sc.Name},
					port.Field{Key: "原因", Value: err.Error()})
			}
		}
	}
	return out
}

// scanTable 扫描单表：返回表元数据、字段元数据、台账条目与失败原因（reason 为空表示成功）。
//
// 失败时丢弃该表已采集到的部分结果——台账只收录整表扫描成功的字段，
// 避免重试／续扫后与既有台账产生重复行（docs/07 EP-18「台账无重复行」）。
func (s *Service) scanTable(ctx context.Context, driver port.Driver, conn port.ReadOnlyConn,
	det port.Detector, taskID, dataSourceID string, cols []port.ColumnMeta, opts scanOptions) (port.TableMeta, []port.ColumnMeta, []port.ColumnFinding, string) {
	schemaName, tableName := cols[0].SchemaName, cols[0].TableName
	tbl := port.TableMeta{SchemaName: schemaName, TableName: tableName}
	stats, serr := driver.TableStats(ctx, conn, schemaName, tableName)
	if serr != nil {
		if ctx.Err() != nil {
			return tbl, cols, nil, ""
		}
		return tbl, cols, nil, fmt.Sprintf("统计表失败：%v", serr)
	}
	tbl.EstRows = stats.EstRows
	tbl.PrimaryKey = stats.PrimaryKey
	tbl.IsLarge = stats.IsLarge
	tbl.IsHuge = stats.IsHuge
	var findings []port.ColumnFinding
	for _, c := range cols {
		if ctx.Err() != nil {
			return tbl, cols, nil, ""
		}
		total, hits, derr := s.sampleAndDetect(ctx, driver, conn, c, stats.PrimaryKey, det, opts)
		if derr != nil {
			if ctx.Err() != nil {
				return tbl, cols, nil, ""
			}
			return tbl, cols, nil, fmt.Sprintf("采样识别失败（%s.%s）：%v", c.TableName, c.ColumnName, derr)
		}
		if total == 0 || len(hits) == 0 {
			continue
		}
		f, aerr := aggregator.New().Aggregate(ctx, c, total, hits)
		if aerr != nil {
			return tbl, cols, nil, fmt.Sprintf("聚合失败：%v", aerr)
		}
		// 真实敏感列的值格式一致、命中率应接近 100%；低于入账下限的零星命中视为列内噪声。
		if !reportableFinding(f) {
			s.log(ctx, port.LevelDEBUG, "字段命中率低于入账下限，不计入敏感台账",
				port.Field{Key: "任务", Value: taskID},
				port.Field{Key: "模式", Value: c.SchemaName},
				port.Field{Key: "表", Value: c.TableName},
				port.Field{Key: "字段", Value: c.ColumnName},
				port.Field{Key: "命中率", Value: fmt.Sprintf("%.2f", f.HitRatio)})
			continue
		}
		f.TaskID = taskID
		f.DataSourceID = dataSourceID
		findings = append(findings, f)
		s.log(ctx, port.LevelDEBUG, "字段检出敏感数据",
			port.Field{Key: "任务", Value: taskID},
			port.Field{Key: "模式", Value: c.SchemaName},
			port.Field{Key: "表", Value: c.TableName},
			port.Field{Key: "字段", Value: c.ColumnName},
			port.Field{Key: "敏感类型", Value: strings.Join(f.SensitiveTypes, ",")},
			port.Field{Key: "风险等级", Value: f.RiskLevel},
			port.Field{Key: "命中率", Value: fmt.Sprintf("%.2f", f.HitRatio)})
	}
	return tbl, cols, findings, ""
}

// minFindingHitRatio 字段级入账命中率下限：真实敏感列的值格式一致，命中率应接近 100%；
// 低于 95% 的零星命中视为列内噪声，不进入敏感字段台账（2026-12-24 口径）。
const minFindingHitRatio = 0.95

// reportableFinding 判断字段聚合结果是否达到入账命中率下限。
func reportableFinding(f port.ColumnFinding) bool {
	return f.HitRatio >= minFindingHitRatio
}

// filterColumnsByTable 取出属于指定表的字段。
func filterColumnsByTable(cols []port.ColumnMeta, tableName string) []port.ColumnMeta {
	var out []port.ColumnMeta
	for _, c := range cols {
		if c.TableName == tableName {
			out = append(out, c)
		}
	}
	return out
}

// groupColumns 按表分组字段，返回表键顺序与分组结果（已剔除排除项）。
func groupColumns(cols []port.ColumnMeta, scope port.ScanScope) (map[string][]port.ColumnMeta, []string) {
	byTable := map[string][]port.ColumnMeta{}
	var order []string
	for _, c := range cols {
		if application.ContainsToken(scope.ExcludeTables, c.TableName) {
			continue
		}
		if application.ContainsToken(scope.ExcludeColumns, c.ColumnName) {
			continue
		}
		tkey := c.SchemaName + "/" + c.TableName
		if _, ok := byTable[tkey]; !ok {
			order = append(order, tkey)
		}
		byTable[tkey] = append(byTable[tkey], c)
	}
	return byTable, order
}

// filterSchemas 过滤系统模式与不在扫描范围内的模式。
func filterSchemas(schemas []port.Schema, scope port.ScanScope) []port.Schema {
	var kept []port.Schema
	for _, sc := range schemas {
		if sc.IsSystem {
			continue
		}
		if scope.IncludeSchemas != "" && !application.ContainsToken(scope.IncludeSchemas, sc.Name) {
			continue
		}
		kept = append(kept, sc)
	}
	return kept
}
