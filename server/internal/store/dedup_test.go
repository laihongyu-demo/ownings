package store_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// insertNamedTx 直接插一条带商户名与原始商品名的流水，返回 id。
// raw_description 非空代表这条是平台账单导入的行。
func insertNamedTx(t *testing.T, d *sql.DB, accountID int64, date time.Time, amount int64,
	direction, merchant, rawDesc string) int64 {
	t.Helper()
	ts := date.UTC().Format(time.RFC3339)
	res, err := d.Exec(
		`INSERT INTO "transaction"
		   (owner_id, account_id, occur_date, amount, direction, merchant, raw_description, memo, source, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, '', 'manual', ?)`,
		accountID, ts, amount, direction, merchant, rawDesc, ts)
	if err != nil {
		t.Fatalf("插入流水失败: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("取 id 失败: %v", err)
	}
	return id
}

// 真实样本里的形态：支付宝侧商户「淘宝闪购」，银行侧商户「支付宝」（通道名）。
// 两边商户名对不上，只能靠通道名识别，属于弱匹配，必须人工确认。
func TestScanDuplicates_ChannelNameIsWeak(t *testing.T) {
	d, s := setup(t)
	alipay := mustCreateAccount(t, s, store.AccountPlatform, 0)
	bank := mustCreateAccount(t, s, store.AccountDebit, 0)

	day := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	insertNamedTx(t, d, alipay.ID, day, 4680, "expense", "淘宝闪购", "北京烤鸭(北辰蔚蓝城市店)")
	insertNamedTx(t, d, bank.ID, day.Add(2*time.Second), 4680, "expense", "支付宝", "")

	marked, pending, err := s.ScanDuplicates(60 * time.Second)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(marked) != 0 {
		t.Errorf("通道名匹配不应自动打标，实际自动打标 %d 条", len(marked))
	}
	if len(pending) != 1 {
		t.Fatalf("应有 1 条待人工确认，实际 %d", len(pending))
	}
	if pending[0].Strength != store.StrengthWeak {
		t.Errorf("强度应为 weak，实际 %s", pending[0].Strength)
	}
	if pending[0].Amount != 4680 {
		t.Errorf("金额 = %d，期望 4680", pending[0].Amount)
	}
}

func TestScanDuplicates_StrongMerchantAutoMarks(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountPlatform, 0)
	b := mustCreateAccount(t, s, store.AccountDebit, 0)

	day := time.Date(2026, 11, 7, 14, 19, 16, 0, time.UTC)
	insertNamedTx(t, d, a.ID, day, 8000, "expense", "某商户", "转账")
	insertNamedTx(t, d, b.ID, day.Add(3*time.Second), 8000, "expense", "财付通-某商户", "")

	marked, pending, err := s.ScanDuplicates(60 * time.Second)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(marked) != 1 {
		t.Fatalf("应有 1 条自动打标，实际 %d（pending=%d）", len(marked), len(pending))
	}
	if marked[0].Strength != store.StrengthStrong {
		t.Errorf("强度应为 strong，实际 %s", marked[0].Strength)
	}
	// 带 raw_description 的一侧（平台账单）应被保留为主记录
	if marked[0].KeepID == marked[0].DupID {
		t.Error("主记录与重复记录不能相同")
	}
	keep, err := s.GetTransaction(marked[0].KeepID)
	if err != nil {
		t.Fatalf("读取主记录失败: %v", err)
	}
	if keep.RawDescription == "" {
		t.Error("主记录应优先选择带原始商品名的平台账单行")
	}
}

// 转账成对天然满足「金额一致 + 时间接近」，必须排除，否则每笔转账都会被判重。
func TestScanDuplicates_TransferPairExcluded(t *testing.T) {
	_, s := setup(t)
	from := mustCreateAccount(t, s, store.AccountDebit, 100000)
	to := mustCreateAccount(t, s, store.AccountPlatform, 0)

	if _, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: from.ID,
		ToAccountID:   to.ID,
		Amount:        30000,
		OccurDate:     time.Date(2026, 10, 6, 11, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	marked, pending, err := s.ScanDuplicates(60 * time.Second)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(marked)+len(pending) != 0 {
		t.Errorf("转账不应参与去重，实际自动 %d 条 / 待确认 %d 条", len(marked), len(pending))
	}
}

func TestScanDuplicates_WindowBoundary(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountPlatform, 0)
	b := mustCreateAccount(t, s, store.AccountDebit, 0)

	day := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	insertNamedTx(t, d, a.ID, day, 5000, "expense", "某商户", "x")
	insertNamedTx(t, d, b.ID, day.Add(61*time.Second), 5000, "expense", "某商户", "")

	// 商户名相同 → 强匹配会被自动打标，所以用「自动 + 待确认」总数判断是否命中。
	if marked, pending, err := s.ScanDuplicates(60 * time.Second); err != nil {
		t.Fatalf("扫描失败: %v", err)
	} else if len(marked)+len(pending) != 0 {
		t.Errorf("超出窗口不应匹配，实际 %d", len(marked)+len(pending))
	}

	if marked, pending, err := s.ScanDuplicates(90 * time.Second); err != nil {
		t.Fatalf("扫描失败: %v", err)
	} else if len(marked)+len(pending) != 1 {
		t.Errorf("放宽窗口后应匹配到 1 条，实际 %d", len(marked)+len(pending))
	}
}

