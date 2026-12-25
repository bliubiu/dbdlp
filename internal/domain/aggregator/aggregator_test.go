package aggregator

import (
	"context"
	"testing"

	"dbdlp/internal/domain/port"
)

func TestClassifyRisk(t *testing.T) {
	a := New()

	// 高敏感 + 明文 + 校验通过 + 列名吻合 → high
	f := port.ColumnFinding{SensitiveTypes: []string{"ID_CARD"}, VerifyPassed: true, StorageForm: "plaintext", ColumnName: "id_card_no"}
	r, _ := a.ClassifyRisk(context.Background(), f)
	if r != port.RiskHigh {
		t.Errorf("期望 high，got %s", r)
	}

	// 高敏感 + 校验通过但列名不吻合（如负样本池碰巧过校验的纯数字串）→ medium（EV-03 不得为 high）
	f = port.ColumnFinding{SensitiveTypes: []string{"BANK_CARD"}, VerifyPassed: true, StorageForm: "plaintext", ColumnName: "sample_value"}
	r, _ = a.ClassifyRisk(context.Background(), f)
	if r != port.RiskMedium {
		t.Errorf("期望 medium（校验过但缺上下文吻合），got %s", r)
	}

	// 元数据弱命中（姓名）明文 + 校验未过（语义类无校验概念）→ 强制复核（docs/05 §6.3）
	f = port.ColumnFinding{SensitiveTypes: []string{"NAME"}, VerifyPassed: false, StorageForm: "plaintext"}
	r, _ = a.ClassifyRisk(context.Background(), f)
	if r != port.RiskPendingReview {
		t.Errorf("期望 pending_review（语义强制复核），got %s", r)
	}

	// 元数据弱命中 + 校验通过（混合列含结构化命中）→ medium
	f = port.ColumnFinding{SensitiveTypes: []string{"NAME"}, VerifyPassed: true, StorageForm: "plaintext"}
	r, _ = a.ClassifyRisk(context.Background(), f)
	if r != port.RiskMedium {
		t.Errorf("期望 medium（元数据+已验证），got %s", r)
	}

	// 仅格式命中、未校验 → pending_review
	f = port.ColumnFinding{SensitiveTypes: []string{"FIXED_PHONE"}, VerifyPassed: false, StorageForm: "plaintext"}
	r, _ = a.ClassifyRisk(context.Background(), f)
	if r != port.RiskPendingReview {
		t.Errorf("期望 pending_review，got %s", r)
	}
}

func TestComputeConfidence(t *testing.T) {
	a := New()
	// 校验通过 + 列名吻合 + 高命中率 → high
	f := port.ColumnFinding{SensitiveTypes: []string{"MOBILE_PHONE"}, VerifyPassed: true, HitRatio: 0.8, ColumnName: "phone"}
	c, _ := a.ComputeConfidence(context.Background(), f)
	if c != port.ConfHigh {
		t.Errorf("期望 high，got %s", c)
	}
	// 仅正则命中、低命中率 → low
	f = port.ColumnFinding{SensitiveTypes: []string{"FIXED_PHONE"}, VerifyPassed: false, HitRatio: 0.1, ColumnName: "memo"}
	c, _ = a.ComputeConfidence(context.Background(), f)
	if c != port.ConfLow {
		t.Errorf("期望 low，got %s", c)
	}
}

func TestAggregate(t *testing.T) {
	a := New()
	meta := port.ColumnMeta{SchemaName: "SALES", TableName: "CUSTOMER", ColumnName: "mobile", DataType: "VARCHAR2(20)"}
	hits := []port.Hit{{SensitiveType: "MOBILE_PHONE", VerifyPassed: true, MaskedValue: "138****8000", Confidence: "high"}}
	f, err := a.Aggregate(context.Background(), meta, 20, hits)
	if err != nil {
		t.Fatal(err)
	}
	if f.SampleHit != 1 || f.SampleTotal != 20 {
		t.Errorf("采样统计错误：%d/%d", f.SampleHit, f.SampleTotal)
	}
	if f.HitRatio != 0.05 {
		t.Errorf("命中率错误：%v", f.HitRatio)
	}
	if f.RiskLevel == "" || f.Confidence == "" {
		t.Errorf("风险/置信度未填充")
	}
	if f.SampleMasked != "138****8000" {
		t.Errorf("掩码样例错误：%q", f.SampleMasked)
	}
}

func TestAggregatePendingReview(t *testing.T) {
	a := New()
	meta := port.ColumnMeta{SchemaName: "SALES", TableName: "NEG_POOL", ColumnName: "sample_value", DataType: "VARCHAR2(64)"}
	hits := []port.Hit{{SensitiveType: "FIXED_PHONE", VerifyPassed: false, MaskedValue: "010*****6666", Confidence: "low"}}
	f, err := a.Aggregate(context.Background(), meta, 20, hits)
	if err != nil {
		t.Fatal(err)
	}
	if f.RiskLevel != string(port.RiskPendingReview) {
		t.Errorf("期望 pending_review，got %s", f.RiskLevel)
	}
	if f.ReviewStatus != "pending_review" {
		t.Errorf("期望复核状态 pending_review，got %q", f.ReviewStatus)
	}
}

