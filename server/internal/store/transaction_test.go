package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

var day = time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

func TestCreateTransaction_Success(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 10000)

	tx, err := s.CreateTransaction(store.CreateTransactionInput{
		AccountID:   acc.ID,
		Amount:      2350,
		Direction:   store.DirExpense,
		OccurDate:   day,
		Merchant:    "便利店",
		Memo:        "午饭",
		IsRecurring: true,
	})
	if err != nil {
		t.Fatalf("记账失败: %v", err)
	}
	if tx.Amount != 2350 || tx.Direction != store.DirExpense {
		t.Errorf("字段不符: %+v", tx)
	}
	if tx.Source != "manual" {
		t.Errorf("source 应为 manual，实际 %q", tx.Source)
	}
	if !tx.IsRecurring {
		t.Error("is_recurring 未写入")
	}
	if tx.IsTransfer() {
		t.Error("普通交易不应被标记为转账")
	}
}

func TestCreateTransaction_AmountMustBePositive(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	for _, amount := range []int64{0, -100} {
		_, err := s.CreateTransaction(store.CreateTransactionInput{
			AccountID: acc.ID, Amount: amount, Direction: store.DirExpense, OccurDate: day,
		})
		if !errors.Is(err, store.ErrInvalid) {
			t.Errorf("金额 %d 应被拒绝，实际 %v", amount, err)
		}
	}
}

func TestCreateTransaction_InvalidDirection(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	_, err := s.CreateTransaction(store.CreateTransactionInput{
		AccountID: acc.ID, Amount: 100, Direction: "transfer", OccurDate: day,
	})
	if !errors.Is(err, store.ErrInvalid) {
		t.Errorf("非法方向应被拒绝，实际 %v", err)
	}
}

func TestCreateTransaction_RejectsInactiveAccount(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	if err := s.SetActive(acc.ID, false); err != nil {
		t.Fatalf("停用失败: %v", err)
	}

	_, err := s.CreateTransaction(store.CreateTransactionInput{
		AccountID: acc.ID, Amount: 100, Direction: store.DirExpense, OccurDate: day,
	})
	if !errors.Is(err, store.ErrInvalid) {
		t.Errorf("停用账户应拒绝记账，实际 %v", err)
	}
}

func TestCreateTransaction_UnknownAccount(t *testing.T) {
	_, s := setup(t)
	_, err := s.CreateTransaction(store.CreateTransactionInput{
		AccountID: 999, Amount: 100, Direction: store.DirExpense, OccurDate: day,
	})
	if !errors.Is(err, store.ErrInvalid) {
		t.Errorf("不存在的账户应被拒绝，实际 %v", err)
	}
}

func TestCreateTransfer_CreatesPair(t *testing.T) {
	d, s := setup(t)
	from := mustCreateAccount(t, s, store.AccountDebit, 100000)
	to := mustCreateAccount(t, s, store.AccountPlatform, 0)

	// 需要一个 ID 不同的第二个账户：必须重建，因为 mustCreateAccount 名称相同但允许
	f, tt, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: from.ID,
		ToAccountID:   to.ID,
		Amount:        30000,
		OccurDate:     day,
		Memo:          "充值零钱",
	})
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	if f.Direction != store.DirExpense {
		t.Errorf("转出方向应为 expense，实际 %s", f.Direction)
	}
	if tt.Direction != store.DirIncome {
		t.Errorf("转入方向应为 income，实际 %s", tt.Direction)
	}
	if f.TransferPairID == nil || *f.TransferPairID != tt.ID {
		t.Errorf("转出的 transfer_pair_id 应指向转入记录")
	}
	if tt.TransferPairID == nil || *tt.TransferPairID != f.ID {
		t.Errorf("转入的 transfer_pair_id 应指向转出记录")
	}
	if !f.IsTransfer() || !tt.IsTransfer() {
		t.Error("两条记录都应为转账")
	}

	// 余额：转出账户减少，转入账户增加
	gotFrom, err := s.CurrentBalance(from.ID)
	if err != nil {
		t.Fatalf("计算余额失败: %v", err)
	}
	if gotFrom != 70000 {
		t.Errorf("转出账户余额 = %d，期望 70000", gotFrom)
	}
	gotTo, _ := s.CurrentBalance(to.ID)
	if gotTo != 30000 {
		t.Errorf("转入账户余额 = %d，期望 30000", gotTo)
	}

	// 两条记录都应能在列表中查到
	list, err := s.ListTransactions(store.TransactionFilter{})
	if err != nil {
		t.Fatalf("查询流水失败: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("期望 2 条流水，实际 %d", len(list))
	}
	_ = d
}

func TestCreateTransfer_RejectsSameAccount(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountDebit, 10000)

	_, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: acc.ID, ToAccountID: acc.ID, Amount: 100, OccurDate: day,
	})
	if !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同账户转账应被拒绝，实际 %v", err)
	}
}

