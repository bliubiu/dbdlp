// Package scan 扫描用例：元数据→采样→识别→聚合→台账→报告 的端到端编排。
package scan

import (
	"context"
	"strings"

	"dbdlp/internal/domain/port"
)

// 本文件实现按字段采样与识别调用。

func (s *Service) sampleAndDetect(ctx context.Context, driver port.Driver, conn port.ReadOnlyConn,
	col port.ColumnMeta, pk string, det port.Detector, opts scanOptions) (int, []port.Hit, error) {
	sampleRows := opts.sampleRows
	if sampleRows <= 0 {
		sampleRows = s.sampleRows
	}
	batchSize := opts.batchSize
	if batchSize <= 0 {
		batchSize = s.batchSize
	}
	if batchSize <= 0 {
		batchSize = minInt(sampleRows, 200)
	}
	var total int
	var hits []port.Hit
	lastKey := ""
	for total < sampleRows {
		if err := ctx.Err(); err != nil {
			return total, hits, err
		}
		// 低峰窗口在每批查询前校验，窗口外暂停等待（仅任务显式配置窗口时生效）。
		if err := s.waitLowPeakWindow(ctx, opts.lowPeakWindow); err != nil {
			return total, hits, err
		}
		remaining := sampleRows - total
		reqBatch := batchSize
		if reqBatch > remaining {
			reqBatch = remaining
		}
		noPK := strings.TrimSpace(pk) == ""
		if noPK {
			// 无主键无法稳定分页：一次性取满剩余行数，避免重复扫描同一批数据。
			reqBatch = remaining
		}
		batch, err := driver.SampleRows(ctx, conn, port.SampleQuery{
			Schema: col.SchemaName, Table: col.TableName, Columns: []string{col.ColumnName},
			PrimaryKey: pk, LastKey: lastKey, BatchSize: reqBatch, MaxTextLen: s.maxTextLen,
		})
		if err != nil {
			return total, hits, err
		}
		if len(batch.Values) == 0 {
			break
		}
		for _, row := range batch.Values {
			if len(row) == 0 {
				continue
			}
			v := row[0]
			total++
			if strings.TrimSpace(v) == "" {
				continue
			}
			cellHits, derr := det.DetectValue(ctx, v)
			if derr != nil {
				if ctx.Err() != nil {
					return total, hits, ctx.Err()
				}
				continue
			}
			// 标注采样行号：同一行命中多条规则时，字段级只计 1 行（docs/05 §4.1）。
			for i := range cellHits {
				cellHits[i].RowNo = total
			}
			hits = append(hits, cellHits...)
		}
		if err := ctx.Err(); err != nil {
			return total, hits, err
		}
		if noPK || !batch.HasMore {
			break
		}
		if batch.LastKey == "" || batch.LastKey == lastKey {
			break
		}
		lastKey = batch.LastKey
		// 批次间歇限速（docs/02 §8.6 分批限流）
		if err := s.paceBatch(ctx); err != nil {
			return total, hits, err
		}
	}
	return total, hits, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
