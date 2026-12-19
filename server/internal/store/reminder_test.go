package store_test

import (
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestReminder_GenerateForCreditCard(t *testing.T) {
	_, s := setup(t)
	cc, err := s.CreateAccount(store.CreateAccountInput{
		Name: "招行信用卡", Type: store.AccountCreditCard,
		OpeningDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		DueDay:      ptrInt(15),
	})
	if err != nil {
		t.Fatalf("建信用卡失败: %v", err)
	}
	// 非信用卡不生成
	if _, err := s.CreateAccount(store.CreateAccountInput{
		Name: "储蓄卡", Type: store.AccountDebit,
		OpeningDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		DueDay:      ptrInt(15),
	}); err != nil {
		t.Fatalf("建储蓄卡失败: %v", err)
	}

	// 12-10 距 12-15 还有 5 天，默认提前 7 天 → 生成
	n, err := s.GenerateRepaymentReminders(time.Date(2026, 12, 10, 9, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if n != 1 {
		t.Errorf("应生成 1 条提醒，实际 %d", n)
	}

	// 再扫一次不应重复
	n, err = s.GenerateRepaymentReminders(time.Date(2026, 12, 10, 9, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if n != 0 {
		t.Errorf("重复扫描不应新增，实际 %d", n)
	}

	list, err := s.ListReminders("pending")
	if err != nil {
		t.Fatalf("列提醒失败: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("应有 1 条待处理提醒，实际 %d", len(list))
	}
	if list[0].Type != "repayment" || list[0].RefID != cc.ID {
		t.Errorf("提醒字段不符: %+v", list[0])
	}
	if list[0].TriggerDate.Format("2006-01-02") != "2026-12-15" {
		t.Errorf("触发日应为还款日，实际 %s", list[0].TriggerDate.Format("2006-01-02"))
	}

	// 距还款日 20 天，超出默认 7 天 → 不生成
	n, _ = s.GenerateRepaymentReminders(time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local))
	if n != 0 {
		t.Errorf("超出提前天数不应生成，实际 %d", n)
	}

	// 改提前天数后就会生成
	if err := s.SetRepaymentRemindDays(30); err != nil {
		t.Fatalf("改配置失败: %v", err)
	}
	// 用另一个还款日（20 日）验证：11-25 距 12-20 有 25 天，默认 7 天不生成，
	// 改到 30 天后才生成。
	if _, err := s.CreateAccount(store.CreateAccountInput{
		Name: "第二张信用卡", Type: store.AccountCreditCard,
		OpeningDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		DueDay:      ptrInt(20),
	}); err != nil {
		t.Fatalf("建第二张信用卡失败: %v", err)
	}
	n, _ = s.GenerateRepaymentReminders(time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local))
	if n != 1 {
		t.Errorf("提前 30 天时应生成，实际 %d", n)
	}

	// 状态流转
	if err := s.SetReminderStatus(list[0].ID, "done"); err != nil {
		t.Fatalf("标记完成失败: %v", err)
	}
	pending, _ := s.ListReminders("pending")
	if len(pending) != 1 {
		t.Errorf("原提醒应不再是 pending；应剩第二张卡那条，实际 %d", len(pending))
	}
	done, _ := s.ListReminders("done")
	if len(done) != 1 {
		t.Errorf("应有 1 条 done，实际 %d", len(done))
	}
}

func ptrInt(v int) *int { return &v }
