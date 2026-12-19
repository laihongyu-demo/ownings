package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestCategories_CRUD(t *testing.T) {
	_, s := setup(t)

	parent, err := s.CreateCategory("T_餐饮", nil, "expense")
	if err != nil {
		t.Fatalf("新建分类失败: %v", err)
	}
	child, err := s.CreateCategory("T_外卖", &parent.ID, "expense")
	if err != nil {
		t.Fatalf("新建子分类失败: %v", err)
	}
	if child.ParentID == nil || *child.ParentID != parent.ID {
		t.Errorf("子分类 parent_id 不对: %v", child.ParentID)
	}

	list, err := s.ListCategories()
	if err != nil {
		t.Fatalf("列出分类失败: %v", err)
	}
	// 迁移会预置一套通用类目，这里只断言自己新建的两个都在
	found := map[int64]bool{}
	for _, c := range list {
		found[c.ID] = true
	}
	if !found[parent.ID] || !found[child.ID] {
		t.Errorf("新建的分类未出现在列表中（共 %d 条）", len(list))
	}

	if err := s.DeleteCategory(child.ID); err != nil {
		t.Fatalf("删除分类失败: %v", err)
	}
	if err := s.DeleteCategory(child.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复删除应返回 ErrNotFound，实际 %v", err)
	}
}

func TestCategories_Validation(t *testing.T) {
	_, s := setup(t)

	if _, err := s.CreateCategory("  ", nil, "expense"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("空名称应被拒绝，实际 %v", err)
	}
	missing := int64(999)
	if _, err := s.CreateCategory("x", &missing, "expense"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("不存在的父级应被拒绝，实际 %v", err)
	}
	// 同级重名
	if _, err := s.CreateCategory("T_餐饮", nil, "expense"); err != nil {
		t.Fatalf("首次创建失败: %v", err)
	}
	if _, err := s.CreateCategory("T_餐饮", nil, "expense"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同级重名应被拒绝，实际 %v", err)
	}
}

// 仍有交易引用的分类不允许删除，避免产生悬空引用。
func TestCategories_CannotDeleteWhenInUse(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	cat, err := s.CreateCategory("T_餐饮", nil, "expense")
	if err != nil {
		t.Fatalf("新建分类失败: %v", err)
	}
	txID := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		1000, "expense", "某餐厅", "")
	if _, err := d.Exec(`UPDATE "transaction" SET category_id = ? WHERE id = ?`, cat.ID, txID); err != nil {
		t.Fatalf("设置分类失败: %v", err)
	}

	if err := s.DeleteCategory(cat.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("有交易引用时应拒绝删除，实际 %v", err)
	}
}

func TestRules_MatchAndApply(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountPlatform, 0)

	food, _ := s.CreateCategory("T_餐饮", nil, "expense")
	transport, _ := s.CreateCategory("T_交通", nil, "expense")

	// 优先级更高的先匹配
	if _, err := s.CreateRule(store.CreateRuleInput{
		MatchType: store.RuleMerchantContains, MatchValue: "滴滴", CategoryID: transport.ID, Priority: 10,
	}); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}
	if _, err := s.CreateRule(store.CreateRuleInput{
		MatchType: store.RuleMerchantContains, MatchValue: "便利店", CategoryID: food.ID, Priority: 5,
	}); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}

	id1 := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), 2350, "expense", "滴滴出行", "")
	id2 := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), 500, "expense", "顺航便利店", "")
	id3 := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), 999, "expense", "某不明商户", "")

	n, err := s.ApplyRules()
	if err != nil {
		t.Fatalf("应用规则失败: %v", err)
	}
	if n != 2 {
		t.Errorf("应归类 2 笔，实际 %d", n)
	}

	chk := func(id, want int64) {
		tx, err := s.GetTransaction(id)
		if err != nil {
			t.Fatalf("读取交易失败: %v", err)
		}
		if tx.CategoryID == nil || *tx.CategoryID != want {
			t.Errorf("交易 %d 分类 = %v，期望 %d", id, tx.CategoryID, want)
		}
	}
	chk(id1, transport.ID)
	chk(id2, food.ID)

	// 未命中的保持未分类
	unknown, _ := s.GetTransaction(id3)
	if unknown.CategoryID != nil {
		t.Errorf("未命中规则不应被归类，实际 %v", *unknown.CategoryID)
	}

	// 再跑一次不应重复归类（已分类的不再处理）
	n2, err := s.ApplyRules()
	if err != nil {
		t.Fatalf("再次应用失败: %v", err)
	}
	if n2 != 0 {
		t.Errorf("重复应用应为 0，实际 %d", n2)
	}
}