func TestCreateTransfer_RejectsInactiveOrUnknown(t *testing.T) {
	_, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountDebit, 10000)
	b := mustCreateAccount(t, s, store.AccountPlatform, 0)
	if err := s.SetActive(b.ID, false); err != nil {
		t.Fatalf("停用失败: %v", err)
	}

	if _, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: a.ID, ToAccountID: b.ID, Amount: 100, OccurDate: day,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("含停用账户的转账应被拒绝，实际 %v", err)
	}

	if _, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: a.ID, ToAccountID: 999, Amount: 100, OccurDate: day,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("含不存在账户的转账应被拒绝，实际 %v", err)
	}
}

func TestCreateTransfer_NonPositiveAmount(t *testing.T) {
	_, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountDebit, 10000)
	b := mustCreateAccount(t, s, store.AccountPlatform, 0)

	if _, _, err := s.CreateTransfer(store.TransferInput{
		FromAccountID: a.ID, ToAccountID: b.ID, Amount: 0, OccurDate: day,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("零金额转账应被拒绝，实际 %v", err)
	}
}

func TestListTransactions_FiltersAndOrder(t *testing.T) {
	_, s := setup(t)
	a := mustCreateAccount(t, s, store.AccountDebit, 0)
	b := mustCreateAccount(t, s, store.AccountCash, 0)

	mk := func(acc int64, d time.Time, amount int64) {
		if _, err := s.CreateTransaction(store.CreateTransactionInput{
			AccountID: acc, Amount: amount, Direction: store.DirExpense, OccurDate: d,
		}); err != nil {
			t.Fatalf("记账失败: %v", err)
		}
	}
	mk(a.ID, time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC), 100)
	mk(a.ID, time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC), 200)
	mk(b.ID, time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC), 300)

	// 按账户过滤
	filter := store.TransactionFilter{AccountID: &a.ID}
	list, err := s.ListTransactions(filter)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("账户 a 应有 2 条，实际 %d", len(list))
	}
	// 倒序：10-03 在前
	if !list[0].OccurDate.After(list[1].OccurDate) {
		t.Error("应按发生时间倒序")
	}

	// 按日期区间过滤
	from := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	list2, err := s.ListTransactions(store.TransactionFilter{From: &from, To: &to})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list2) != 1 {
		t.Errorf("10-02 应有 1 条，实际 %d", len(list2))
	}
}

func TestTemplates_CRUD(t *testing.T) {
	_, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)

	tpl, err := s.CreateTemplate(store.CreateTemplateInput{
		Name: "房租", Amount: 250000, Direction: store.DirExpense, AccountID: &acc.ID, Memo: "每月",
	})
	if err != nil {
		t.Fatalf("新建模板失败: %v", err)
	}
	if tpl.Name != "房租" || tpl.Amount != 250000 {
		t.Errorf("模板字段不符: %+v", tpl)
	}

	list, err := s.ListTemplates()
	if err != nil {
		t.Fatalf("列出模板失败: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("期望 1 个模板，实际 %d", len(list))
	}

	if err := s.DeleteTemplate(tpl.ID); err != nil {
		t.Fatalf("删除模板失败: %v", err)
	}
	if err := s.DeleteTemplate(tpl.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复删除应返回 ErrNotFound，实际 %v", err)
	}
}

