package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Direction 是交易方向，三态见 ADR-0005。
type Direction string

const (
	DirIncome  Direction = "income"
	DirExpense Direction = "expense"
	DirNeutral Direction = "neutral" // 不计收支：转账、理财申赎、还款等
)

func (d Direction) valid() bool {
	return d == DirIncome || d == DirExpense || d == DirNeutral
}

// Transaction 是交易流水实体（需求 8.2）。
type Transaction struct {
	ID             int64
	OwnerID        int64
	AccountID      int64
	OccurDate      time.Time
	Amount         int64 // 分，恒为正
	Direction      Direction
	TransferPairID *int64
	RefundOf       *int64
	CategoryID     *int64
	Merchant       string
	RawDescription string
	RawCategory    string
	DisplayName    string
	Memo           string
	Source         string
	IsRecurring    bool
	DuplicateOf    *int64
	DeletedAt      *time.Time
	CreatedAt      time.Time
}

// IsTransfer 判断是否为转账对中的一条（不计收支）。
func (t Transaction) IsTransfer() bool { return t.TransferPairID != nil }

// CreateTransactionInput 是手动记账入参。
type CreateTransactionInput struct {
	AccountID   int64
	Amount      int64
	Direction   Direction
	OccurDate   time.Time
	CategoryID  *int64
	Merchant    string
	Memo        string
	IsRecurring bool
}

