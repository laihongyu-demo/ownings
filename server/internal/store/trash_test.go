package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestTrash_SoftDeleteAndRestore(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	id := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		2350, "expense", "某商户", "")

	ids, err := s.SoftDeleteTransaction(id)
	if err != nil {
		t.Fatalf("移入回收站失败: %v", err)
	}
	if len(ids) != 1 {
		t.Errorf("应删除 1 条，实际 %d", len(ids))
	}

	// 列表里看不到
	list, err := s.ListTransactions(store.TransactionFilter{})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("回收站中的交易不应出现在列表，实际 %d", len(list))
	}

	trash, err := s.ListTrash()
	if err != nil {
		t.Fatalf("读取回收站失败: %v", err)
	}
	if len(trash) != 1 {
		t.Fatalf("回收站应有 1 条，实际 %d", len(trash))
	}
	if trash[0].ID != id {
		t.Errorf("回收站记录 id 不对: %d", trash[0].ID)
	}

	// 重复删除被拒绝
	if _, err := s.SoftDeleteTransaction(id); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("重复删除应被拒绝，实际 %v", err)
	}

	// 恢复
	if _, err := s.RestoreTransaction(id); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	list, _ = s.ListTransactions(store.TransactionFilter{})
	if len(list) != 1 {
		t.Errorf("恢复后应有 1 条，实际 %d", len(list))
	}
	if _, err := s.RestoreTransaction(id); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("重复恢复应被拒绝，实际 %v", err)
	}
}

// 转账成对必须一起进回收站，否则两个账户余额各自失真。
func TestTrash_TransferPairHandledTogether(t *testing.T) {
	_, s := setup(t)
	from := mustCreateAccount(t, s, store.AccountDebit, 100000)
	to := mustCreateAccount(t, s, store.AccountPlatform, 0)

	f, tt, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: from.ID, ToAccountID: to.ID, Amount: 30000,
		OccurDate: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	ids, err := s.SoftDeleteTransaction(f.ID)
	if err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("转账应同时删除 2 条，实际 %d", len(ids))
	}

	// 两边余额都应回到原状（转入账户不再有 300）
	balFrom, _ := s.CurrentBalance(from.ID)
	balTo, _ := s.CurrentBalance(to.ID)
	if balFrom != 100000 {
		t.Errorf("转出账户余额 = %d，期望 100000", balFrom)
	}
	if balTo != 0 {
		t.Errorf("转入账户余额 = %d，期望 0", balTo)
	}

	// 恢复也成对
	restored, err := s.RestoreTransaction(tt.ID)
	if err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	if len(restored) != 2 {
		t.Errorf("转账应同时恢复 2 条，实际 %d", len(restored))
	}
	balTo, _ = s.CurrentBalance(to.ID)
	if balTo != 30000 {
		t.Errorf("恢复后转入账户余额 = %d，期望 30000", balTo)
	}
}

func TestTrash_PurgeExpired(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	fresh := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), 100, "expense", "新", "")
	old := insertNamedTx(t, d, acc.ID, time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), 200, "expense", "旧", "")

	if _, err := s.SoftDeleteTransaction(fresh); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := s.SoftDeleteTransaction(old); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	// 把「旧」那条的删除时间改到 40 天前，超过默认 30 天保留期
	past := time.Now().UTC().AddDate(0, 0, -40).Format(time.RFC3339)
	if _, err := d.Exec(`UPDATE "transaction" SET deleted_at = ? WHERE id = ?`, past, old); err != nil {
		t.Fatalf("构造过期数据失败: %v", err)
	}

	n, err := s.PurgeTrash()
	if err != nil {
		t.Fatalf("清理失败: %v", err)
	}
	if n != 1 {
		t.Errorf("应清除 1 条，实际 %d", n)
	}
	trash, _ := s.ListTrash()
	if len(trash) != 1 || trash[0].ID != fresh {
		t.Errorf("剩余回收站内容不对: %+v", trash)
	}
}

func TestTrash_PurgeSingle(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	id := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), 100, "expense", "x", "")

	// 不在回收站的不能彻底删除
	if err := s.PurgeExpiredTransaction(id); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("未删除的交易不应允许彻底删除，实际 %v", err)
	}
	if _, err := s.SoftDeleteTransaction(id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if err := s.PurgeExpiredTransaction(id); err != nil {
		t.Fatalf("彻底删除失败: %v", err)
	}
	if _, err := s.GetTransaction(id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("彻底删除后应查不到，实际 %v", err)
	}
}

func TestTrash_RetentionConfigurable(t *testing.T) {
	_, s := setup(t)

	days, err := s.TrashRetentionDays()
	if err != nil {
		t.Fatalf("读取保留天数失败: %v", err)
	}
	if days != 30 {
		t.Errorf("默认保留天数 = %d，期望 30", days)
	}

	if err := s.SetTrashRetentionDays(7); err != nil {
		t.Fatalf("设置失败: %v", err)
	}
	days, _ = s.TrashRetentionDays()
	if days != 7 {
		t.Errorf("修改后 = %d，期望 7", days)
	}

	for _, bad := range []int{0, -1, 5000} {
		if err := s.SetTrashRetentionDays(bad); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("非法天数 %d 应被拒绝，实际 %v", bad, err)
		}
	}
}

// 回收站里的交易不计入余额与统计。
func TestTrash_ExcludedFromBalanceAndStats(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 10000)
	day := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	id := insertNamedTx(t, d, acc.ID, day, 3000, "expense", "x", "")

	balBefore, _ := s.CurrentBalance(acc.ID)
	if balBefore != 7000 {
		t.Fatalf("删除前余额 = %d，期望 7000", balBefore)
	}

	if _, err := s.SoftDeleteTransaction(id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	balAfter, _ := s.CurrentBalance(acc.ID)
	if balAfter != 10000 {
		t.Errorf("删除后余额 = %d，期望回到 10000", balAfter)
	}

	sum, _ := s.StatsSummary(day.Add(-24*time.Hour), day.Add(24*time.Hour), nil)
	if sum.Expense != 0 {
		t.Errorf("回收站中的交易不应计入统计，实际支出 %d", sum.Expense)
	}
}
