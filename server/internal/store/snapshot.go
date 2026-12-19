package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// 账户余额模式（业主 2026-12-14 需求）。
const (
	// BalanceModeLedger：余额 = 期初 + 流水净额（默认，现有行为）
	BalanceModeLedger = "ledger"
	// BalanceModeSnapshot：余额 = 最近快照 + 快照日之后的流水净额；
	// 用于基金等无法取得完整明细、收益靠定期更新结余倒算的账户。
	BalanceModeSnapshot = "snapshot"
)

// AccountSnapshot 是某账户某日的结余快照。
type AccountSnapshot struct {
	ID           int64
	AccountID    int64
	SnapshotDate time.Time
	Balance      int64
	Note         string
	CreatedAt    time.Time
}

// AddSnapshotResult 是新增快照后的结果，含相对上次快照的收益。
type AddSnapshotResult struct {
	Snapshot *AccountSnapshot
	// Gain 是相对上次快照（或期初）的收益：
	//   本次结余 − 上次结余 − 期间流水净流入
	Gain int64
}

// AddSnapshot 记录一次结余快照（同日覆盖）。
func (s *Store) AddSnapshot(accountID int64, date time.Time, balance int64, note string) (*AddSnapshotResult, error) {
	if date.IsZero() {
		return nil, fmt.Errorf("%w: 快照日期不能为空", ErrInvalid)
	}
	acc, err := s.GetAccount(accountID)
	if err != nil {
		return nil, err
	}
	if acc.BalanceMode != BalanceModeSnapshot {
		return nil, fmt.Errorf("%w: 只有「快照」余额模式的账户才能记录结余", ErrInvalid)
	}

	date = dayStartLocal(date)

	// 计算收益的基线：本次快照之前最近的一次快照；没有则以期初为基线。
	var (
		baseBalance int64
		baseDate    time.Time
	)
	prev, err := s.prevSnapshot(accountID, date)
	if err == nil {
		baseBalance = prev.Balance
		baseDate = prev.SnapshotDate
	} else if errors.Is(err, ErrNotFound) {
		baseBalance = acc.OpeningBalance
		baseDate = dayStartLocal(acc.OpeningDate.In(time.Local))
	} else {
		return nil, err
	}

	netFlow, err := s.NetFlowBetween(accountID, baseDate, date)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(timeLayout)
	if _, err := s.db.Exec(
		`INSERT INTO account_snapshot (owner_id, account_id, snapshot_date, balance, note, created_at)
		 VALUES (1, ?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, snapshot_date)
		 DO UPDATE SET balance = excluded.balance, note = excluded.note`,
		accountID, date.Format("2006-01-02"), balance, strings.TrimSpace(note), now,
	); err != nil {
		return nil, fmt.Errorf("记录快照失败: %w", err)
	}

	snap, err := s.latestSnapshot(accountID)
	if err != nil {
		return nil, err
	}
	return &AddSnapshotResult{
		Snapshot: snap,
		Gain:     balance - baseBalance - netFlow,
	}, nil
}

// ListSnapshots 返回某账户的全部快照，按日期升序。
func (s *Store) ListSnapshots(accountID int64) ([]AccountSnapshot, error) {
	rows, err := s.db.Query(
		`SELECT id, account_id, snapshot_date, balance, note, created_at
		   FROM account_snapshot WHERE account_id = ? ORDER BY snapshot_date`, accountID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []AccountSnapshot
	for rows.Next() {
		snap, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *snap)
	}
	return out, rows.Err()
}

// latestSnapshot 返回账户最近一次快照。
func (s *Store) latestSnapshot(accountID int64) (*AccountSnapshot, error) {
	row := s.db.QueryRow(
		`SELECT id, account_id, snapshot_date, balance, note, created_at
		   FROM account_snapshot WHERE account_id = ? ORDER BY snapshot_date DESC LIMIT 1`, accountID)
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return snap, err
}

// prevSnapshot 返回严格早于 date 的最近一次快照。
func (s *Store) prevSnapshot(accountID int64, date time.Time) (*AccountSnapshot, error) {
	row := s.db.QueryRow(
		`SELECT id, account_id, snapshot_date, balance, note, created_at
		   FROM account_snapshot WHERE account_id = ? AND snapshot_date < ?
		  ORDER BY snapshot_date DESC LIMIT 1`, accountID, date.Format("2006-01-02"))
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return snap, err
}

// latestSnapshotAsOf 返回不晚于 asOf 的最近一次快照。
func (s *Store) latestSnapshotAsOf(accountID int64, asOf time.Time) (*AccountSnapshot, error) {
	row := s.db.QueryRow(
		`SELECT id, account_id, snapshot_date, balance, note, created_at
		   FROM account_snapshot WHERE account_id = ? AND snapshot_date <= ?
		  ORDER BY snapshot_date DESC LIMIT 1`,
		accountID, asOf.In(time.Local).Format("2006-01-02"))
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return snap, err
}

// NetFlowBetween 返回 (after, until] 区间内的流水净流入（收入为正、支出为负）。
func (s *Store) NetFlowBetween(accountID int64, after, until time.Time) (int64, error) {
	var net sql.NullInt64
	err := s.db.QueryRow(
		`SELECT SUM(CASE direction
		            WHEN 'income'  THEN  amount
		            WHEN 'expense' THEN -amount
		            ELSE 0
		          END)
		   FROM "transaction"
		  WHERE account_id = ? AND deleted_at IS NULL
		    AND occur_date > ? AND occur_date <= ?`,
		accountID, after.UTC().Format(timeLayout), until.UTC().Format(timeLayout),
	).Scan(&net)
	if err != nil {
		return 0, fmt.Errorf("计算区间净流入失败: %w", err)
	}
	return net.Int64, nil
}

// dayStartLocal 把时间归一为本地时区当天 0 点。
func dayStartLocal(t time.Time) time.Time {
	t = t.In(time.Local)
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func scanSnapshot(r rowScanner) (*AccountSnapshot, error) {
	var (
		snap      AccountSnapshot
		dateStr   string
		createdAt string
	)
	if err := r.Scan(&snap.ID, &snap.AccountID, &dateStr, &snap.Balance, &snap.Note, &createdAt); err != nil {
		return nil, err
	}
	snap.SnapshotDate, _ = time.ParseInLocation("2006-01-02", dateStr, time.Local)
	snap.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	return &snap, nil
}
