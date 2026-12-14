package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Reminder 是提醒中心的一条记录（需求 8.7）。
//
// type 沿用需求 8.7 的类型清单，另新增 repayment（信用卡还款提醒，业主 2026-12-14）。
type Reminder struct {
	ID          int64
	Type        string
	RefID       int64
	TriggerDate time.Time
	Status      string // pending | done | ignored
	CreatedAt   time.Time
}

// ConfigRepaymentRemindDays 是还款提醒提前天数，默认 7（业主裁决）。
const ConfigRepaymentRemindDays = "repayment_remind_days"

// RepaymentRemindDays 返回还款提醒提前天数。
func (s *Store) RepaymentRemindDays() (int, error) {
	raw, err := s.GetConfig(ConfigRepaymentRemindDays, "7")
	if err != nil {
		return 0, err
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || days < 0 {
		return 7, nil // 配置损坏时退回默认值，不要让提醒功能整体失效
	}
	return days, nil
}

// SetRepaymentRemindDays 设置还款提醒提前天数。
func (s *Store) SetRepaymentRemindDays(days int) error {
	if days < 0 || days > 60 {
		return fmt.Errorf("%w: 提前天数应在 0–60 之间", ErrInvalid)
	}
	return s.SetConfig(ConfigRepaymentRemindDays, strconv.Itoa(days))
}

// GenerateRepaymentReminders 扫描所有启用中的信用卡账户，在还款日前 N 天生成提醒。
//
// 返回本次新生成的条数。重复扫描由唯一索引 (type, ref_id, trigger_date) 兜底。
func (s *Store) GenerateRepaymentReminders(today time.Time) (int, error) {
	lead, err := s.RepaymentRemindDays()
	if err != nil {
		return 0, err
	}

	rows, err := s.db.Query(
		`SELECT id, name, due_day FROM account
		  WHERE is_active = 1 AND type = 'credit_card' AND due_day IS NOT NULL AND due_day > 0`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	type pending struct {
		accountID int64
		dueDate   time.Time
	}
	var toCreate []pending
	for rows.Next() {
		var (
			id     int64
			name   string
			dueDay int
		)
		if err := rows.Scan(&id, &name, &dueDay); err != nil {
			return 0, err
		}
		due := nextDueDate(today, dueDay)
		daysUntil := int(due.Sub(dayStart(today)).Hours() / 24)
		if daysUntil < 0 || daysUntil > lead {
			continue
		}
		toCreate = append(toCreate, pending{id, due})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	created := 0
	now := time.Now().UTC().Format(timeLayout)
	for _, p := range toCreate {
		res, err := s.db.Exec(
			`INSERT OR IGNORE INTO reminder (owner_id, type, ref_id, trigger_date, status, created_at)
			 VALUES (1, 'repayment', ?, ?, 'pending', ?)`,
			p.accountID, p.dueDate.Format("2006-01-02"), now)
		if err != nil {
			return created, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return created, err
		}
		created += int(n)
	}
	return created, nil
}

// dayStart 把时间归一到当天 0 点（本地时区），用于按天比较。
func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// nextDueDate 返回 today 之后（含当天）最近的一个「日」。
func nextDueDate(today time.Time, day int) time.Time {
	y, m, _ := today.Date()
	// 该月天数可能小于 due_day（如 31 日），取当月最后一天
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, today.Location()).Day()
	if day > last {
		day = last
	}
	candidate := time.Date(y, m, day, 0, 0, 0, 0, today.Location())
	if candidate.Before(dayStart(today)) {
		// 下个月
		y2, m2 := y, m+1
		if m2 > 12 {
			y2, m2 = y+1, 1
		}
		last2 := time.Date(y2, m2+1, 0, 0, 0, 0, 0, today.Location()).Day()
		if day > last2 {
			day = last2
		}
		candidate = time.Date(y2, m2, day, 0, 0, 0, 0, today.Location())
	}
	return candidate
}

// ListReminders 列出提醒；status 为空表示全部。
func (s *Store) ListReminders(status string) ([]Reminder, error) {
	query := `SELECT id, type, ref_id, trigger_date, status, created_at FROM reminder`
	args := []any{}
	if status != "" && status != "all" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY trigger_date, id`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Reminder
	for rows.Next() {
		var (
			r         Reminder
			trigger   string
			createdAt string
		)
		if err := rows.Scan(&r.ID, &r.Type, &r.RefID, &trigger, &r.Status, &createdAt); err != nil {
			return nil, err
		}
		r.TriggerDate, _ = time.ParseInLocation("2006-01-02", trigger, time.Local)
		r.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetReminderStatus 更新提醒状态（pending / done / ignored）。
func (s *Store) SetReminderStatus(id int64, status string) error {
	switch status {
	case "pending", "done", "ignored":
	default:
		return fmt.Errorf("%w: 提醒状态只能是 pending / done / ignored", ErrInvalid)
	}
	res, err := s.db.Exec(`UPDATE reminder SET status = ? WHERE id = ?`, status, id)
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

// PendingReminderCount 返回待处理提醒数（移动端/导航角标用）。
func (s *Store) PendingReminderCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM reminder WHERE status = 'pending'`).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}