func TestScanDuplicates_DifferentAmountNotMatched(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountPlatform, 0)
	b := mustCreateAccount(t, s, store.AccountDebit, 0)

	day := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	insertNamedTx(t, d, a.ID, day, 5000, "expense", "某商户", "x")
	insertNamedTx(t, d, b.ID, day, 5001, "expense", "某商户", "")

	if _, pending, err := s.ScanDuplicates(60 * time.Second); err != nil {
		t.Fatalf("扫描失败: %v", err)
	} else if len(pending) != 0 {
		t.Errorf("金额不一致不应匹配，实际 %d", len(pending))
	}
}

func TestApplyAndUndoDedup(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountPlatform, 0)
	b := mustCreateAccount(t, s, store.AccountDebit, 0)

	day := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	keepID := insertNamedTx(t, d, a.ID, day, 4680, "expense", "淘宝闪购", "北京烤鸭")
	dupID := insertNamedTx(t, d, b.ID, day, 4680, "expense", "支付宝", "")

	if err := s.ApplyDedup(keepID, dupID); err != nil {
		t.Fatalf("打标失败: %v", err)
	}
	got, err := s.GetTransaction(dupID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.DuplicateOf == nil || *got.DuplicateOf != keepID {
		t.Errorf("duplicate_of 应指向 %d，实际 %v", keepID, got.DuplicateOf)
	}

	// 撤销
	if err := s.UndoDedup(dupID); err != nil {
		t.Fatalf("撤销失败: %v", err)
	}
	got, _ = s.GetTransaction(dupID)
	if got.DuplicateOf != nil {
		t.Error("撤销后 duplicate_of 应为空")
	}
	if err := s.UndoDedup(dupID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复撤销应返回 ErrNotFound，实际 %v", err)
	}
}

func TestApplyDedup_RejectsInvalid(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountPlatform, 0)
	b := mustCreateAccount(t, s, store.AccountDebit, 0)
	day := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	id1 := insertNamedTx(t, d, a.ID, day, 100, "expense", "x", "")
	id2 := insertNamedTx(t, d, b.ID, day, 100, "expense", "y", "")

	if err := s.ApplyDedup(id1, id1); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("自己标自己应被拒绝，实际 %v", err)
	}
	if err := s.ApplyDedup(id1, 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的记录应返回 ErrNotFound，实际 %v", err)
	}
	_ = id2
}

// 转账不参与去重：即使调用方硬标，也要拒绝。
func TestApplyDedup_RejectsTransfer(t *testing.T) {
	_, s := setup(t)
	from := mustCreateAccount(t, s, store.AccountDebit, 100000)
	to := mustCreateAccount(t, s, store.AccountPlatform, 0)
	f, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: from.ID, ToAccountID: to.ID, Amount: 1000,
		OccurDate: time.Date(2026, 10, 6, 11, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}
	if err := s.ApplyDedup(to.ID, f.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("转账不应被标记为重复，实际 %v", err)
	}
}

// 统计口径三处过滤：软删除、重复、转账。
func TestSumForStatistics_FiltersAll(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountPlatform, 0)
	b := mustCreateAccount(t, s, store.AccountDebit, 0)
	c := mustCreateAccount(t, s, store.AccountCash, 0)

	day := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	keep := insertNamedTx(t, d, a.ID, day, 4680, "expense", "淘宝闪购", "北京烤鸭")
	dup := insertNamedTx(t, d, b.ID, day, 4680, "expense", "支付宝", "")
	if err := s.ApplyDedup(keep, dup); err != nil {
		t.Fatalf("打标失败: %v", err)
	}
	// 一笔正常的收入
	insertNamedTx(t, d, c.ID, day, 10000, "income", "工资", "")
	// 一笔软删除
	deletedID := insertNamedTx(t, d, c.ID, day, 9999, "expense", "作废", "")
	if _, err := d.Exec(`UPDATE "transaction" SET deleted_at = ? WHERE id = ?`, day.Format(time.RFC3339), deletedID); err != nil {
		t.Fatalf("软删除失败: %v", err)
	}
	// 一笔转账
	if _, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: b.ID, ToAccountID: c.ID, Amount: 5000, OccurDate: day,
	}); err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	out, err := s.SumForStatistics(nil,
		day.Add(-24*time.Hour), day.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	// 支出只算未打标的那一笔 4680；转账、软删除、重复都不算
	if out.Expense != 4680 {
		t.Errorf("支出 = %d，期望 4680（重复/软删/转账都不计）", out.Expense)
	}
	if out.Income != 10000 {
		t.Errorf("收入 = %d，期望 10000（转账转入不计）", out.Income)
	}
}
