// Package store 提供数据访问层。SQL 只出现在本包内，上层不直接拼 SQL。
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNotFound 表示记录不存在。
var ErrNotFound = errors.New("记录不存在")

// ErrInvalid 表示入参不合法。
var ErrInvalid = errors.New("参数不合法")

// AccountType 是账户类型枚举（需求 7.1.1）。
type AccountType string

const (
	AccountCash       AccountType = "cash"
	AccountDebit      AccountType = "debit"
	AccountCreditCard AccountType = "credit_card"
	AccountPlatform   AccountType = "platform" // 支付宝/微信等平台账户（ADR-0011）
	AccountInvestment AccountType = "investment"
)

var validAccountTypes = map[AccountType]bool{
	AccountCash:       true,
	AccountDebit:      true,
	AccountCreditCard: true,
	AccountPlatform:   true,
	AccountInvestment: true,
}

// AllowsNegative 判断该类型是否允许负余额。
// 信用卡天然为负（欠款）；其余类型为负通常意味着漏记期初，界面应提示。
func (t AccountType) AllowsNegative() bool { return t == AccountCreditCard }

// Account 是账户实体。
type Account struct {
	ID             int64
	OwnerID        int64
	Name           string
	Type           AccountType
	Currency       string
	OpeningBalance int64 // 分
	OpeningDate    time.Time
	Description    string
	GroupID        *int64
	BillingDay     *int   // 账单日（1–28），仅信用卡等有账期的账户
	DueDay         *int   // 还款日（1–28）
	BalanceMode    string // ledger | snapshot
	IsActive       bool
	CreatedAt      time.Time
}

// Store 是数据访问入口。
type Store struct {
	db *sql.DB
}

// New 构造 Store。
func New(db *sql.DB) *Store { return &Store{db: db} }

// timeLayout 是所有时间字段的统一格式（见 ADR-0005）。
const timeLayout = time.RFC3339

// CreateAccountInput 是新建账户的入参。
type CreateAccountInput struct {
	Name           string
	Type           AccountType
	OpeningBalance int64
	OpeningDate    time.Time
	Description    string
	GroupID        *int64
	BillingDay     *int
	DueDay         *int
	BalanceMode    string
}