// TestAggregateHitRowDedup 同一行命中多条规则时，sample_hit 只计 1 行（docs/05 §4.1）。
func TestAggregateHitRowDedup(t *testing.T) {
	a := New()
	meta := port.ColumnMeta{SchemaName: "SALES", TableName: "CUSTOMER", ColumnName: "id_no", DataType: "VARCHAR2(20)"}
	hits := []port.Hit{
		{RuleID: "ID_CARD", SensitiveType: "ID_CARD", VerifyPassed: true, RowNo: 1, MaskedValue: "110***********1234"},
		{RuleID: "BANK_CARD", SensitiveType: "BANK_CARD", VerifyPassed: true, RowNo: 1, MaskedValue: "************1234"},
		{RuleID: "ID_CARD", SensitiveType: "ID_CARD", VerifyPassed: true, RowNo: 2, MaskedValue: "110***********5678"},
	}
	f, err := a.Aggregate(context.Background(), meta, 4, hits)
	if err != nil {
		t.Fatal(err)
	}
	if f.SampleHit != 2 {
		t.Errorf("期望命中行数 2（3 条命中覆盖 2 行），got %d", f.SampleHit)
	}
	if f.HitRatio != 0.5 {
		t.Errorf("期望命中率 0.5，got %v", f.HitRatio)
	}
}

// TestAggregateThreshold 规则阈值生效：hit_ratio 未达 threshold 不得判 high（docs/05 §4.1/§4.2）。
func TestAggregateThreshold(t *testing.T) {
	a := New()
	meta := port.ColumnMeta{SchemaName: "SALES", TableName: "CUSTOMER", ColumnName: "phone", DataType: "VARCHAR2(20)"}
	// 10 行采样，6 行命中，阈值 0.8 → 未达阈值，置信度降为 medium。
	hits := make([]port.Hit, 0, 6)
	for i := 1; i <= 6; i++ {
		hits = append(hits, port.Hit{RuleID: "MOBILE_PHONE", SensitiveType: "MOBILE_PHONE", VerifyPassed: true, RowNo: i, Threshold: 0.8, MaskedValue: "138****8000"})
	}
	f, err := a.Aggregate(context.Background(), meta, 10, hits)
	if err != nil {
		t.Fatal(err)
	}
	if f.Confidence != string(port.ConfMedium) {
		t.Errorf("命中率 0.6 < 阈值 0.8，期望置信度 medium，got %s", f.Confidence)
	}

	// 阈值内（0.6 ≥ 0.5）→ 保持 high。
	for i := range hits {
		hits[i].Threshold = 0.5
	}
	f, err = a.Aggregate(context.Background(), meta, 10, hits)
	if err != nil {
		t.Fatal(err)
	}
	if f.Confidence != string(port.ConfHigh) {
		t.Errorf("命中率 0.6 ≥ 阈值 0.5，期望置信度 high，got %s", f.Confidence)
	}
}

// TestClassifyRiskHitRatio 未过校验但命中率达到阈值时起评 medium，低于阈值进待复核。
func TestClassifyRiskHitRatio(t *testing.T) {
	a := New()
	strong := port.ColumnFinding{
		SensitiveTypes: []string{"FIXED_PHONE"}, VerifyPassed: false, StorageForm: "plaintext",
		HitRatio: 0.9, Hits: []port.Hit{{Threshold: 0.8}},
	}
	if r, _ := a.ClassifyRisk(context.Background(), strong); r != port.RiskMedium {
		t.Errorf("格式特征强且达阈值，期望 medium，got %s", r)
	}
	weak := port.ColumnFinding{
		SensitiveTypes: []string{"FIXED_PHONE"}, VerifyPassed: false, StorageForm: "plaintext",
		HitRatio: 0.1, Hits: []port.Hit{{Threshold: 0.8}},
	}
	if r, _ := a.ClassifyRisk(context.Background(), weak); r != port.RiskPendingReview {
		t.Errorf("命中率低且校验未过，期望 pending_review，got %s", r)
	}
}

// TestClassifyRiskWeakFormatLowRatio 弱格式类校验通过但列名不吻合且命中率低于阈值 → 待复核，
// 避免时长/编号串命中邮编、配置键命中域名等噪声进入中风险。
func TestClassifyRiskWeakFormatLowRatio(t *testing.T) {
	a := New()
	f := port.ColumnFinding{
		SensitiveTypes: []string{"POSTCODE"}, VerifyPassed: true, StorageForm: "plaintext",
		ColumnName: "DURATION_", HitRatio: 0.1, Hits: []port.Hit{{Threshold: 0.6}},
	}
	if r, _ := a.ClassifyRisk(context.Background(), f); r != port.RiskPendingReview {
		t.Errorf("弱格式低命中率期望 pending_review，got %s", r)
	}
	// 列名吻合（POST_CODE）且命中率达阈值 → 保持中低风险
	f.ColumnName = "POST_CODE"
	f.HitRatio = 0.8
	if r, _ := a.ClassifyRisk(context.Background(), f); r != port.RiskMediumLow {
		t.Errorf("列名吻合且命中率达标期望 medium_low，got %s", r)
	}
}