func TestTemplates_RejectNeutralAndNegative(t *testing.T) {
	_, s := setup(t)

	if _, err := s.CreateTemplate(store.CreateTemplateInput{
		Name: "x", Direction: store.DirNeutral,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("模板不允许 neutral 方向，实际 %v", err)
	}
	if _, err := s.CreateTemplate(store.CreateTemplateInput{
		Name: "x", Direction: store.DirExpense, Amount: -1,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("模板金额不能为负，实际 %v", err)
	}
	if _, err := s.CreateTemplate(store.CreateTemplateInput{
		Name: "  ", Direction: store.DirExpense,
	}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("模板名不能为空，实际 %v", err)
	}
}

func TestUpdateTransaction_DisplayNameAndCategory(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountPlatform, 0)
	food, err := s.CreateCategory("T_餐饮2", nil, "expense")
	if err != nil {
		t.Fatalf("建分类失败: %v", err)
	}
	id := insertNamedTx(t, d, acc.ID, day, 2350, "expense", "某便利店", "")

	// 导入的行没有商品名，用户给它起个名字
	name := "早饭"
	got, err := s.UpdateTransaction(id, store.UpdateTransactionInput{
		DisplayName: &name, CategoryID: &food.ID,
	})
	if err != nil {
		t.Fatalf("更新交易失败: %v", err)
	}
	if got.DisplayName != name {
		t.Errorf("自定义名称未生效: %q", got.DisplayName)
	}
	if got.CategoryID == nil || *got.CategoryID != food.ID {
		t.Errorf("分类未更新: %v", got.CategoryID)
	}

	// 归错了要能改
	other, _ := s.CreateCategory("T_餐饮3", nil, "expense")
	got, err = s.UpdateTransaction(id, store.UpdateTransactionInput{CategoryID: &other.ID})
	if err != nil {
		t.Fatalf("改分类失败: %v", err)
	}
	if got.CategoryID == nil || *got.CategoryID != other.ID {
		t.Errorf("分类未改成新值: %v", got.CategoryID)
	}

	// 清空分类
	got, err = s.UpdateTransaction(id, store.UpdateTransactionInput{ClearCategory: true})
	if err != nil {
		t.Fatalf("清空分类失败: %v", err)
	}
	if got.CategoryID != nil {
		t.Errorf("分类应已清空，实际 %v", *got.CategoryID)
	}
}

func TestUpdateTransaction_RejectsInvalid(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	id := insertNamedTx(t, d, acc.ID, day, 100, "expense", "x", "")
	missing := int64(999)
	if _, err := s.UpdateTransaction(id, store.UpdateTransactionInput{CategoryID: &missing}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("不存在的分类应被拒绝，实际 %v", err)
	}
	if _, err := s.UpdateTransaction(999, store.UpdateTransactionInput{}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的交易应返回 ErrNotFound，实际 %v", err)
	}
}

func TestCreateRefund_LinkedAndNetsOut(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountPlatform, 10000)
	food, _ := s.CreateCategory("T_退款餐饮", nil, "expense")

	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	txID := insertNamedTx(t, d, acc.ID, day, 10000, "expense", "淘宝闪购", "肯德基宅急送外卖订单")
	if err := s.SetTransactionCategory(txID, food.ID, ""); err != nil {
		t.Fatalf("归类失败: %v", err)
	}

	refund, err := s.CreateRefund(store.RefundInput{
		OriginalID: txID, Amount: 3000, OccurDate: day.Add(time.Hour), Memo: "部分退款",
	})
	if err != nil {
		t.Fatalf("登记退款失败: %v", err)
	}
	if refund.Direction != store.DirIncome {
		t.Errorf("退款应为收入方向，实际 %s", refund.Direction)
	}
	if refund.RefundOf == nil || *refund.RefundOf != txID {
		t.Errorf("refund_of 应指向原支出 %d，实际 %v", txID, refund.RefundOf)
	}
	if refund.AccountID != acc.ID {
		t.Errorf("退款应回到原账户，实际 %d", refund.AccountID)
	}
	// 退款单要带上原支出的描述，否则流水里看起来不是同一笔
	if refund.RawDescription != "肯德基宅急送外卖订单" {
		t.Errorf("退款应复制原支出的 raw_description，实际 %q", refund.RawDescription)
	}
	if refund.Merchant != "淘宝闪购" {
		t.Errorf("退款应复制商户名，实际 %q", refund.Merchant)
	}
	// 退款沿用原单分类（所有者反馈：退款后显示「未分类」）
	if refund.CategoryID == nil || *refund.CategoryID != food.ID {
		t.Errorf("退款应沿用原单分类 %d，实际 %v", food.ID, refund.CategoryID)
	}

	// 余额：退回 30 元
	bal, _ := s.CurrentBalance(acc.ID)
	if bal != 10000-10000+3000 {
		t.Errorf("余额 = %d，期望 %d", bal, 10000-10000+3000)
	}

	// 统计：支出按冲减（100 − 30 = 70），收入不计入退款
	sum, err := s.StatsSummary(day.Add(-time.Hour), day.Add(2*time.Hour), nil)
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if sum.Expense != 7000 {
		t.Errorf("净支出 = %d，期望 7000", sum.Expense)
	}
	if sum.Income != 0 {
		t.Errorf("收入不应包含退款，实际 %d", sum.Income)
	}
	if sum.GrossExpense != 10000 {
		t.Errorf("毛额应为 10000，实际 %d", sum.GrossExpense)
	}

	// 汇总口径一致
	io, err := s.SumForStatistics(nil, day.Add(-time.Hour), day.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("汇总失败: %v", err)
	}
	if io.Expense != 7000 || io.Income != 0 {
		t.Errorf("汇总 = %+v，期望支出 7000 收入 0", io)
	}
}

func TestCreateRefund_RejectsOverRefund(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	txID := insertNamedTx(t, d, acc.ID, day, 1000, "expense", "x", "")

	if _, err := s.CreateRefund(store.RefundInput{OriginalID: txID, Amount: 600, OccurDate: day}); err != nil {
		t.Fatalf("首次退款失败: %v", err)
	}
	if _, err := s.CreateRefund(store.RefundInput{OriginalID: txID, Amount: 500, OccurDate: day}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("累计退款超过原支出应被拒绝，实际 %v", err)
	}
	// 等额补足可以
	if _, err := s.CreateRefund(store.RefundInput{OriginalID: txID, Amount: 400, OccurDate: day}); err != nil {
		t.Errorf("补足剩余额度应通过，实际 %v", err)
	}
}

func TestCreateRefund_RejectsNonExpense(t *testing.T) {
	d, s := setup(t)
	acc := mustCreateAccount(t, s, store.AccountCash, 0)
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	incomeID := insertNamedTx(t, d, acc.ID, day, 1000, "income", "工资", "")

	if _, err := s.CreateRefund(store.RefundInput{OriginalID: incomeID, Amount: 100, OccurDate: day}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("对收入登记退款应被拒绝，实际 %v", err)
	}
	if _, err := s.CreateRefund(store.RefundInput{OriginalID: 999, Amount: 100, OccurDate: day}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不存在的原交易应返回 ErrNotFound，实际 %v", err)
	}
}
