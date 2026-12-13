package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ReconStatus 是对账结果。
type ReconStatus string

const (
	// ReconMatched 差额为 0。
	ReconMatched ReconStatus = "matched"
	// ReconMismatch 有差额，需要排查或强制修正。
	ReconMismatch ReconStatus = "mismatch"
)

// Reconciliation 是一次对账记录（ADR-0009）。
type Reconciliation struct {
	ID              int64
	AccountID       int64
	CheckedAt       time.Time
	AsOfDate        time.Time
	ExternalBalance int64
	SystemBalance   int64
	Difference      int64
	Status          ReconStatus
	ResolvedAt      *time.Time
	Note            string
}

// ReconcileInput 是对账入参。
type ReconcileInput struct {
	AccountID       int64
	ExternalBalance int64 // 外部真实余额（分），取自银行 App / 平台当前显示值
	AsOfDate        time.Time
	Note            string
}

// ReconcileResult 是对账结果，差额非 0 时附带近期流水供排查。
type ReconcileResult struct {
	Record       *Reconciliation
	RecentTx     []Transaction
	BalanceLogID int64
}

// recentTxWindow 是差额排查时展示的近期流水时间跨度。
const recentTxWindow = 30 * 24 * time.Hour

// Reconcile 执行一次对账（需求 7.1.6）。
//
// 差额 = 外部 − 系统。为 0 标记 matched；否则 mismatch 并返回该账户近期流水，
// 便于用户核对是漏记、重记还是没导入。
func (s *Store) Reconcile(in ReconcileInput) (*ReconcileResult, error) {
	if in.AccountID <= 0 {
		return nil, fmt.Errorf("%w: 账户不能为空", ErrInvalid)
	}
	if in.AsOfDate.IsZero() {
		return nil, fmt.Errorf("%w: 对账日期不能为空", ErrInvalid)
	}
	acc, err := s.GetAccount(in.AccountID)
	if err != nil {
		return nil, err
	}

	system, err := s.BalanceAsOf(acc.ID, in.AsOfDate)
	if err != nil {
		return nil, err
	}
	diff := in.ExternalBalance - system
	status := ReconMatched
	if diff != 0 {
		status = ReconMismatch
	}

	now := time.Now().UTC()
	res, err := s.db.Exec(
		`INSERT INTO reconciliation
		   (owner_id, account_id, checked_at, as_of_date, external_balance, system_balance,
		    difference, status, note)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)`,
		acc.ID, now.Format(timeLayout), in.AsOfDate.UTC().Format(timeLayout),
		in.ExternalBalance, system, diff, string(status), strings.TrimSpace(in.Note),
	)
	if err != nil {
		return nil, fmt.Errorf("写入对账记录失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	out := &ReconcileResult{}
	out.Record, err = s.GetReconciliation(id)
	if err != nil {
		return nil, err
	}

	if status == ReconMismatch {
		from := in.AsOfDate.Add(-recentTxWindow)
		list, err := s.ListTransactions(TransactionFilter{
			AccountID: &acc.ID,
			From:      &from,
			To:        &in.AsOfDate,
			Limit:     100,
		})
		if err != nil {
			return nil, err
		}
		out.RecentTx = list
	}
	return out, nil
}

// GetReconciliation 按 ID 取对账记录。
func (s *Store) GetReconciliation(id int64) (*Reconciliation, error) {
	row := s.db.QueryRow(
		`SELECT id, account_id, checked_at, as_of_date, external_balance, system_balance,
		        difference, status, resolved_at, note
		   FROM reconciliation WHERE id = ?`, id)
	r, err := scanReconciliation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// ListReconciliations 返回对账历史，最新在前。accountID 为 nil 时查全部。
func (s *Store) ListReconciliations(accountID *int64) ([]Reconciliation, error) {
	query := `SELECT id, account_id, checked_at, as_of_date, external_balance, system_balance,
	                 difference, status, resolved_at, note
	            FROM reconciliation`
	var args []any
	if accountID != nil {
		query += ` WHERE account_id = ?`
		args = append(args, *accountID)
	}
	query += ` ORDER BY id DESC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Reconciliation
	for rows.Next() {
		r, err := scanReconciliation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// AdjustToReconcile 用「调整期初」的方式消除差额（需求 7.1.6 的强制修正）。
//
// 差额来源未知（漏记/重记/未导入），要求用户逐笔补记成本过高；
// 账务上的常规做法是调整期初，使系统余额对齐外部余额，并留痕。
func (s *Store) AdjustToReconcile(reconID int64, reason string) (*Account, error) {
	recon, err := s.GetReconciliation(reconID)
	if err != nil {
		return nil, err
	}
	if recon.Status != ReconMismatch {
		return nil, fmt.Errorf("%w: 该次对账没有差额，无需修正", ErrInvalid)
	}
	if recon.ResolvedAt != nil {
		return nil, fmt.Errorf("%w: 该次对账已修正过", ErrInvalid)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var oldOpening int64
	if err := tx.QueryRow(`SELECT opening_balance FROM account WHERE id = ?`, recon.AccountID).Scan(&oldOpening); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	newOpening := oldOpening + recon.Difference
	now := time.Now().UTC().Format(timeLayout)

	if _, err := tx.Exec(`UPDATE account SET opening_balance = ? WHERE id = ?`, newOpening, recon.AccountID); err != nil {
		return nil, fmt.Errorf("调整期初失败: %w", err)
	}

	// 日志记录的是**余额**的变化（系统值 → 外部值），比记期初更符合直觉。
	logReason := strings.TrimSpace(reason)
	if logReason == "" {
		logReason = "对账差额修正"
	}
	if _, err := tx.Exec(
		`INSERT INTO balance_adjust_log (owner_id, account_id, old_value, new_value, reason, adjusted_at)
		 VALUES (1, ?, ?, ?, ?, ?)`,
		recon.AccountID, recon.SystemBalance, recon.ExternalBalance,
		logReason+"（差额 "+formatCents(recon.Difference)+"）", now,
	); err != nil {
		return nil, fmt.Errorf("写修正留痕失败: %w", err)
	}

	if _, err := tx.Exec(`UPDATE reconciliation SET resolved_at = ? WHERE id = ?`, now, reconID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetAccount(recon.AccountID)
}

func scanReconciliation(r rowScanner) (*Reconciliation, error) {
	var (
		rec       Reconciliation
		checkedAt string
		asOf      string
		status    string
		resolved  sql.NullString
	)
	if err := r.Scan(&rec.ID, &rec.AccountID, &checkedAt, &asOf, &rec.ExternalBalance,
		&rec.SystemBalance, &rec.Difference, &status, &resolved, &rec.Note); err != nil {
		return nil, err
	}
	rec.CheckedAt, _ = time.Parse(timeLayout, checkedAt)
	rec.AsOfDate, _ = time.Parse(timeLayout, asOf)
	rec.Status = ReconStatus(status)
	if resolved.Valid {
		if v, err := time.Parse(timeLayout, resolved.String); err == nil {
			rec.ResolvedAt = &v
		}
	}
	return &rec, nil
}

// formatCents 把「分」格式化成带符号的元，仅用于日志文案。
func formatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}