func TestRules_AmountRangeAndAccount(t *testing.T) {
	d, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountDebit, 0)
	b := mustCreateAccount(t, s, store.AccountPlatform, 0)
	big, _ := s.CreateCategory("T_大额", nil, "expense")
	byAccount, _ := s.CreateCategory("T_微信", nil, "expense")

	if _, err := s.CreateRule(store.CreateRuleInput{
		MatchType: store.RuleAmountRange, MatchValue: "10000-", CategoryID: big.ID,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("非法区间应被拒绝，实际 %v", err)
	}
	if _, err := s.CreateRule(store.CreateRuleInput{
		MatchType: store.RuleAmountRange, MatchValue: "10000-50000", CategoryID: big.ID, Priority: 1,
	}); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}
	if _, err := s.CreateRule(store.CreateRuleInput{
		MatchType: store.RuleAccount, MatchValue: itoa(b.ID), CategoryID: byAccount.ID, Priority: 50,
	}); err != nil {
		t.Fatalf("建规则失败: %v", err)
	}

	small := insertNamedTx(t, d, a.ID, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), 500, "expense", "x", "")
	large := insertNamedTx(t, d, a.ID, time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), 20000, "expense", "y", "")
	wechatTx := insertNamedTx(t, d, b.ID, time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), 500, "expense", "z", "")

	if _, err := s.ApplyRules(); err != nil {
		t.Fatalf("应用规则失败: %v", err)
	}

	chk := func(id, want int64) {
		tx, _ := s.GetTransaction(id)
		if tx.CategoryID == nil || *tx.CategoryID != want {
			t.Errorf("交易 %d 分类 = %v，期望 %d", id, tx.CategoryID, want)
		}
	}
	chk(large, big.ID)
	chk(wechatTx, byAccount.ID)
	smallTx, _ := s.GetTransaction(small)
	if smallTx.CategoryID != nil {
		t.Errorf("小额非微信交易不应被归类，实际 %v", *smallTx.CategoryID)
	}
}

// 手工归类 + 「记住规则」形成学习闭环。
func TestSetTransactionCategory_RemembersRule(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountPlatform, 0)
	food, _ := s.CreateCategory("T_餐饮", nil, "expense")

	txID := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), 2350, "expense", "肯德基宅急送", "")
	if err := s.SetTransactionCategory(txID, food.ID, "肯德基"); err != nil {
		t.Fatalf("手工归类失败: %v", err)
	}

	rules, err := s.ListRules()
	if err != nil {
		t.Fatalf("列出规则失败: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("应自动生成 1 条规则，实际 %d", len(rules))
	}
	if rules[0].MatchValue != "肯德基" || rules[0].CategoryID != food.ID {
		t.Errorf("规则内容不符: %+v", rules[0])
	}

	// 新来一笔同类交易应被规则命中
	newTx := insertNamedTx(t, d, acc.ID, time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), 3000, "expense", "肯德基宅急送", "")
	if _, err := s.ApplyRules(); err != nil {
		t.Fatalf("应用规则失败: %v", err)
	}
	got, _ := s.GetTransaction(newTx)
	if got.CategoryID == nil || *got.CategoryID != food.ID {
		t.Errorf("新交易应被规则归类，实际 %v", got.CategoryID)
	}
}