// CreateTransaction 记一笔手动流水。
func (s *Store) CreateTransaction(in CreateTransactionInput) (*Transaction, error) {
	if err := validateTransactionInput(in); err != nil {
		return nil, err
	}
	if err := s.requireActiveAccount(in.AccountID); err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(timeLayout)
	res, err := s.db.Exec(
		`INSERT INTO "transaction"
		   (owner_id, account_id, occur_date, amount, direction, category_id,
		    merchant, memo, source, is_recurring, is_capital_expense, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, 'manual', ?, 0, ?)`,
		in.AccountID, in.OccurDate.UTC().Format(timeLayout), in.Amount, string(in.Direction),
		nullInt64(in.CategoryID), strings.TrimSpace(in.Merchant), strings.TrimSpace(in.Memo),
		boolToInt(in.IsRecurring), now,
	)
	if err != nil {
		return nil, fmt.Errorf("写入交易失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetTransaction(id)
}

func validateTransactionInput(in CreateTransactionInput) error {
	if in.Amount <= 0 {
		return fmt.Errorf("%w: 金额必须大于 0（方向由 direction 表达，不用负号）", ErrInvalid)
	}
	if !in.Direction.valid() {
		return fmt.Errorf("%w: 未知方向 %q", ErrInvalid, in.Direction)
	}
	if in.OccurDate.IsZero() {
		return fmt.Errorf("%w: 交易日期不能为空", ErrInvalid)
	}
	if in.AccountID <= 0 {
		return fmt.Errorf("%w: 账户不能为空", ErrInvalid)
	}
	return nil
}

func (s *Store) requireActiveAccount(id int64) error {
	var active int
	err := s.db.QueryRow(`SELECT is_active FROM account WHERE id = ?`, id).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: 账户 %d 不存在", ErrInvalid, id)
	}
	if err != nil {
		return err
	}
	if active != 1 {
		return fmt.Errorf("%w: 账户 %d 已停用，不能新增流水", ErrInvalid, id)
	}
	return nil
}

// TransferInput 是转账入参。
type TransferInput struct {
	FromAccountID int64
	ToAccountID   int64
	Amount        int64
	OccurDate     time.Time
	Memo          string
}

// CreateTransfer 生成成对流水（需求 7.1.2）。
//
// 两条记录的 transfer_pair_id 互相指向，任意一条都能一次查询找到对手方。
// 转账本身不计收支，但两边账户余额各自增减。
func (s *Store) CreateTransfer(in TransferInput) (from, to *Transaction, err error) {
	if in.FromAccountID == in.ToAccountID {
		return nil, nil, fmt.Errorf("%w: 转出与转入账户不能相同", ErrInvalid)
	}
	if in.Amount <= 0 {
		return nil, nil, fmt.Errorf("%w: 转账金额必须大于 0", ErrInvalid)
	}
	if in.OccurDate.IsZero() {
		return nil, nil, fmt.Errorf("%w: 转账日期不能为空", ErrInvalid)
	}
	if err := s.requireActiveAccount(in.FromAccountID); err != nil {
		return nil, nil, err
	}
	if err := s.requireActiveAccount(in.ToAccountID); err != nil {
		return nil, nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC().Format(timeLayout)
	date := in.OccurDate.UTC().Format(timeLayout)
	memo := strings.TrimSpace(in.Memo)

	insert := func(accountID int64, dir Direction) (int64, error) {
		res, err := tx.Exec(
			`INSERT INTO "transaction"
			   (owner_id, account_id, occur_date, amount, direction, merchant, memo,
			    source, is_recurring, is_capital_expense, created_at)
			 VALUES (1, ?, ?, ?, ?, '', ?, 'manual', 0, 0, ?)`,
			accountID, date, in.Amount, string(dir), memo, now,
		)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}

	fromID, err := insert(in.FromAccountID, DirExpense)
	if err != nil {
		return nil, nil, fmt.Errorf("写入转出流水失败: %w", err)
	}
	toID, err := insert(in.ToAccountID, DirIncome)
	if err != nil {
		return nil, nil, fmt.Errorf("写入转入流水失败: %w", err)
	}

	if _, err := tx.Exec(`UPDATE "transaction" SET transfer_pair_id = ? WHERE id = ?`, toID, fromID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(`UPDATE "transaction" SET transfer_pair_id = ? WHERE id = ?`, fromID, toID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	from, err = s.GetTransaction(fromID)
	if err != nil {
		return nil, nil, err
	}
	to, err = s.GetTransaction(toID)
	if err != nil {
		return nil, nil, err
	}
	return from, to, nil
}

// GetTransaction 按 ID 取交易。
func (s *Store) GetTransaction(id int64) (*Transaction, error) {
	row := s.db.QueryRow(transactionColumns+` WHERE id = ?`, id)
	t, err := scanTransaction(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

// RefundInput 是登记退款入参。
type RefundInput struct {
	OriginalID int64 // 被退款的支出
	Amount     int64 // 退款金额（分），可小于原支出
	OccurDate  time.Time
	Memo       string
}

// CreateRefund 为一笔支出登记退款（需求 7.1.2）。
//
// 退款是**收入方向**的独立交易，refund_of 指向原支出；
// 统计时按冲减口径处理（原支出 − 退款），不影响真实余额（钱确实回来了）。
func (s *Store) CreateRefund(in RefundInput) (*Transaction, error) {
	if in.Amount <= 0 {
		return nil, fmt.Errorf("%w: 退款金额必须大于 0", ErrInvalid)
	}
	if in.OccurDate.IsZero() {
		return nil, fmt.Errorf("%w: 退款日期不能为空", ErrInvalid)
	}
	orig, err := s.GetTransaction(in.OriginalID)
	if err != nil {
		return nil, err
	}
	if orig.DeletedAt != nil {
		return nil, fmt.Errorf("%w: 原交易在回收站中，不能登记退款", ErrInvalid)
	}
	if orig.Direction != DirExpense {
		return nil, fmt.Errorf("%w: 只能对支出登记退款", ErrInvalid)
	}

	var refunded int64
	if err := s.db.QueryRow(
		`SELECT COALESCE(SUM(amount), 0) FROM "transaction"
		  WHERE refund_of = ? AND deleted_at IS NULL`, orig.ID).Scan(&refunded); err != nil {
		return nil, err
	}
	if refunded+in.Amount > orig.Amount {
		return nil, fmt.Errorf("%w: 累计退款 %d 分超过原支出 %d 分（已退 %d）",
			ErrInvalid, refunded+in.Amount, orig.Amount, refunded)
	}

	now := time.Now().UTC().Format(timeLayout)
	res, err := s.db.Exec(
		`INSERT INTO "transaction"
		   (owner_id, account_id, occur_date, amount, direction, refund_of, merchant,
		    raw_description, raw_category, category_id, memo, source, is_recurring,
		    is_capital_expense, created_at)
		 VALUES (1, ?, ?, ?, 'income', ?, ?, ?, ?, ?, ?, 'manual', 0, 0, ?)`,
		orig.AccountID, in.OccurDate.UTC().Format(timeLayout), in.Amount, orig.ID,
		orig.Merchant, orig.RawDescription, orig.RawCategory,
		nullInt64(orig.CategoryID),
		strings.TrimSpace(in.Memo), now,
	)
	if err != nil {
		return nil, fmt.Errorf("写入退款失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetTransaction(id)
}

// RefundedCents 返回某笔支出已被退款的累计金额。
func (s *Store) RefundedCents(originalID int64) (int64, error) {
	var sum int64
	err := s.db.QueryRow(
		`SELECT COALESCE(SUM(amount), 0) FROM "transaction"
		  WHERE refund_of = ? AND deleted_at IS NULL`, originalID).Scan(&sum)
	return sum, err
}

// UpdateTransactionInput 是交易编辑入参。nil 表示不修改。
type UpdateTransactionInput struct {
	// DisplayName 是用户自定义名称；指向空串表示清除。
	DisplayName *string
	// Memo 是用户备注。
	Memo *string
	// CategoryID 非 nil 时设置分类；ClearCategory 为 true 时清空分类。
	CategoryID    *int64
	ClearCategory bool
}

// UpdateTransaction 编辑一笔交易的用户侧字段。
//
// 刻意不修改 occur_date / amount / direction / account_id：
// 这些是账目事实，改它们等于改账，应走删除重建而不是静默覆盖。
// 平台字段（raw_description / raw_category）同样不在此处改——重导会覆盖它们。
func (s *Store) UpdateTransaction(id int64, in UpdateTransactionInput) (*Transaction, error) {
	current, err := s.GetTransaction(id)
	if err != nil {
		return nil, err
	}
	if current.DeletedAt != nil {
		return nil, fmt.Errorf("%w: 该交易在回收站中，无法编辑", ErrInvalid)
	}

	display := current.DisplayName
	if in.DisplayName != nil {
		display = strings.TrimSpace(*in.DisplayName)
	}
	memo := current.Memo
	if in.Memo != nil {
		memo = strings.TrimSpace(*in.Memo)
	}

	category := current.CategoryID
	if in.ClearCategory {
		category = nil
	} else if in.CategoryID != nil {
		if _, err := s.GetCategory(*in.CategoryID); err != nil {
			return nil, fmt.Errorf("%w: 分类 %d 不存在", ErrInvalid, *in.CategoryID)
		}
		category = in.CategoryID
	}

	if _, err := s.db.Exec(
		`UPDATE "transaction" SET display_name = ?, memo = ?, category_id = ? WHERE id = ?`,
		display, memo, nullInt64(category), id,
	); err != nil {
		return nil, fmt.Errorf("更新交易失败: %w", err)
	}
	// 退款沿用原单分类：原单改了分类，它名下的退款单跟着改，避免两处不一致。
	if in.ClearCategory || in.CategoryID != nil {
		if _, err := s.db.Exec(
			`UPDATE "transaction" SET category_id = ? WHERE refund_of = ? AND deleted_at IS NULL`,
			nullInt64(category), id,
		); err != nil {
			return nil, fmt.Errorf("同步退款分类失败: %w", err)
		}
	}
	return s.GetTransaction(id)
}

const transactionColumns = `
SELECT id, owner_id, account_id, occur_date, amount, direction, transfer_pair_id,
       refund_of, category_id, merchant, raw_description, raw_category, display_name, memo, source,
       is_recurring, duplicate_of, deleted_at, created_at
  FROM "transaction"`

// TransactionFilter 是流水列表的过滤条件。
type TransactionFilter struct {
	AccountID *int64
	From      *time.Time
	To        *time.Time
	TagID     *int64
	// Q 是全局搜索词，匹配 自定义名称 / 平台商品名 / 商户名 / 备注
	Q      string
	Limit  int
	Offset int
}

// ListTransactions 按条件分页查询，按发生时间倒序。
func (s *Store) ListTransactions(f TransactionFilter) ([]Transaction, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if f.Offset < 0 {
		f.Offset = 0
	}

	where := []string{"deleted_at IS NULL"}
	var args []any
	if f.AccountID != nil {
		where = append(where, "account_id = ?")
		args = append(args, *f.AccountID)
	}
	if f.From != nil {
		where = append(where, "occur_date >= ?")
		args = append(args, f.From.UTC().Format(timeLayout))
	}
	if f.To != nil {
		where = append(where, "occur_date <= ?")
		args = append(args, f.To.UTC().Format(timeLayout))
	}
	if f.TagID != nil {
		where = append(where,
			`EXISTS (SELECT 1 FROM transaction_tag tt WHERE tt.transaction_id = "transaction".id AND tt.tag_id = ?)`)
		args = append(args, *f.TagID)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		pattern := "%" + q + "%"
		where = append(where,
			`(display_name LIKE ? OR raw_description LIKE ? OR merchant LIKE ? OR memo LIKE ?)`)
		args = append(args, pattern, pattern, pattern, pattern)
	}
	args = append(args, limit, f.Offset)

	query := transactionColumns + " WHERE " + strings.Join(where, " AND ") +
		" ORDER BY occur_date DESC, id DESC LIMIT ? OFFSET ?"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询流水失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Transaction
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func scanTransaction(r rowScanner) (*Transaction, error) {
	var (
		t          Transaction
		dir        string
		occurDate  string
		createdAt  string
		transfer   sql.NullInt64
		refundOf   sql.NullInt64
		categoryID sql.NullInt64
		duplicate  sql.NullInt64
		deletedAt  sql.NullString
		isRecur    int
	)
	if err := r.Scan(&t.ID, &t.OwnerID, &t.AccountID, &occurDate, &t.Amount, &dir,
		&transfer, &refundOf, &categoryID, &t.Merchant, &t.RawDescription, &t.RawCategory,
		&t.DisplayName, &t.Memo,
		&t.Source, &isRecur, &duplicate, &deletedAt, &createdAt); err != nil {
		return nil, err
	}
	t.Direction = Direction(dir)
	t.OccurDate, _ = time.Parse(timeLayout, occurDate)
	t.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	t.IsRecurring = isRecur == 1
	t.TransferPairID = fromNullInt64(transfer)
	t.RefundOf = fromNullInt64(refundOf)
	t.CategoryID = fromNullInt64(categoryID)
	t.DuplicateOf = fromNullInt64(duplicate)
	if deletedAt.Valid {
		if v, err := time.Parse(timeLayout, deletedAt.String); err == nil {
			t.DeletedAt = &v
		}
	}
	return &t, nil
}

// ---------- 常用模板（ADR-0006） ----------

// Template 是记账模板实体。
type Template struct {
	ID         int64
	Name       string
	Amount     int64
	Direction  Direction
	AccountID  *int64
	CategoryID *int64
	Merchant   string
	Memo       string
	SortOrder  int64
}

// CreateTemplateInput 是新建模板入参。
type CreateTemplateInput struct {
	Name      string
	Amount    int64
	Direction Direction
	AccountID *int64
	Merchant  string
	Memo      string
}

// CreateTemplate 新建模板。模板的方向只允许 income / expense（ADR-0006）。
func (s *Store) CreateTemplate(in CreateTemplateInput) (*Template, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: 模板名不能为空", ErrInvalid)
	}
	if in.Direction != DirIncome && in.Direction != DirExpense {
		return nil, fmt.Errorf("%w: 模板方向只能是 income 或 expense", ErrInvalid)
	}
	if in.Amount < 0 {
		return nil, fmt.Errorf("%w: 模板金额不能为负", ErrInvalid)
	}

	res, err := s.db.Exec(
		`INSERT INTO transaction_template
		   (owner_id, name, amount, direction, account_id, merchant, memo, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?)`,
		name, in.Amount, string(in.Direction), nullInt64(in.AccountID),
		strings.TrimSpace(in.Merchant), strings.TrimSpace(in.Memo),
		time.Now().UTC().Format(timeLayout),
	)
	if err != nil {
		return nil, fmt.Errorf("新建模板失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetTemplate(id)
}

// GetTemplate 按 ID 取模板。
func (s *Store) GetTemplate(id int64) (*Template, error) {
	row := s.db.QueryRow(
		`SELECT id, name, amount, direction, account_id, category_id, merchant, memo, sort_order
		   FROM transaction_template WHERE id = ?`, id)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

// ListTemplates 返回全部模板。
func (s *Store) ListTemplates() ([]Template, error) {
	rows, err := s.db.Query(
		`SELECT id, name, amount, direction, account_id, category_id, merchant, memo, sort_order
		   FROM transaction_template ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Template
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// DeleteTemplate 删除模板。
func (s *Store) DeleteTemplate(id int64) error {
	res, err := s.db.Exec(`DELETE FROM transaction_template WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanTemplate(r rowScanner) (*Template, error) {
	var (
		t          Template
		dir        string
		accountID  sql.NullInt64
		categoryID sql.NullInt64
	)
	if err := r.Scan(&t.ID, &t.Name, &t.Amount, &dir, &accountID, &categoryID,
		&t.Merchant, &t.Memo, &t.SortOrder); err != nil {
		return nil, err
	}
	t.Direction = Direction(dir)
	t.AccountID = fromNullInt64(accountID)
	t.CategoryID = fromNullInt64(categoryID)
	return &t, nil
}

// ---------- 小工具 ----------

func nullInt64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// nullInt 把 *int 转成可写库的 NULL/值。
func nullInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// balanceModeOrDefault 归一账户余额模式，未知值一律视为 ledger。
func balanceModeOrDefault(mode string) string {
	if mode == BalanceModeSnapshot {
		return BalanceModeSnapshot
	}
	return BalanceModeLedger
}

func fromNullInt64(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