// CreateAccount 新建账户。
func (s *Store) CreateAccount(in CreateAccountInput) (*Account, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: 账户名称不能为空", ErrInvalid)
	}
	if !validAccountTypes[in.Type] {
		return nil, fmt.Errorf("%w: 未知账户类型 %q", ErrInvalid, in.Type)
	}
	if in.OpeningDate.IsZero() {
		return nil, fmt.Errorf("%w: 期初日期不能为空", ErrInvalid)
	}

	now := time.Now().UTC()
	res, err := s.db.Exec(
		`INSERT INTO account (owner_id, name, type, currency, opening_balance, opening_date, description, group_id, billing_day, due_day, balance_mode, is_active, created_at)
		 VALUES (1, ?, ?, 'CNY', ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
		name, string(in.Type), in.OpeningBalance, in.OpeningDate.UTC().Format(timeLayout),
		strings.TrimSpace(in.Description), nullInt64(in.GroupID),
		nullInt(in.BillingDay), nullInt(in.DueDay), balanceModeOrDefault(in.BalanceMode), now.Format(timeLayout),
	)
	if err != nil {
		return nil, fmt.Errorf("新建账户失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetAccount(id)
}

// GetAccount 按 ID 取账户。
func (s *Store) GetAccount(id int64) (*Account, error) {
	row := s.db.QueryRow(
		`SELECT id, owner_id, name, type, currency, opening_balance, opening_date, description, group_id, billing_day, due_day, balance_mode, is_active, created_at
		   FROM account WHERE id = ?`, id)
	a, err := scanAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// ListAccounts 返回全部账户，含停用账户。
func (s *Store) ListAccounts() ([]Account, error) {
	rows, err := s.db.Query(
		`SELECT id, owner_id, name, type, currency, opening_balance, opening_date, description, group_id, billing_day, due_day, balance_mode, is_active, created_at
		   FROM account ORDER BY is_active DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("查询账户失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// UpdateOpeningInput 是修改期初的入参。修改必须留痕（需求 7.1.1）。
type UpdateOpeningInput struct {
	AccountID  int64
	NewBalance int64
	Reason     string
}

// UpdateOpeningBalance 修改期初余额，并在同一事务写入 balance_adjust_log。
func (s *Store) UpdateOpeningBalance(in UpdateOpeningInput) (*Account, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var old int64
	if err := tx.QueryRow(`SELECT opening_balance FROM account WHERE id = ?`, in.AccountID).Scan(&old); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	now := time.Now().UTC().Format(timeLayout)

	if _, err := tx.Exec(`UPDATE account SET opening_balance = ? WHERE id = ?`, in.NewBalance, in.AccountID); err != nil {
		return nil, fmt.Errorf("更新期初失败: %w", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO balance_adjust_log (owner_id, account_id, old_value, new_value, reason, adjusted_at)
		 VALUES (1, ?, ?, ?, ?, ?)`,
		in.AccountID, old, in.NewBalance, strings.TrimSpace(in.Reason), now,
	); err != nil {
		return nil, fmt.Errorf("写期初修正留痕失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetAccount(in.AccountID)
}

// SetActive 启用或停用账户（需求 7.1.1）。
func (s *Store) SetActive(id int64, active bool) error {
	flag := 0
	if active {
		flag = 1
	}
	res, err := s.db.Exec(`UPDATE account SET is_active = ? WHERE id = ?`, flag, id)
	if err != nil {
		return fmt.Errorf("更新账户状态失败: %w", err)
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

// UpdateAccountInput 是账户编辑入参。nil 表示该字段不修改。
type UpdateAccountInput struct {
	Name        *string
	Type        *AccountType
	Description *string
	// GroupID 非 nil 时设置分组；ClearGroup 为 true 时移出分组。
	GroupID    *int64
	ClearGroup bool
	// BillingDay / DueDay 非 nil 时设置账期日（1–28）；指向 0 表示清空。
	BillingDay *int
	DueDay     *int
	// BalanceMode 非 nil 时切换余额模式（ledger | snapshot）。
	BalanceMode *string
}

// UpdateAccount 编辑账户的名称、类型与描述（不含期初，期初走专门的留痕通道）。
func (s *Store) UpdateAccount(id int64, in UpdateAccountInput) (*Account, error) {
	current, err := s.GetAccount(id)
	if err != nil {
		return nil, err
	}

	name := current.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 账户名称不能为空", ErrInvalid)
		}
	}
	typ := current.Type
	if in.Type != nil {
		if !validAccountTypes[*in.Type] {
			return nil, fmt.Errorf("%w: 未知账户类型 %q", ErrInvalid, *in.Type)
		}
		typ = *in.Type
	}
	desc := current.Description
	if in.Description != nil {
		desc = strings.TrimSpace(*in.Description)
	}
	groupID := current.GroupID
	if in.ClearGroup {
		groupID = nil
	} else if in.GroupID != nil {
		var exists int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM account_group WHERE id = ?`, *in.GroupID).Scan(&exists); err != nil {
			return nil, err
		}
		if exists == 0 {
			return nil, fmt.Errorf("%w: 分组 %d 不存在", ErrInvalid, *in.GroupID)
		}
		groupID = in.GroupID
	}
	billingDay := current.BillingDay
	if in.BillingDay != nil {
		if *in.BillingDay == 0 {
			billingDay = nil
		} else if *in.BillingDay < 1 || *in.BillingDay > 28 {
			return nil, fmt.Errorf("%w: 日期应在 1–28 之间", ErrInvalid)
		} else {
			v := *in.BillingDay
			billingDay = &v
		}
	}
	dueDay := current.DueDay
	if in.DueDay != nil {
		if *in.DueDay == 0 {
			dueDay = nil
		} else if *in.DueDay < 1 || *in.DueDay > 28 {
			return nil, fmt.Errorf("%w: 日期应在 1–28 之间", ErrInvalid)
		} else {
			v := *in.DueDay
			dueDay = &v
		}
	}
	balanceMode := current.BalanceMode
	if in.BalanceMode != nil {
		if *in.BalanceMode != BalanceModeLedger && *in.BalanceMode != BalanceModeSnapshot {
			return nil, fmt.Errorf("%w: 余额模式只能是 ledger 或 snapshot", ErrInvalid)
		}
		balanceMode = *in.BalanceMode
	}

	if _, err := s.db.Exec(
		`UPDATE account SET name = ?, type = ?, description = ?, group_id = ?,
		        billing_day = ?, due_day = ?, balance_mode = ? WHERE id = ?`,
		name, string(typ), desc, nullInt64(groupID),
		nullInt(billingDay), nullInt(dueDay), balanceMode, id,
	); err != nil {
		return nil, fmt.Errorf("更新账户失败: %w", err)
	}
	return s.GetAccount(id)
}

// AdjustLogEntry 是一条期初修正留痕。
type AdjustLogEntry struct {
	ID         int64
	AccountID  int64
	OldValue   int64
	NewValue   int64
	Reason     string
	AdjustedAt time.Time
}

// ListAdjustLogs 返回某账户的修正留痕，最新的在前。
func (s *Store) ListAdjustLogs(accountID int64) ([]AdjustLogEntry, error) {
	rows, err := s.db.Query(
		`SELECT id, account_id, old_value, new_value, reason, adjusted_at
		   FROM balance_adjust_log WHERE account_id = ? ORDER BY id DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []AdjustLogEntry
	for rows.Next() {
		var e AdjustLogEntry
		var at string
		if err := rows.Scan(&e.ID, &e.AccountID, &e.OldValue, &e.NewValue, &e.Reason, &at); err != nil {
			return nil, err
		}
		e.AdjustedAt, _ = time.Parse(timeLayout, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// BalanceAsOf 计算账户在指定时点的余额（需求 9.1）。
//
//	余额 = 期初 + Σ收入 − Σ支出
//
// 计入规则（ADR-0005 / M1 设计稿 04 第 4 节）：
//   - neutral 不计入（其账户归属留待导入任务包用转账成对解决）
//   - 软删除不计入
//   - duplicate_of 非空的仍然计入：去重只影响收支统计，不影响资金流动
func (s *Store) BalanceAsOf(accountID int64, asOf time.Time) (int64, error) {
	var opening int64
	var mode string
	if err := s.db.QueryRow(
		`SELECT opening_balance, balance_mode FROM account WHERE id = ?`, accountID,
	).Scan(&opening, &mode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}

	// 快照模式：余额 = 最近一次快照 + 快照日之后的流水净额。
	// 没有快照时退回流水推算，避免新账户在首次更新结余前显示为 0。
	if balanceModeOrDefault(mode) == BalanceModeSnapshot {
		snap, err := s.latestSnapshotAsOf(accountID, asOf)
		if err == nil {
			net, err := s.NetFlowBetween(accountID, snap.SnapshotDate, asOf)
			if err != nil {
				return 0, err
			}
			return snap.Balance + net, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return 0, err
		}
	}

	var delta sql.NullInt64
	err := s.db.QueryRow(
		`SELECT SUM(CASE direction
		              WHEN 'income'  THEN  amount
		              WHEN 'expense' THEN -amount
		              ELSE 0
		            END)
		   FROM "transaction"
		  WHERE account_id = ?
		    AND deleted_at IS NULL
		    AND occur_date <= ?`,
		accountID, asOf.UTC().Format(timeLayout),
	).Scan(&delta)
	if err != nil {
		return 0, fmt.Errorf("计算余额失败: %w", err)
	}
	return opening + delta.Int64, nil
}

// CurrentBalance 是 BalanceAsOf 在「现在」的特化。
func (s *Store) CurrentBalance(accountID int64) (int64, error) {
	return s.BalanceAsOf(accountID, time.Now().UTC())
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccount(r rowScanner) (*Account, error) {
	var (
		a           Account
		typ         string
		openingDate string
		isActive    int
		createdAt   string
	)
	var groupID sql.NullInt64
	var billingDay, dueDay sql.NullInt64
	var balanceMode string
	if err := r.Scan(&a.ID, &a.OwnerID, &a.Name, &typ, &a.Currency,
		&a.OpeningBalance, &openingDate, &a.Description, &groupID,
		&billingDay, &dueDay, &balanceMode, &isActive, &createdAt); err != nil {
		return nil, err
	}
	a.BalanceMode = balanceModeOrDefault(balanceMode)
	a.GroupID = fromNullInt64(groupID)
	if billingDay.Valid {
		v := int(billingDay.Int64)
		a.BillingDay = &v
	}
	if dueDay.Valid {
		v := int(dueDay.Int64)
		a.DueDay = &v
	}
	// 兼容旧值：历史数据里可能仍是 alipay / wechat（ADR-0011 合并前）
	if typ == "alipay" || typ == "wechat" {
		typ = string(AccountPlatform)
	}
	a.Type = AccountType(typ)
	a.IsActive = isActive == 1
	a.OpeningDate, _ = time.Parse(timeLayout, openingDate)
	a.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	return &a, nil
}
