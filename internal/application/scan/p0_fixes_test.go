package scan

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	apptesting "dbdlp/internal/application/testing"
	"dbdlp/internal/domain/port"
	"dbdlp/internal/domain/rule"
	dsdriver "dbdlp/internal/infrastructure/datasource"
	"dbdlp/internal/infrastructure/reporter"
	"dbdlp/internal/infrastructure/store"
)

// newP0Service 使用指定驱动与存储构造扫描服务。
func newP0Service(t *testing.T, st port.Store, driver port.Driver) *Service {
	t.Helper()
	return NewService(
		st,
		func(port.Dialect) (port.Driver, error) { return driver, nil },
		func(f port.ReportFormat) (port.Reporter, error) { return reporter.New(f) },
		func() ([]port.Rule, string, error) { return rule.BuildRules("") },
		func(s string) (string, error) { return s, nil },
		apptesting.NewNopLogger(), 20, 2000,
	)
}

// waitTask 轮询任务直至达到目标状态或超时。
func waitTask(t *testing.T, st port.Store, taskID string, want port.TaskStatus) port.ScanTask {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last port.ScanTask
	for time.Now().Before(deadline) {
		task, err := st.GetTask(context.Background(), taskID)
		if err != nil {
			t.Fatalf("读取任务失败：%v", err)
		}
		last = task
		if task.Status == want {
			return task
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待任务状态 %s 超时，实际 %s", want, last.Status)
	return last
}

// gateDriver 在首次采样时阻塞直到上下文取消，用于验证真实暂停。
type gateDriver struct {
	port.Driver
	mu          sync.Mutex
	blockFirst  bool
	startedOnce sync.Once
	started     chan struct{}
}

func (d *gateDriver) SampleRows(ctx context.Context, conn port.ReadOnlyConn, q port.SampleQuery) (port.RowBatch, error) {
	d.mu.Lock()
	block := d.blockFirst
	d.blockFirst = false
	d.mu.Unlock()
	if block {
		d.startedOnce.Do(func() { close(d.started) })
		<-ctx.Done()
		return port.RowBatch{}, ctx.Err()
	}
	return d.Driver.SampleRows(ctx, conn, q)
}

// TestP0_暂停后任务保留断点并可续扫完成：暂停是真实中断，不把任务标为失败。
func TestP0_暂停后任务保留断点并可续扫完成(t *testing.T) {
	ctx := context.Background()
	target := setupTwoTableDB(t)
	base, err := dsdriver.NewDriver(port.DialectSQLite)
	if err != nil {
		t.Fatalf("构造驱动：%v", err)
	}
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	defer st.Close()
	gate := &gateDriver{Driver: base, blockFirst: true, started: make(chan struct{})}
	svc := newP0Service(t, st, gate)
	seedDataSource(t, st, "ds-pause", target)

	taskID, err := svc.Start(ctx, "ds-pause", "", "", RunOptions{SampleRows: 5, BatchSize: 2, Concurrency: 1})
	if err != nil {
		t.Fatalf("发起异步扫描失败：%v", err)
	}
	select {
	case <-gate.started:
	case <-time.After(2 * time.Second):
		t.Fatalf("扫描任务未进入采样阶段")
	}
	if err := svc.PauseTask(ctx, taskID); err != nil {
		t.Fatalf("暂停任务失败：%v", err)
	}
	// 等待执行协程退出并落库暂停状态。
	deadline := time.Now().Add(3 * time.Second)
	for svc.isTaskActive(taskID) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if svc.isTaskActive(taskID) {
		t.Fatalf("暂停后执行协程未退出")
	}
	if task := waitTask(t, st, taskID, port.TaskStatusPaused); task.Status != port.TaskStatusPaused {
		t.Fatalf("暂停后任务状态应为 paused，实际 %s", task.Status)
	}
	// 续扫：应可继续并完成。
	if err := svc.StartResume(ctx, taskID, "", ""); err != nil {
		t.Fatalf("恢复任务失败：%v", err)
	}
	final := waitTask(t, st, taskID, port.TaskStatusDone)
	var summary port.TaskSummary
	if err := json.Unmarshal([]byte(final.Summary), &summary); err != nil {
		t.Fatalf("解析汇总失败：%v", err)
	}
	if summary.HitColumnCount != 2 {
		t.Fatalf("续扫完成后命中字段数应为 2，实际 %d（%s）", summary.HitColumnCount, final.Summary)
	}
}

// flakySchemaDriver 首次列举字段失败，用于验证模式级失败断点与重试。
type flakySchemaDriver struct {
	port.Driver
	mu        sync.Mutex
	remaining int
}

func (d *flakySchemaDriver) ListColumns(ctx context.Context, conn port.ReadOnlyConn, schema string) ([]port.ColumnMeta, error) {
	d.mu.Lock()
	if d.remaining > 0 {
		d.remaining--
		d.mu.Unlock()
		return nil, errors.New("模拟模式字段列举失败")
	}
	d.mu.Unlock()
	return d.Driver.ListColumns(ctx, conn, schema)
}

// TestP0_模式级列举失败记失败断点且可重试：全部模式失败时任务不得假成功。
func TestP0_模式级列举失败记失败断点且可重试(t *testing.T) {
	ctx := context.Background()
	target := setupTwoTableDB(t)
	base, err := dsdriver.NewDriver(port.DialectSQLite)
	if err != nil {
		t.Fatalf("构造驱动：%v", err)
	}
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	defer st.Close()
	driver := &flakySchemaDriver{Driver: base, remaining: 1}
	svc := newP0Service(t, st, driver)
	seedDataSource(t, st, "ds-schema", target)

	taskID, err := svc.Run(ctx, "ds-schema", "", "")
	if err != nil {
		t.Fatalf("执行扫描失败：%v", err)
	}
	task, err := st.GetTask(ctx, taskID)
	if err != nil {
		t.Fatalf("读取任务失败：%v", err)
	}
	if task.Status != port.TaskStatusFailed {
		t.Fatalf("全部模式列举失败时任务应为 failed，实际 %s", task.Status)
	}
	cps, err := st.ListCheckpoints(ctx, taskID)
	if err != nil {
		t.Fatalf("读取断点失败：%v", err)
	}
	foundSchemaFailed := false
	for _, cp := range cps {
		if cp.TableMetaID == "main/*" && cp.State == checkpointStateFailed && cp.ErrorMessage != "" {
			foundSchemaFailed = true
		}
	}
	if !foundSchemaFailed {
		t.Fatalf("应存在 main/* 失败断点，实际 %+v", cps)
	}
	res, err := svc.RetryFailed(ctx, taskID, "", "")
	if err != nil {
		t.Fatalf("重试失败：%v", err)
	}
	if res.Status != port.TaskStatusDone || res.Remaining != 0 {
		t.Fatalf("模式级重试后应完成，实际 status=%s remaining=%d", res.Status, res.Remaining)
	}
	got := findingTables(t, st, taskID)
	if got["USERS/PHONE"] != 1 || got["ORDERS/PHONE"] != 1 {
		t.Fatalf("模式级重试后台账应含两表各一条，实际 %v", got)
	}
}

// failOnceFindingsStore 首次 SaveFindings 返回错误，用于验证「先写台账成功再标 done」。
type failOnceFindingsStore struct {
	port.Store
	mu     sync.Mutex
	failed bool
}

func (s *failOnceFindingsStore) SaveFindings(ctx context.Context, findings []port.ColumnFinding) error {
	s.mu.Lock()
	if !s.failed {
		s.failed = true
		s.mu.Unlock()
		return errors.New("模拟台账写入失败")
	}
	s.mu.Unlock()
	return s.Store.SaveFindings(ctx, findings)
}

// setupSinglePhoneTable 建单表 SQLite 目标库。
func setupSinglePhoneTable(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "single.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("打开目标库：%v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE USERS (ID INTEGER PRIMARY KEY, PHONE VARCHAR(20))`); err != nil {
		t.Fatalf("建表：%v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(`INSERT INTO USERS (ID, PHONE) VALUES (?,?)`, i+1, fmt.Sprintf("1380000800%d", i)); err != nil {
			t.Fatalf("插数：%v", err)
		}
	}
	return path
}

// TestP0_台账写入失败不标记表完成：写入失败时必须保留 failed 断点且可重试补齐。
func TestP0_台账写入失败不标记表完成(t *testing.T) {
	ctx := context.Background()
	target := setupSinglePhoneTable(t)
	base, err := dsdriver.NewDriver(port.DialectSQLite)
	if err != nil {
		t.Fatalf("构造驱动：%v", err)
	}
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	defer st.Close()
	wrapped := &failOnceFindingsStore{Store: st}
	svc := newP0Service(t, wrapped, base)
	seedDataSource(t, st, "ds-ledger", target)

	taskID, err := svc.Run(ctx, "ds-ledger", "", "")
	if err != nil {
		t.Fatalf("执行扫描失败：%v", err)
	}
	task, err := st.GetTask(ctx, taskID)
	if err != nil {
		t.Fatalf("读取任务失败：%v", err)
	}
	if task.Status != port.TaskStatusFailed {
		t.Fatalf("台账写入失败且无成功表时任务应为 failed，实际 %s", task.Status)
	}
	cps, err := st.ListCheckpoints(ctx, taskID)
	if err != nil {
		t.Fatalf("读取断点失败：%v", err)
	}
	sawFailed := false
	for _, cp := range cps {
		if cp.TableMetaID == "main/USERS" && cp.State == checkpointStateDone {
			t.Fatalf("台账写入失败的表不应标为 done：%+v", cp)
		}
		if cp.TableMetaID == "main/USERS" && cp.State == checkpointStateFailed && cp.ErrorMessage != "" {
			sawFailed = true
		}
	}
	if !sawFailed {
		t.Fatalf("应存在 main/USERS 失败断点，实际 %+v", cps)
	}
	res, err := svc.RetryFailed(ctx, taskID, "", "")
	if err != nil {
		t.Fatalf("重试失败：%v", err)
	}
	if res.Status != port.TaskStatusDone || res.NewFindings != 1 {
		t.Fatalf("重试后应完成并新增 1 条台账，实际 %+v", res)
	}
}

// noPKDriver 强制目标表无主键（SQLite 适配器默认回退 rowid，需显式清空以覆盖无主键分支）。
type noPKDriver struct{ port.Driver }

func (d *noPKDriver) TableStats(ctx context.Context, conn port.ReadOnlyConn, schema, table string) (port.TableStats, error) {
	ts, err := d.Driver.TableStats(ctx, conn, schema, table)
	ts.PrimaryKey = ""
	return ts, err
}

// TestP0_无主键表采样不重复：无主键无法分页时一次取满剩余行数，不得重复计数。
func TestP0_无主键表采样不重复(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nopk.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("打开目标库：%v", err)
	}
	if _, err := db.Exec(`CREATE TABLE NO_PK (PHONE VARCHAR(20))`); err != nil {
		t.Fatalf("建表：%v", err)
	}
	for i := 0; i < 30; i++ {
		if _, err := db.Exec(`INSERT INTO NO_PK (PHONE) VALUES (?)`, fmt.Sprintf("1380000%04d", i)); err != nil {
			t.Fatalf("插数：%v", err)
		}
	}
	_ = db.Close()
	base, err := dsdriver.NewDriver(port.DialectSQLite)
	if err != nil {
		t.Fatalf("构造驱动：%v", err)
	}
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	defer st.Close()
	svc := newP0Service(t, st, &noPKDriver{Driver: base})
	seedDataSource(t, st, "ds-nopk", path)
	taskID, err := svc.RunWithOptions(ctx, "ds-nopk", "", "", RunOptions{SampleRows: 20, BatchSize: 5, Concurrency: 1})
	if err != nil {
		t.Fatalf("执行扫描失败：%v", err)
	}
	page, err := st.ListFindings(ctx, port.FindingFilter{TaskID: taskID, Page: 1, Limit: 100})
	if err != nil {
		t.Fatalf("读取台账失败：%v", err)
	}
	found := false
	for _, f := range page.Items {
		if f.ColumnName == "PHONE" {
			found = true
			if f.SampleTotal != 20 {
				t.Fatalf("无主键表采样行数应为 20，实际 %d", f.SampleTotal)
			}
		}
	}
	if !found {
		t.Fatalf("无主键表应检出 PHONE 字段台账")
	}
}

// TestP0_任务与报告使用可读实例名：数据源配置优先 displayName，报告产物不展示内部实例标识。
func TestP0_任务与报告使用可读实例名(t *testing.T) {
	ctx := context.Background()
	target := setupSinglePhoneTable(t)
	base, err := dsdriver.NewDriver(port.DialectSQLite)
	if err != nil {
		t.Fatalf("构造驱动：%v", err)
	}
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	defer st.Close()
	if err := st.CreateDataSource(ctx, port.DataSource{
		ID: "ds-name", Name: "raw-ds-name", DisplayName: "核心业务库", Dialect: port.DialectSQLite,
		DSNEnc: target, Enabled: true, QueryTimeoutMs: 30000, ConnTimeoutMs: 10000,
	}); err != nil {
		t.Fatalf("登记数据源失败：%v", err)
	}
	svc := newP0Service(t, st, base)
	outDir := filepath.Join(t.TempDir(), "reports")
	taskID, err := svc.Run(ctx, "ds-name", "html", outDir)
	if err != nil {
		t.Fatalf("执行扫描失败：%v", err)
	}
	arts, err := st.ListReports(ctx, taskID, port.Pagination{Page: 1, Limit: 10})
	if err != nil {
		t.Fatalf("读取报告产物失败：%v", err)
	}
	if len(arts.Items) == 0 {
		t.Fatalf("应自动生成 HTML 报告")
	}
	raw, err := os.ReadFile(arts.Items[0].FilePath)
	if err != nil {
		t.Fatalf("读取报告文件失败：%v", err)
	}
	if !strings.Contains(string(raw), "核心业务库") {
		t.Fatalf("报告应展示可读实例名「核心业务库」")
	}
	if strings.Contains(string(raw), "raw-ds-name") {
		t.Fatalf("报告不应展示内部实例标识 raw-ds-name")
	}
}

// TestP0_导出报告优先使用任务规则版本快照：当前规则变更不得改写历史任务报告中的规则清单。
func TestP0_导出报告优先使用任务规则版本快照(t *testing.T) {
	ctx := context.Background()
	st, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("打开元数据库：%v", err)
	}
	defer st.Close()
	seedDataSource(t, st, "ds-report", setupTwoTableDB(t))
	oldRules := []port.Rule{{
		RuleID: "MOBILE_PHONE", SensitiveType: "MOBILE_PHONE", Enabled: true, Regex: `^1[3-9]\d{9}$`,
		Verifier: "mobile_segment", Threshold: 0.9,
	}}
	if err := st.SaveRuleSnapshot(ctx, "ver-old", oldRules); err != nil {
		t.Fatalf("保存规则快照失败：%v", err)
	}
	svc := newP0Service(t, st, &noPKDriver{Driver: mustSQLiteDriver(t)})
	newRules := []port.Rule{{
		RuleID: "MOBILE_PHONE", SensitiveType: "MOBILE_PHONE", Enabled: true, Regex: `^999\d+$`,
		Verifier: "luhn", Threshold: 0.1,
	}}
	outDir := filepath.Join(t.TempDir(), "reports")
	if err := svc.exportReport(ctx, "task-old", "ds-report", "ver-old", nil, newRules, "html", outDir); err != nil {
		t.Fatalf("导出历史报告失败：%v", err)
	}
	files, err := filepath.Glob(filepath.Join(outDir, "*.html"))
	if err != nil || len(files) != 1 {
		t.Fatalf("应生成 1 份 HTML 报告，实际 %v（%v）", files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatalf("读取报告失败：%v", err)
	}
	if !strings.Contains(string(raw), "mobile_segment") || !strings.Contains(string(raw), "0.90") || strings.Contains(string(raw), "luhn") {
		t.Fatalf("历史报告应输出任务规则版本快照而非当前规则")
	}
}

func mustSQLiteDriver(t *testing.T) port.Driver {
	t.Helper()
	d, err := dsdriver.NewDriver(port.DialectSQLite)
	if err != nil {
		t.Fatalf("构造 SQLite 驱动失败：%v", err)
	}
	return d
}
