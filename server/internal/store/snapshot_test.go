package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// 快照模式：余额 = 最近快照 + 快照日之后的流水净额；收益倒算正确。
func TestSnapshotMode_BalanceAndGain(t *testing.T) {
	d, s := setup(t)
	acc, err := s.CreateAccount(store.CreateAccountInput{
		Name: "余额宝", Type: store.AccountInvestment,
		OpeningBalance: 100000, // 1000 元
		OpeningDate:    time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		BalanceMode:    store.BalanceModeSnapshot,
	})
	if err != nil {
		t.Fatalf("建账户失败: %v", err)
	}

	// 10-05 转入 500 元（入账，业主裁决：基金只计入账）
	insertNamedTx(t, d, acc.ID, time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC), 50000, "income", "转入", "")

	// 10-10 更新结余为 1600 元：收益 = 1600 − 1000 − 500 = 100
	res, err := s.AddSnapshot(acc.ID, time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), 160000, "首次更新")
	if err != nil {
		t.Fatalf("记录快照失败: %v", err)
	}
	if res.Gain != 10000 {
		t.Errorf("收益应为 10000 分，实际 %d", res.Gain)
	}

	// 当前余额 = 快照值（快照日之后没有流水）
	bal, err := s.CurrentBalance(acc.ID)
	if err != nil {
		t.Fatalf("取余额失败: %v", err)
	}
	if bal != 160000 {
		t.Errorf("余额应为 160000，实际 %d", bal)
	}

	// 10-15 再转入 200 元 → 余额 = 快照 + 200 = 1800
	insertNamedTx(t, d, acc.ID, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC), 20000, "income", "再转入", "")
	bal, _ = s.CurrentBalance(acc.ID)
	if bal != 180000 {
		t.Errorf("快照后流水应叠加，实际 %d", bal)
	}

	// 10-20 再更新结余 1900：收益 = 1900 − 1600 − 200 = 100
	res, err = s.AddSnapshot(acc.ID, time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC), 190000, "第二次更新")
	if err != nil {
		t.Fatalf("记录第二次快照失败: %v", err)
	}
	if res.Gain != 10000 {
		t.Errorf("第二次收益应为 10000 分，实际 %d", res.Gain)
	}

	list, err := s.ListSnapshots(acc.ID)
	if err != nil {
		t.Fatalf("列出快照失败: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("应有 2 条快照，实际 %d", len(list))
	}
	if list[0].SnapshotDate.Format("2006-01-02") != "2026-10-10" {
		t.Errorf("快照应按日期升序，实际首条 %s", list[0].SnapshotDate.Format("2006-01-02"))
	}
}

func TestSnapshotMode_RejectsLedgerAccount(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	if _, err := s.AddSnapshot(acc.ID, time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), 1000, ""); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("ledger 账户不应记录快照，实际 %v", err)
	}
	_ = d
}

// 同日更新应覆盖而不是新增一条。
func TestSnapshotMode_SameDayOverwrites(t *testing.T) {
	_, s := setup(t)
	acc, err := s.CreateAccount(store.CreateAccountInput{
		Name: "基金", Type: store.AccountInvestment, OpeningBalance: 1000,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		BalanceMode: store.BalanceModeSnapshot,
	})
	if err != nil {
		t.Fatalf("建账户失败: %v", err)
	}
	day := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	if _, err := s.AddSnapshot(acc.ID, day, 2000, "第一次"); err != nil {
		t.Fatalf("快照失败: %v", err)
	}
	if _, err := s.AddSnapshot(acc.ID, day, 2500, "更正"); err != nil {
		t.Fatalf("覆盖快照失败: %v", err)
	}
	list, _ := s.ListSnapshots(acc.ID)
	if len(list) != 1 {
		t.Errorf("同日应覆盖为 1 条，实际 %d", len(list))
	}
	if list[0].Balance != 2500 {
		t.Errorf("余额应为 2500，实际 %d", list[0].Balance)
	}
}

// 模式切换：ledger 改 snapshot 后余额改以快照为准。
func TestSnapshotMode_SwitchMode(t *testing.T) {
	d, s := setup(t)
	acc, err := s.CreateAccount(store.CreateAccountInput{
		Name: "基金", Type: store.AccountInvestment, OpeningBalance: 100000,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("建账户失败: %v", err)
	}
	insertNamedTx(t, d, acc.ID, time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC), 50000, "income", "转入", "")

	bal, _ := s.CurrentBalance(acc.ID)
	if bal != 150000 {
		t.Fatalf("ledger 模式余额应为 150000，实际 %d", bal)
	}

	mode := store.BalanceModeSnapshot
	if _, err := s.UpdateAccount(acc.ID, store.UpdateAccountInput{BalanceMode: &mode}); err != nil {
		t.Fatalf("切换模式失败: %v", err)
	}
	if _, err := s.AddSnapshot(acc.ID, time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), 160000, ""); err != nil {
		t.Fatalf("快照失败: %v", err)
	}
	bal, _ = s.CurrentBalance(acc.ID)
	if bal != 160000 {
		t.Errorf("snapshot 模式余额应为快照值 160000，实际 %d", bal)
	}
}
