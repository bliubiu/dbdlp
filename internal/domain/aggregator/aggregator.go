// Package aggregator 字段级聚合：风险分级与置信度计算（唯一入口）。
package aggregator

import (
	"context"
	"strings"

	"dbdlp/internal/domain/port"
	"dbdlp/internal/domain/rule"
)

// defaultHitRatio 规则未声明阈值时使用的命中率门槛（docs/05 §4.1）。
const defaultHitRatio = 0.5

type aggregator struct{}

// New 构造聚合器。
func New() port.Aggregator { return &aggregator{} }

// Aggregate 汇总单字段命中，计算比值/类型/验证/风险/置信度/样例，返回完整台账项。
func (a *aggregator) Aggregate(_ context.Context, meta port.ColumnMeta, sampleTotal int, hits []port.Hit) (port.ColumnFinding, error) {
	f := port.ColumnFinding{
		SchemaName:    meta.SchemaName,
		TableName:     meta.TableName,
		ColumnName:    meta.ColumnName,
		DataType:      meta.DataType,
		ColumnComment: meta.Comment,
		SampleTotal:   sampleTotal,
		Hits:          hits,
		StorageForm:   "plaintext",
	}
	// sample_hit 口径为「至少命中一条启用规则的样本行数」，不是命中条数
	// （docs/05 §4.1）：同一行命中多条规则只计 1，避免命中率虚高。
	f.SampleHit = hitRowCount(hits)
	if f.SampleHit > sampleTotal {
		// 脏数据钳制，保证 sample_hit ≤ sample_total。
		f.SampleHit = sampleTotal
	}
	if sampleTotal > 0 {
		f.HitRatio = float64(f.SampleHit) / float64(sampleTotal)
	}
	types := map[string]bool{}
	verify := false
	var sampleMasked []string
	for _, h := range hits {
		types[h.SensitiveType] = true
		if h.VerifyPassed {
			verify = true
		}
		if h.MaskedValue != "" && len(sampleMasked) < 5 {
			sampleMasked = append(sampleMasked, h.MaskedValue)
		}
	}
	for t := range types {
		f.SensitiveTypes = append(f.SensitiveTypes, t)
	}
	f.VerifyPassed = verify
	f.SampleMasked = strings.Join(sampleMasked, " | ")
	threshold := columnThreshold(hits)
	risk := a.classifyRisk(f, threshold)
	f.RiskLevel = string(risk)
	if risk == port.RiskPendingReview {
		// 仅格式命中/校验未过 → 进人工复核（docs/07 EV-04）
		f.ReviewStatus = "pending_review"
	}
	f.Confidence = string(a.computeConfidence(f, threshold))
	return f, nil
}

// hitRowCount 统计命中样本行数：同一行命中多条规则只计 1。
// 未带行号（RowNo=0，如单元测试直接构造）的命中按条计入，保持向后兼容。
func hitRowCount(hits []port.Hit) int {
	rows := map[int]bool{}
	unnumbered := 0
	for _, h := range hits {
		if h.RowNo > 0 {
			rows[h.RowNo] = true
			continue
		}
		unnumbered++
	}
	return len(rows) + unnumbered
}

// columnThreshold 取本字段命中规则的最高阈值；多规则命中取最高，避免低阈值放行
// （docs/05 §4.1）。全部未声明阈值时返回 0，由调用方回退默认门槛。
func columnThreshold(hits []port.Hit) float64 {
	var t float64
	for _, h := range hits {
		if h.Threshold > t {
			t = h.Threshold
		}
	}
	return t
}

// effectiveThreshold 归一化阈值：未声明（≤0）时回退默认 0.5。
func effectiveThreshold(t float64) float64 {
	if t > 0 {
		return t
	}
	return defaultHitRatio
}

// columnMatches 列名/注释与敏感类型是否吻合（docs/02 §14.4 置信度维度）。
func columnMatches(f port.ColumnFinding) bool {
	matched := rule.MatchColumnMeta(f.ColumnName, f.ColumnComment)
	for _, t := range f.SensitiveTypes {
		for _, m := range matched {
			if m == t {
				return true
			}
		}
	}
	return false
}

// ClassifyRisk 风险分级（docs/02 §14.3）；阈值取字段命中规则的最高 threshold。
func (a *aggregator) ClassifyRisk(_ context.Context, f port.ColumnFinding) (port.RiskLevel, error) {
	return a.classifyRisk(f, columnThreshold(f.Hits)), nil
}

// classifyRisk 风险分级实现。
// high 须同时满足列名/注释吻合：负样本池中碰巧通过校验的纯数字串
// （如订单号过 Luhn）因缺乏上下文吻合降为 medium，交人工确认（docs/07 EV-03/EV-04）。
func (a *aggregator) classifyRisk(f port.ColumnFinding, threshold float64) port.RiskLevel {
	hasHigh := false
	hasMeta := false
	for _, t := range f.SensitiveTypes {
		if rule.HighSensitivity[t] {
			hasHigh = true
		}
		if t == "NAME" || t == "ADDRESS" || t == "COMPANY" {
			hasMeta = true
		}
	}
	eff := effectiveThreshold(threshold)
	plaintext := f.StorageForm == "plaintext" || f.StorageForm == ""
	colMatch := columnMatches(f)
	switch {
	case hasHigh && f.VerifyPassed && colMatch && plaintext:
		return port.RiskHigh
	case hasHigh && f.VerifyPassed && plaintext:
		return port.RiskMedium
	case hasMeta && plaintext && f.VerifyPassed:
		return port.RiskMedium
	case f.StorageForm == "hash" || f.StorageForm == "encrypted":
		return port.RiskMediumLow
	case f.VerifyPassed && plaintext && !hasHigh && !hasMeta && f.HitRatio < eff:
		// 弱格式类（邮编/域名/IP 等）校验通过但列名不吻合且命中率低于规则阈值：
		// 低占比命中视为噪声，降为待复核，避免版本号/配置键/时长串误判为敏感字段。
		return port.RiskPendingReview
	case f.VerifyPassed && plaintext:
		return port.RiskMediumLow
	case len(f.SensitiveTypes) > 0 && !f.VerifyPassed && hasMeta:
		// 语义类无校验概念，命中即强制人工复核（docs/05 §6.3）。
		return port.RiskPendingReview
	case len(f.SensitiveTypes) > 0 && !f.VerifyPassed && f.HitRatio >= eff:
		// 仅格式命中但命中率达到规则阈值（格式特征强）→ 中风险，仍需人工确认。
		return port.RiskMedium
	case len(f.SensitiveTypes) > 0 && !f.VerifyPassed:
		return port.RiskPendingReview
	default:
		return port.RiskLow
	}
}

// ComputeConfidence 置信度（docs/02 §14.4）；阈值取字段命中规则的最高 threshold。
func (a *aggregator) ComputeConfidence(_ context.Context, f port.ColumnFinding) (port.Confidence, error) {
	return a.computeConfidence(f, columnThreshold(f.Hits)), nil
}

// computeConfidence 置信度实现。
func (a *aggregator) computeConfidence(f port.ColumnFinding, threshold float64) port.Confidence {
	eff := effectiveThreshold(threshold)
	colMatch := columnMatches(f)
	switch {
	case f.VerifyPassed && colMatch && f.HitRatio >= eff:
		return port.ConfHigh
	case f.VerifyPassed || f.HitRatio >= eff:
		return port.ConfMedium
	default:
		return port.ConfLow
	}
}
