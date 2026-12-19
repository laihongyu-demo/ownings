package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestTags_CreateIdempotent(t *testing.T) {
	_, s := setup(t)

	a, err := s.CreateTag("出差")
	if err != nil {
		t.Fatalf("建标签失败: %v", err)
	}
	b, err := s.CreateTag(" 出差 ") // 同名（含空白）应返回已存在的
	if err != nil {
		t.Fatalf("重复建标签失败: %v", err)
	}
	if a.ID != b.ID {
		t.Errorf("同名标签应返回同一条，实际 %d vs %d", a.ID, b.ID)
	}

	if _, err := s.CreateTag("   "); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("空标签名应被拒绝，实际 %v", err)
	}
	if _, err := s.CreateTag("这是一个非常非常非常非常非常非常长的标签名字超过二十个字"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("超长标签名应被拒绝，实际 %v", err)
	}

	list, err := s.ListTags()
	if err != nil {
		t.Fatalf("列出标签失败: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("应有 1 个标签，实际 %d", len(list))
	}
}

func TestSetTransactionTags_ReplaceAndFilter(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	tx1 := insertNamedTx(t, d, acc.ID, day, 1000, "expense", "a", "")
	tx2 := insertNamedTx(t, d, acc.ID, day, 2000, "expense", "b", "")

	tBusiness, _ := s.CreateTag("出差")
	tPromo, _ := s.CreateTag("促销")

	if err := s.SetTransactionTags(tx1, []int64{tBusiness.ID, tPromo.ID}); err != nil {
		t.Fatalf("设置标签失败: %v", err)
	}
	if err := s.SetTransactionTags(tx2, []int64{tPromo.ID}); err != nil {
		t.Fatalf("设置标签失败: %v", err)
	}

	m, err := s.TagsForTransactions([]int64{tx1, tx2})
	if err != nil {
		t.Fatalf("批量取标签失败: %v", err)
	}
	if len(m[tx1]) != 2 {
		t.Errorf("tx1 应有 2 个标签，实际 %d", len(m[tx1]))
	}
	if len(m[tx2]) != 1 {
		t.Errorf("tx2 应有 1 个标签，实际 %d", len(m[tx2]))
	}

	// 按标签筛选
	list, err := s.ListTransactions(store.TransactionFilter{TagID: &tBusiness.ID})
	if err != nil {
		t.Fatalf("按标签筛选失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != tx1 {
		t.Errorf("出差筛选应只命中 tx1，实际 %d 条", len(list))
	}

	// 整体替换：清空 tx1 的标签
	if err := s.SetTransactionTags(tx1, nil); err != nil {
		t.Fatalf("清空标签失败: %v", err)
	}
	m, _ = s.TagsForTransactions([]int64{tx1})
	if len(m[tx1]) != 0 {
		t.Errorf("tx1 标签应已清空，实际 %d", len(m[tx1]))
	}

	// 不存在的标签
	missing := int64(999)
	if err := s.SetTransactionTags(tx1, []int64{missing}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("不存在的标签应被拒绝，实际 %v", err)
	}
	// 不存在的交易
	if err := s.SetTransactionTags(999, []int64{tPromo.ID}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的交易应返回 ErrNotFound，实际 %v", err)
	}
}

func TestDeleteTag_ClearsLinks(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	tx := insertNamedTx(t, d, acc.ID, day, 1000, "expense", "a", "")

	tag, _ := s.CreateTag("临时")
	if err := s.SetTransactionTags(tx, []int64{tag.ID}); err != nil {
		t.Fatalf("设置标签失败: %v", err)
	}
	if err := s.DeleteTag(tag.ID); err != nil {
		t.Fatalf("删除标签失败: %v", err)
	}
	m, err := s.TagsForTransactions([]int64{tx})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(m[tx]) != 0 {
		t.Errorf("删除标签后关联应清除，实际 %d", len(m[tx]))
	}
	if err := s.DeleteTag(tag.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复删除应返回 ErrNotFound，实际 %v", err)
	}
}
