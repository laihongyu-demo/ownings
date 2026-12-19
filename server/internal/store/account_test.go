package store_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/db"
	"github.com/laihongyu-demo/ownings/server/internal/migrate"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func setup(t *testing.T) (*sql.DB, *store.Store) {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := migrate.Up(d, migrate.UpOptions{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return d, store.New(d)
}

func mustCreateAccount(t *testing.T, s *store.Store, typ store.AccountType, opening int64) *store.Account {
	t.Helper()
	acc, err := s.CreateAccount(store.CreateAccountInput{
		Name:           "测试账户",
		Type:           typ,
		OpeningBalance: opening,
		OpeningDate:    time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("创建账户失败: %v", err)
	}
	return acc
}

type txOpt func(*txParams)

type txParams struct {
	deleted   bool
	duplicate bool
	transfer  bool
}

func withDeleted() txOpt      { return func(p *txParams) { p.deleted = true } }
func withDuplicate() txOpt    { return func(p *txParams) { p.duplicate = true } }
func withTransferPair() txOpt { return func(p *txParams) { p.transfer = true } }

func insertTx(t *testing.T, d *sql.DB, accountID int64, date time.Time, amountCents int64, direction string, opts ...txOpt) {
	t.Helper()
	p := txParams{}
	for _, o := range opts {
		o(&p)
	}
	var deletedAt any
	if p.deleted {
		deletedAt = date.Format(time.RFC3339)
	}
	var duplicateOf, transferPair any
	if p.duplicate {
		duplicateOf = 1
	}
	if p.transfer {
		transferPair = 1
	}
	_, err := d.Exec(
		`INSERT INTO "transaction"
		   (owner_id, account_id, occur_date, amount, direction, transfer_pair_id, duplicate_of, deleted_at, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)`,
		accountID, date.UTC().Format(time.RFC3339), amountCents, direction,
		transferPair, duplicateOf, deletedAt, date.UTC().Format(time.RFC3339),
	)
	if err != nil {
		t.Fatalf("插入交易失败: %v", err)
	}
}

func TestBalance_IncomeAndExpense(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 100000) // 1000.00 元

	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	insertTx(t, d, acc.ID, day, 5000, "income")   // +50.00
	insertTx(t, d, acc.ID, day, 12345, "expense") // -123.45

	got, err := s.CurrentBalance(acc.ID)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	want := int64(100000 + 5000 - 12345)
	if got != want {
		t.Errorf("余额 = %d，期望 %d", got, want)
	}
}

func TestBalance_NeutralIsIgnored(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountPlatform, 10000)

	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	// 不计收支：余额宝申购等，M1 阶段不参与余额（ADR-0005）
	insertTx(t, d, acc.ID, day, 8000, "neutral")

	got, err := s.CurrentBalance(acc.ID)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if got != 10000 {
		t.Errorf("中性交易不应影响余额，得到 %d，期望 10000", got)
	}
}

func TestBalance_SoftDeletedIsIgnored(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 10000)

	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	insertTx(t, d, acc.ID, day, 5000, "expense")
	insertTx(t, d, acc.ID, day, 9999, "expense", withDeleted())

	got, err := s.CurrentBalance(acc.ID)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if want := int64(10000 - 5000); got != want {
		t.Errorf("软删除交易不应计入，得到 %d，期望 %d", got, want)
	}
}

// 去重只影响收支统计，不影响资金实际流动——这条最容易写反，用测试守住。
func TestBalance_DuplicateStillCounted(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 10000)

	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	insertTx(t, d, acc.ID, day, 5000, "expense", withDuplicate())

	got, err := s.CurrentBalance(acc.ID)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if want := int64(10000 - 5000); got != want {
		t.Errorf("被标重复的交易仍应计入余额，得到 %d，期望 %d", got, want)
	}
}

func TestBalance_TransferAffectsBalance(t *testing.T) {
	d, s := setup(t)
	from := mustCreateAccount(t, s, store.AccountDebit, 100000)
	to := mustCreateAccount(t, s, store.AccountPlatform, 0)

	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	// 转账成对：一笔出、一笔入，各自影响余额，但不计收支
	insertTx(t, d, from.ID, day, 30000, "expense", withTransferPair())
	insertTx(t, d, to.ID, day, 30000, "income", withTransferPair())

	gotFrom, err := s.CurrentBalance(from.ID)
	if err != nil {
		t.Fatalf("计算转出账户余额失败: %v", err)
	}
	if want := int64(70000); gotFrom != want {
		t.Errorf("转出账户余额 = %d，期望 %d", gotFrom, want)
	}

	gotTo, err := s.CurrentBalance(to.ID)
	if err != nil {
		t.Fatalf("计算转入账户余额失败: %v", err)
	}
	if want := int64(30000); gotTo != want {
		t.Errorf("转入账户余额 = %d，期望 %d", gotTo, want)
	}
}

