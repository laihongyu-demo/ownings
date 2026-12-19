package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestAccountGroup_CRUD(t *testing.T) {
	_, s := setup(t)

	g, err := s.CreateAccountGroup("支付宝", "platform")
	if err != nil {
		t.Fatalf("建分组失败: %v", err)
	}
	if g.Name != "支付宝" || g.Kind != "platform" {
		t.Errorf("字段不符: %+v", g)
	}

	// 同名拒绝
	if _, err := s.CreateAccountGroup("支付宝", "platform"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同名分组应被拒绝，实际 %v", err)
	}
	// 非法类型
	if _, err := s.CreateAccountGroup("x", "weird"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("非法类型应被拒绝，实际 %v", err)
	}

	list, err := s.ListAccountGroups()
	if err != nil {
		t.Fatalf("列出分组失败: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("应有 1 个分组，实际 %d", len(list))
	}

	newName := "支付宝（主）"
	upd, err := s.UpdateAccountGroup(g.ID, &newName, nil)
	if err != nil {
		t.Fatalf("改分组失败: %v", err)
	}
	if upd.Name != newName || upd.Kind != "platform" {
		t.Errorf("字段未更新: %+v", upd)
	}

	if err := s.DeleteAccountGroup(g.ID); err != nil {
		t.Fatalf("删分组失败: %v", err)
	}
	if err := s.DeleteAccountGroup(g.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复删除应返回 ErrNotFound，实际 %v", err)
	}
}

func TestAccountGroup_AccountAssignment(t *testing.T) {
	_, s := setup(t)
	g, _ := s.CreateAccountGroup("招商银行", "bank")
	acc := mustCreateAccount(t, s, store.AccountDebit, 100000)

	if err := s.SetAccountGroup(acc.ID, &g.ID); err != nil {
		t.Fatalf("设置分组失败: %v", err)
	}
	got, err := s.GetAccount(acc.ID)
	if err != nil {
		t.Fatalf("读取账户失败: %v", err)
	}
	if got.GroupID == nil || *got.GroupID != g.ID {
		t.Errorf("分组未设置: %v", got.GroupID)
	}

	// 组内还有账户时不允许删组
	if err := s.DeleteAccountGroup(g.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("组内有账户时应拒绝删除，实际 %v", err)
	}

	// 移出分组后可删除
	if err := s.SetAccountGroup(acc.ID, nil); err != nil {
		t.Fatalf("移出分组失败: %v", err)
	}
	if err := s.DeleteAccountGroup(g.ID); err != nil {
		t.Errorf("移出后应可删除，实际 %v", err)
	}

	// 不存在的分组
	missing := int64(999)
	if err := s.SetAccountGroup(acc.ID, &missing); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("不存在的分组应被拒绝，实际 %v", err)
	}
}

// 账户创建时可直接指定分组；编辑时可改/清除分组。
func TestAccountGroup_ThroughAccountAPI(t *testing.T) {
	_, s := setup(t)
	g, _ := s.CreateAccountGroup("支付宝", "platform")

	acc, err := s.CreateAccount(store.CreateAccountInput{
		Name: "支付宝余额", Type: store.AccountPlatform,
		OpeningDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), GroupID: &g.ID,
	})
	if err != nil {
		t.Fatalf("建账户失败: %v", err)
	}
	if acc.GroupID == nil || *acc.GroupID != g.ID {
		t.Errorf("建账户时分组未生效: %v", acc.GroupID)
	}

	// 清除分组
	got, err := s.UpdateAccount(acc.ID, store.UpdateAccountInput{ClearGroup: true})
	if err != nil {
		t.Fatalf("清除分组失败: %v", err)
	}
	if got.GroupID != nil {
		t.Errorf("分组应已清除，实际 %v", *got.GroupID)
	}
}