func TestStatsSummary_BreakdownAndFilters(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountPlatform, 0)
	food, _ := s.CreateCategory("T_餐饮", nil, "expense")

	day := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tx1 := insertNamedTx(t, d, acc.ID, day, 10000, "expense", "餐厅", "")
	insertNamedTx(t, d, acc.ID, day, 20000, "expense", "超市", "")
	insertNamedTx(t, d, acc.ID, day, 50000, "income", "工资", "")
	// 软删除、重复、转账都不计入
	del := insertNamedTx(t, d, acc.ID, day, 9999, "expense", "作废", "")
	if _, err := d.Exec(`UPDATE "transaction" SET deleted_at = ? WHERE id = ?`, day.Format(time.RFC3339), del); err != nil {
		t.Fatalf("软删失败: %v", err)
	}
	dup := insertNamedTx(t, d, acc.ID, day, 20000, "expense", "超市", "")
	if err := s.ApplyDedup(tx1+1, dup); err != nil {
		t.Fatalf("打标失败: %v", err)
	}
	_ = tx1

	if err := s.SetTransactionCategory(tx1, food.ID, ""); err != nil {
		t.Fatalf("归类失败: %v", err)
	}

	sum, err := s.StatsSummary(day.Add(-24*time.Hour), day.Add(24*time.Hour), nil)
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if sum.Income != 50000 {
		t.Errorf("收入 = %d，期望 50000", sum.Income)
	}
	// 20000 那笔被标了重复，只算一次 10000 + 20000
	if sum.Expense != 30000 {
		t.Errorf("支出 = %d，期望 30000（重复/软删不计）", sum.Expense)
	}

	var foodRow *store.CategoryBreakdown
	var uncategorized *store.CategoryBreakdown
	for i := range sum.ByCategory {
		switch sum.ByCategory[i].Name {
		case "T_餐饮":
			foodRow = &sum.ByCategory[i]
		case "未分类":
			uncategorized = &sum.ByCategory[i]
		}
	}
	if foodRow == nil || foodRow.Expense != 10000 {
		t.Errorf("T_餐饮 分类支出不符: %+v", foodRow)
	}
	// 未分类包含 收入 50000 与 支出 20000
	if uncategorized == nil || uncategorized.Income != 50000 || uncategorized.Expense != 20000 {
		t.Errorf("未分类汇总不符: %+v", uncategorized)
	}

	if len(sum.ByMonth) != 1 || sum.ByMonth[0].Month != "2026-12" {
		t.Errorf("月度汇总不符: %+v", sum.ByMonth)
	}
}

// 月份必须按本地时区归集：库里存 UTC，月初凌晨的交易不能落到上个月。
func TestStatsSummary_MonthUsesLocalTimezone(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	// 本地 2026-12-01 01:30（东八区）== UTC 2026-11-30 17:30
	local := time.Date(2026, 12, 1, 1, 30, 0, 0, time.Local)
	insertNamedTx(t, d, acc.ID, local, 1000, "expense", "夜宵", "")

	sum, err := s.StatsSummary(
		time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local),
		time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local), nil)
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if len(sum.ByMonth) != 1 || sum.ByMonth[0].Month != "2026-12" {
		t.Errorf("本地时区应为 2026-12，实际 %+v", sum.ByMonth)
	}
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// 子分类的交易要能归到顶层分类，供统计页按父级汇总与下钻。
func TestStatsSummary_CategoryAncestry(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	parent, err := s.CreateCategory("T_餐饮根", nil, "expense")
	if err != nil {
		t.Fatalf("建父分类失败: %v", err)
	}
	child, err := s.CreateCategory("T_外卖", &parent.ID, "expense")
	if err != nil {
		t.Fatalf("建子分类失败: %v", err)
	}

	day := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	txID := insertNamedTx(t, d, acc.ID, day, 3000, "expense", "某外卖", "")
	if err := s.SetTransactionCategory(txID, child.ID, ""); err != nil {
		t.Fatalf("归类失败: %v", err)
	}

	sum, err := s.StatsSummary(day.Add(-24*time.Hour), day.Add(24*time.Hour), nil)
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	var row *store.CategoryBreakdown
	for i := range sum.ByCategory {
		if sum.ByCategory[i].CategoryID != nil && *sum.ByCategory[i].CategoryID == child.ID {
			row = &sum.ByCategory[i]
		}
	}
	if row == nil {
		t.Fatal("统计结果里没有子分类")
	}
	if row.RootID == nil || *row.RootID != parent.ID {
		t.Errorf("RootID 应为父分类 %d，实际 %v", parent.ID, row.RootID)
	}
	if row.ParentID == nil || *row.ParentID != parent.ID {
		t.Errorf("ParentID 应为 %d，实际 %v", parent.ID, row.ParentID)
	}
}

func TestDeleteCategory_RejectsWithChildren(t *testing.T) {
	_, s := setup(t)
	parent, _ := s.CreateCategory("T_父", nil, "expense")
	if _, err := s.CreateCategory("T_子", &parent.ID, "expense"); err != nil {
		t.Fatalf("建子分类失败: %v", err)
	}
	if err := s.DeleteCategory(parent.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("有子分类时应拒绝删除，实际 %v", err)
	}
}
