package store_test

import (
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestListTransactions_Search(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	insertNamedTx(t, d, acc.ID, day, 1000, "expense", "肯德基", "")
	insertNamedTx(t, d, acc.ID, day, 2000, "expense", "地铁", "")
	// 带备注与自定义名称的行也应当被搜到
	id := insertNamedTx(t, d, acc.ID, day, 3000, "expense", "便利店", "")
	memo := "公司团建"
	name := "快乐水"
	if _, err := s.UpdateTransaction(id, store.UpdateTransactionInput{Memo: &memo, DisplayName: &name}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}

	cases := []struct {
		q      string
		expect int
	}{
		{"肯德基", 1},
		{"地铁", 1},
		{"团建", 1},
		{"快乐水", 1},
		{"不存在的词", 0},
	}
	for _, c := range cases {
		got, err := s.ListTransactions(store.TransactionFilter{Q: c.q, Limit: 50})
		if err != nil {
			t.Fatalf("搜索 %q 失败: %v", c.q, err)
		}
		if len(got) != c.expect {
			t.Errorf("搜索 %q 命中 %d 条，期望 %d", c.q, len(got), c.expect)
		}
	}
}

func TestBatchDelete_Restore(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	a := insertNamedTx(t, d, acc.ID, day, 1000, "expense", "a", "")
	b := insertNamedTx(t, d, acc.ID, day, 2000, "expense", "b", "")

	ids, err := s.SoftDeleteTransactions([]int64{a, b})
	if err != nil {
		t.Fatalf("批量删除失败: %v", err)
	}
	if len(ids) != 2 {
		t.Errorf("应返回 2 个 id，实际 %d", len(ids))
	}
	visible, err := s.ListTransactions(store.TransactionFilter{})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(visible) != 0 {
		t.Errorf("删除后应无可见流水，实际 %d", len(visible))
	}

	ids, err = s.RestoreTransactions([]int64{a, b})
	if err != nil {
		t.Fatalf("批量恢复失败: %v", err)
	}
	if len(ids) != 2 {
		t.Errorf("应恢复 2 条，实际 %d", len(ids))
	}
	visible, _ = s.ListTransactions(store.TransactionFilter{})
	if len(visible) != 2 {
		t.Errorf("恢复后应有 2 条可见流水，实际 %d", len(visible))
	}

	// 再次恢复应报错（都不在回收站）
	if _, err := s.RestoreTransactions([]int64{a}); err == nil {
		t.Error("对不在回收站的交易恢复应报错")
	}
}

func TestBatchDelete_TransferPairTogether(t *testing.T) {
	_, s := setup(t)
	from := mustCreateAccount(t, s, store.AccountCash, 10000)
	to := mustCreateAccount(t, s, store.AccountDebit, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	outID, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: from.ID, ToAccountID: to.ID, Amount: 5000, OccurDate: day,
	})
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	// 只删转账的一边，对手方也要一起进回收站
	ids, err := s.SoftDeleteTransactions([]int64{outID.ID})
	if err != nil {
		t.Fatalf("批量删除失败: %v", err)
	}
	if len(ids) != 2 {
		t.Errorf("应连带对手方共 2 条，实际 %d", len(ids))
	}
	visible, _ := s.ListTransactions(store.TransactionFilter{})
	if len(visible) != 0 {
		t.Errorf("转账两半都应不可见，实际剩 %d", len(visible))
	}
	// 恢复时也成对
	if _, err := s.RestoreTransactions([]int64{outID.ID}); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	visible, _ = s.ListTransactions(store.TransactionFilter{})
	if len(visible) != 2 {
		t.Errorf("恢复后应回来 2 条，实际 %d", len(visible))
	}
}

func TestBatchCategoryAndTags(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	a := insertNamedTx(t, d, acc.ID, day, 1000, "expense", "a", "")
	b := insertNamedTx(t, d, acc.ID, day, 2000, "expense", "b", "")
	cat, _ := s.CreateCategory("T_批量分类", nil, "expense")

	n, err := s.SetTransactionsCategory([]int64{a, b}, &cat.ID)
	if err != nil {
		t.Fatalf("批量改分类失败: %v", err)
	}
	if n != 2 {
		t.Errorf("应影响 2 条，实际 %d", n)
	}
	list, _ := s.ListTransactions(store.TransactionFilter{})
	for _, tx := range list {
		if tx.CategoryID == nil || *tx.CategoryID != cat.ID {
			t.Errorf("交易 %d 分类未更新", tx.ID)
		}
	}

	// 清空
	if _, err := s.SetTransactionsCategory([]int64{a}, nil); err != nil {
		t.Fatalf("清空分类失败: %v", err)
	}
	got, _ := s.GetTransaction(a)
	if got.CategoryID != nil {
		t.Error("分类应已清空")
	}

	// 标签 add / remove / replace
	tag1, _ := s.CreateTag("批量标签A")
	tag2, _ := s.CreateTag("批量标签B")

	if _, err := s.UpdateTransactionsTags([]int64{a, b}, []int64{tag1.ID}, store.TagModeAdd); err != nil {
		t.Fatalf("批量加标签失败: %v", err)
	}
	if _, err := s.UpdateTransactionsTags([]int64{a}, []int64{tag2.ID}, store.TagModeAdd); err != nil {
		t.Fatalf("批量加标签失败: %v", err)
	}
	m, _ := s.TagsForTransactions([]int64{a, b})
	if len(m[a]) != 2 || len(m[b]) != 1 {
		t.Errorf("标签数量不符: a=%d b=%d", len(m[a]), len(m[b]))
	}

	if _, err := s.UpdateTransactionsTags([]int64{a}, []int64{tag1.ID}, store.TagModeRemove); err != nil {
		t.Fatalf("批量删标签失败: %v", err)
	}
	m, _ = s.TagsForTransactions([]int64{a})
	if len(m[a]) != 1 || m[a][0].ID != tag2.ID {
		t.Errorf("删除标签后应只剩 tag2，实际 %+v", m[a])
	}

	if _, err := s.UpdateTransactionsTags([]int64{b}, []int64{tag2.ID}, store.TagModeReplace); err != nil {
		t.Fatalf("批量替换标签失败: %v", err)
	}
	m, _ = s.TagsForTransactions([]int64{b})
	if len(m[b]) != 1 || m[b][0].ID != tag2.ID {
		t.Errorf("替换后应只剩 tag2，实际 %+v", m[b])
	}
}
