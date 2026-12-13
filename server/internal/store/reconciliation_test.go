package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestReconcile_Matched(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 100000) // 1000.00

	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	insertNamedTx(t, d, acc.ID, day, 20000, "expense", "超市", "")

	// 系统余额 = 1000 - 200 = 800
	res, err := s.Reconcile(store.ReconcileInput{
		AccountID:       acc.ID,
		ExternalBalance: 80000,
		AsOfDate:        day,
		Note:            "银行 App 显示 800.00",
	})
	if err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if res.Record.Status != store.ReconMatched {
		t.Errorf("状态应为 matched，实际 %s", res.Record.Status)
	}
	if res.Record.Difference != 0 {
		t.Errorf("差额应为 0，实际 %d", res.Record.Difference)
	}
	if res.Record.SystemBalance != 80000 {
		t.Errorf("系统余额 = %d，期望 80000", res.Record.SystemBalance)
	}
	if len(res.RecentTx) != 0 {
		t.Errorf("对平时不应返回排查流水，实际 %d 条", len(res.RecentTx))
	}
}

func TestReconcile_MismatchReturnsRecentTransactions(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 100000)

	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	insertNamedTx(t, d, acc.ID, day, 20000, "expense", "超市", "")
	// 一笔在 30 天窗口之外，不应出现在排查清单里
	insertNamedTx(t, d, acc.ID, day.Add(-60*24*time.Hour), 5000, "expense", "旧账", "")

	res, err := s.Reconcile(store.ReconcileInput{
		AccountID:       acc.ID,
		ExternalBalance: 70000, // 系统 750.00，外部 700.00，差 -50
		AsOfDate:        day,
	})
	if err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if res.Record.Status != store.ReconMismatch {
		t.Fatalf("状态应为 mismatch，实际 %s", res.Record.Status)
	}
	if res.Record.Difference != -5000 {
		t.Errorf("差额 = %d，期望 -5000", res.Record.Difference)
	}
	if len(res.RecentTx) != 1 {
		t.Errorf("排查清单应只含 30 天内的 1 条，实际 %d 条", len(res.RecentTx))
	}
}

func TestAdjustToReconcile_AlignsBalanceAndLogs(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCreditCard, -50000) // 欠款 500

	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	res, err := s.Reconcile(store.ReconcileInput{
		AccountID:       acc.ID,
		ExternalBalance: -60000, // 银行显示欠 600，系统算 500，差 -100
		AsOfDate:        day,
	})
	if err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if res.Record.Difference != -10000 {
		t.Fatalf("差额 = %d，期望 -10000", res.Record.Difference)
	}

	updated, err := s.AdjustToReconcile(res.Record.ID, "核对后确认少记了 100 元")
	if err != nil {
		t.Fatalf("修正失败: %v", err)
	}
	// 期初由 -500 调整为 -600
	if updated.OpeningBalance != -60000 {
		t.Errorf("期初 = %d，期望 -60000", updated.OpeningBalance)
	}

	// 修正后系统余额应与外部一致
	bal, err := s.BalanceAsOf(acc.ID, day)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if bal != -60000 {
		t.Errorf("修正后余额 = %d，期望 -60000", bal)
	}

	// 留痕：记录的是余额变化（系统值 → 外部值）
	logs, err := s.ListAdjustLogs(acc.ID)
	if err != nil {
		t.Fatalf("读取留痕失败: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("应有 1 条留痕，实际 %d", len(logs))
	}
	if logs[0].OldValue != -50000 || logs[0].NewValue != -60000 {
		t.Errorf("留痕值不对: old=%d new=%d", logs[0].OldValue, logs[0].NewValue)
	}

	// 已修正的不能再修
	if _, err := s.AdjustToReconcile(res.Record.ID, "再来一次"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("重复修正应被拒绝，实际 %v", err)
	}
}

func TestAdjustToReconcile_RejectsMatched(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 10000)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	res, err := s.Reconcile(store.ReconcileInput{
		AccountID: acc.ID, ExternalBalance: 10000, AsOfDate: day,
	})
	if err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if _, err := s.AdjustToReconcile(res.Record.ID, ""); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("无差额的对账不应允许修正，实际 %v", err)
	}
}

func TestReconcile_Validation(t *testing.T) {
	_, s := setup(t)
	if _, err := s.Reconcile(store.ReconcileInput{AccountID: 0, AsOfDate: time.Now()}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("缺账户应被拒绝，实际 %v", err)
	}
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	if _, err := s.Reconcile(store.ReconcileInput{AccountID: acc.ID}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("缺日期应被拒绝，实际 %v", err)
	}
	if _, err := s.Reconcile(store.ReconcileInput{AccountID: 999, AsOfDate: time.Now()}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的账户应返回 ErrNotFound，实际 %v", err)
	}
}

func TestListReconciliations(t *testing.T) {
	_, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountDebit, 10000)
	b := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	if _, err := s.Reconcile(store.ReconcileInput{AccountID: a.ID, ExternalBalance: 10000, AsOfDate: day}); err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if _, err := s.Reconcile(store.ReconcileInput{AccountID: b.ID, ExternalBalance: 0, AsOfDate: day}); err != nil {
		t.Fatalf("对账失败: %v", err)
	}

	all, err := s.ListReconciliations(nil)
	if err != nil {
		t.Fatalf("列出历史失败: %v", err)
	}
	if len(all) != 2 {
		t.Errorf("应有 2 条对账记录，实际 %d", len(all))
	}
	if all[0].AccountID != b.ID {
		t.Errorf("应按时间倒序，首条账户 = %d，期望 %d", all[0].AccountID, b.ID)
	}

	only, err := s.ListReconciliations(&a.ID)
	if err != nil {
		t.Fatalf("按账户筛选失败: %v", err)
	}
	if len(only) != 1 || only[0].AccountID != a.ID {
		t.Errorf("按账户筛选结果不对: %+v", only)
	}
}

// 对账用的是「某日余额」，不是「当前余额」。
func TestReconcile_UsesAsOfDateBalance(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 100000)

	early := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	late := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	insertNamedTx(t, d, acc.ID, early, 20000, "expense", "月初", "")
	insertNamedTx(t, d, acc.ID, late, 30000, "expense", "月末", "")

	// 对 12-05 的余额：只算月初那笔 → 800.00
	res, err := s.Reconcile(store.ReconcileInput{
		AccountID:       acc.ID,
		ExternalBalance: 80000,
		AsOfDate:        time.Date(2026, 12, 5, 23, 59, 59, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if res.Record.SystemBalance != 80000 {
		t.Errorf("12-05 系统余额 = %d，期望 80000", res.Record.SystemBalance)
	}
	if res.Record.Status != store.ReconMatched {
		t.Errorf("应为对平，实际 %s", res.Record.Status)
	}
}
