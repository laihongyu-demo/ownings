package store_test

import (
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/adapter"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestRouteGroupRecords(t *testing.T) {
	_, s := setup(t)
	g, _ := s.CreateAccountGroup("支付宝", "platform")
	balance, _ := s.CreateAccount(store.CreateAccountInput{
		Name: "支付宝余额", Type: store.AccountPlatform,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	})
	yuebao, _ := s.CreateAccount(store.CreateAccountInput{
		Name: "余额宝", Type: store.AccountInvestment,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	})
	huabei, _ := s.CreateAccount(store.CreateAccountInput{
		Name: "花呗", Type: store.AccountCreditCard,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	})

	if err := s.SetGroupDefaultAccount(g.ID, &balance.ID); err != nil {
		t.Fatalf("设置默认账户失败: %v", err)
	}
	if _, err := s.CreateAccountMapRule(g.ID, yuebao.ID, "余额宝", 10); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}
	if _, err := s.CreateAccountMapRule(g.ID, huabei.ID, "花呗", 5); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}

	records := []adapter.Record{
		{Merchant: "某", RawDescription: "余额宝-转入", AmountCents: 100, Direction: "neutral"},
		{Merchant: "某", RawDescription: "花呗主动还款", AmountCents: 100, Direction: "expense"},
		{Merchant: "黄陂区顺航便利店", RawDescription: "", AmountCents: 100, Direction: "expense"},
	}
	targets, err := s.RouteGroupRecords(g.ID, records)
	if err != nil {
		t.Fatalf("分流失败: %v", err)
	}
	if len(targets) != 3 {
		t.Fatalf("应返回 3 个目标账户，实际 %d", len(targets))
	}
	if targets[0] != yuebao.ID {
		t.Errorf("余额宝记录应落到余额宝，实际 %d", targets[0])
	}
	if targets[1] != huabei.ID {
		t.Errorf("花呗记录应落到花呗，实际 %d", targets[1])
	}
	if targets[2] != balance.ID {
		t.Errorf("未命中记录应落到默认账户，实际 %d", targets[2])
	}
}

// 没有默认账户时拒绝按组导入（否则未命中记录无处可去）。
func TestRouteGroupRecords_RequiresDefault(t *testing.T) {
	_, s := setup(t)
	g, _ := s.CreateAccountGroup("支付宝", "platform")
	if _, err := s.CreateAccount(store.CreateAccountInput{
		Name: "支付宝余额", Type: store.AccountPlatform,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	}); err != nil {
		t.Fatalf("建账户失败: %v", err)
	}
	if _, err := s.RouteGroupRecords(g.ID, []adapter.Record{{AmountCents: 1}}); err == nil {
		t.Error("未设默认账户时应报错")
	}
}

// 规则目标账户必须在组内；别人组里的账户不能作为分流目标。
func TestRouteGroupRecords_RejectsForeignAccount(t *testing.T) {
	_, s := setup(t)
	g, _ := s.CreateAccountGroup("支付宝", "platform")
	g2, _ := s.CreateAccountGroup("银行", "bank")
	if err := s.SetGroupDefaultAccount(g.ID, nil); err != nil {
		t.Fatalf("清除默认账户失败: %v", err)
	}
	_ = g2
	other, err := s.CreateAccount(store.CreateAccountInput{
		Name: "他组账户", Type: store.AccountDebit,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g2.ID,
	})
	if err != nil {
		t.Fatalf("建账户失败: %v", err)
	}
	if _, err := s.CreateAccountMapRule(g.ID, other.ID, "x", 1); err == nil {
		t.Error("目标账户不在组内时应报错")
	}
}

// 按组分流提交：每条记录落到各自的账户。
func TestCommitImportRouted_SplitsAccounts(t *testing.T) {
	_, s := setup(t)
	g, _ := s.CreateAccountGroup("支付宝", "platform")
	balance, _ := s.CreateAccount(store.CreateAccountInput{
		Name: "支付宝余额", Type: store.AccountPlatform,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	})
	yuebao, _ := s.CreateAccount(store.CreateAccountInput{
		Name: "余额宝", Type: store.AccountInvestment,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	})
	if err := s.SetGroupDefaultAccount(g.ID, &balance.ID); err != nil {
		t.Fatalf("设置默认账户失败: %v", err)
	}
	if _, err := s.CreateAccountMapRule(g.ID, yuebao.ID, "余额宝", 10); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}

	records := []adapter.Record{
		{OccurDate: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC), AmountCents: 1000,
			Direction: "neutral", Merchant: "余额宝", RawDescription: "余额宝-转入", ExternalID: "ali:1"},
		{OccurDate: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC), AmountCents: 500,
			Direction: "expense", Merchant: "便利店", ExternalID: "ali:2"},
	}
	targets, err := s.RouteGroupRecords(g.ID, records)
	if err != nil {
		t.Fatalf("分流失败: %v", err)
	}
	if _, err := s.CommitImportRouted("alipay/csv", "hash-routed", targets, records); err != nil {
		t.Fatalf("按组分流导入失败: %v", err)
	}

	list, err := s.ListTransactions(store.TransactionFilter{Limit: 50})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应导入 2 条，实际 %d", len(list))
	}
	for _, tx := range list {
		switch {
		case tx.RawDescription == "余额宝-转入":
			if tx.AccountID != yuebao.ID {
				t.Errorf("余额宝记录应落到余额宝账户，实际 %d", tx.AccountID)
			}
		case tx.Merchant == "便利店":
			if tx.AccountID != balance.ID {
				t.Errorf("未命中记录应落到默认账户，实际 %d", tx.AccountID)
			}
		}
	}
}