func TestBalance_AsOfFiltersByDate(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 10000)

	insertTx(t, d, acc.ID, time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC), 5000, "expense")
	insertTx(t, d, acc.ID, time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC), 2000, "expense")

	// 9-15 时点：只应计入 9-10 那笔
	got, err := s.BalanceAsOf(acc.ID, time.Date(2026, 9, 15, 23, 59, 59, 0, time.UTC))
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if want := int64(5000); got != want {
		t.Errorf("9-15 余额 = %d，期望 %d", got, want)
	}

	// 9-30 时点：两笔都计入
	got2, err := s.BalanceAsOf(acc.ID, time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if want := int64(3000); got2 != want {
		t.Errorf("9-30 余额 = %d，期望 %d", got2, want)
	}
}

func TestBalance_CreditCardNegative(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCreditCard, -50000) // 欠款 500.00

	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	insertTx(t, d, acc.ID, day, 20000, "expense") // 又刷了 200

	got, err := s.CurrentBalance(acc.ID)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if want := int64(-70000); got != want {
		t.Errorf("信用卡余额 = %d，期望 %d", got, want)
	}
	if !store.AccountCreditCard.AllowsNegative() {
		t.Error("信用卡应允许负余额")
	}
	if store.AccountDebit.AllowsNegative() {
		t.Error("储蓄卡不应允许负余额")
	}
}

func TestCreateAccount_Validation(t *testing.T) {
	_, s := setup(t)

	cases := []struct {
		name string
		in   store.CreateAccountInput
	}{
		{"空名称", store.CreateAccountInput{Type: store.AccountCash, OpeningDate: time.Now()}},
		{"未知类型", store.CreateAccountInput{Name: "x", Type: "bitcoin", OpeningDate: time.Now()}},
		{"缺期初日期", store.CreateAccountInput{Name: "x", Type: store.AccountCash}},
	}
	for _, c := range cases {
		if _, err := s.CreateAccount(c.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", c.name, err)
		}
	}
}

func TestUpdateOpening_WritesAdjustLog(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 10000)

	if _, err := s.UpdateOpeningBalance(store.UpdateOpeningInput{
		AccountID:  acc.ID,
		NewBalance: 25000,
		Reason:     "银行 App 核对后修正",
	}); err != nil {
		t.Fatalf("修正期初失败: %v", err)
	}

	logs, err := s.ListAdjustLogs(acc.ID)
	if err != nil {
		t.Fatalf("读取留痕失败: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("期望 1 条留痕，实际 %d", len(logs))
	}
	if logs[0].OldValue != 10000 || logs[0].NewValue != 25000 {
		t.Errorf("留痕值不对: old=%d new=%d", logs[0].OldValue, logs[0].NewValue)
	}
	if logs[0].Reason != "银行 App 核对后修正" {
		t.Errorf("留痕原因丢失: %q", logs[0].Reason)
	}

	got, err := s.GetAccount(acc.ID)
	if err != nil {
		t.Fatalf("读取账户失败: %v", err)
	}
	if got.OpeningBalance != 25000 {
		t.Errorf("期初未更新: %d", got.OpeningBalance)
	}
}

func TestUpdateOpening_NotFound(t *testing.T) {
	_, s := setup(t)
	if _, err := s.UpdateOpeningBalance(store.UpdateOpeningInput{AccountID: 999, NewBalance: 1}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("期望 ErrNotFound，实际 %v", err)
	}
}

func TestSetActive(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	if err := s.SetActive(acc.ID, false); err != nil {
		t.Fatalf("停用失败: %v", err)
	}
	got, err := s.GetAccount(acc.ID)
	if err != nil {
		t.Fatalf("读取账户失败: %v", err)
	}
	if got.IsActive {
		t.Error("账户应已停用")
	}

	if err := s.SetActive(acc.ID, true); err != nil {
		t.Fatalf("启用失败: %v", err)
	}
	got, _ = s.GetAccount(acc.ID)
	if !got.IsActive {
		t.Error("账户应已启用")
	}

	if err := s.SetActive(999, false); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("期望 ErrNotFound，实际 %v", err)
	}
}

func TestUpdateAccount_Fields(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 10000)

	name := "招商银行（0645）"
	desc := "工资卡"
	typ := store.AccountCreditCard
	got, err := s.UpdateAccount(acc.ID, store.UpdateAccountInput{
		Name: &name, Type: &typ, Description: &desc,
	})
	if err != nil {
		t.Fatalf("更新账户失败: %v", err)
	}
	if got.Name != name || got.Type != typ || got.Description != desc {
		t.Errorf("字段未更新: %+v", got)
	}

	// 只改描述，其他字段保持不变
	desc2 := "备用金卡"
	got, err = s.UpdateAccount(acc.ID, store.UpdateAccountInput{Description: &desc2})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if got.Name != name || got.Type != typ || got.Description != desc2 {
		t.Errorf("部分更新影响了其他字段: %+v", got)
	}
}

func TestUpdateAccount_Validation(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	empty := "   "
	if _, err := s.UpdateAccount(acc.ID, store.UpdateAccountInput{Name: &empty}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("空名称应被拒绝，实际 %v", err)
	}
	bad := store.AccountType("bitcoin")
	if _, err := s.UpdateAccount(acc.ID, store.UpdateAccountInput{Type: &bad}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("未知类型应被拒绝，实际 %v", err)
	}
	name := "x"
	if _, err := s.UpdateAccount(999, store.UpdateAccountInput{Name: &name}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的账户应返回 ErrNotFound，实际 %v", err)
	}
}
