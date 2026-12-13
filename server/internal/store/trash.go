package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 配置键（需求 8.7 config 为键值表）。
const (
	// ConfigTrashRetentionDays 是回收站保留天数，默认 30（需求 7.20）。
	ConfigTrashRetentionDays = "trash_retention_days"
)

// GetConfig 读取配置，不存在时返回默认值。
func (s *Store) GetConfig(key, def string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM config WHERE owner_id = 1 AND key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return "", err
	}
	return v, nil
}

// SetConfig 写入配置（存在则覆盖）。
func (s *Store) SetConfig(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO config (owner_id, key, value) VALUES (1, ?, ?)
		 ON CONFLICT(owner_id, key) DO UPDATE SET value = excluded.value`,
		key, value)
	if err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	return nil
}

// TrashRetentionDays 返回回收站保留天数（默认 30，需求 7.20）。
func (s *Store) TrashRetentionDays() (int, error) {
	raw, err := s.GetConfig(ConfigTrashRetentionDays, "30")
	if err != nil {
		return 30, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 30, nil
	}
	return n, nil
}

// SetTrashRetentionDays 修改保留天数。
func (s *Store) SetTrashRetentionDays(days int) error {
	if days <= 0 || days > 3650 {
		return fmt.Errorf("%w: 保留天数必须是 1~3650 的整数", ErrInvalid)
	}
	return s.SetConfig(ConfigTrashRetentionDays, strconv.Itoa(days))
}

// TrashedTransaction 是回收站里的一条交易，附带到期时间。
type TrashedTransaction struct {
	Transaction
	ExpiresAt time.Time
	Expired   bool
}

// SoftDeleteTransaction 把交易移入回收站（需求 7.20）。
//
// 转账成对必须**同时**处理：只删一边会让两个账户余额各自失真，
// 且恢复时难以配对。因此删一侧即删两侧，恢复同理。
func (s *Store) SoftDeleteTransaction(id int64) ([]int64, error) {
	tx, err := s.GetTransaction(id)
	if err != nil {
		return nil, err
	}
	if tx.DeletedAt != nil {
		return nil, fmt.Errorf("%w: 该交易已在回收站", ErrInvalid)
	}

	ids := []int64{id}
	if tx.TransferPairID != nil {
		ids = append(ids, *tx.TransferPairID)
	}

	now := time.Now().UTC().Format(timeLayout)
	db, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Rollback() }()
	for _, tid := range ids {
		if _, err := db.Exec(
			`UPDATE "transaction" SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, now, tid); err != nil {
			return nil, fmt.Errorf("移入回收站失败: %w", err)
		}
	}
	if err := db.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

// ListTrash 返回回收站中的交易，最近删除的在前。
func (s *Store) ListTrash() ([]TrashedTransaction, error) {
	days, err := s.TrashRetentionDays()
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(
		transactionColumns + ` WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	now := time.Now().UTC()
	var out []TrashedTransaction
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		item := TrashedTransaction{Transaction: *t}
		if t.DeletedAt != nil {
			item.ExpiresAt = t.DeletedAt.AddDate(0, 0, days)
			item.Expired = now.After(item.ExpiresAt)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RestoreTransaction 从回收站恢复。转账成对同样一起恢复。
func (s *Store) RestoreTransaction(id int64) ([]int64, error) {
	tx, err := s.GetTransaction(id)
	if err != nil {
		return nil, err
	}
	if tx.DeletedAt == nil {
		return nil, fmt.Errorf("%w: 该交易不在回收站", ErrInvalid)
	}

	ids := []int64{id}
	if tx.TransferPairID != nil {
		ids = append(ids, *tx.TransferPairID)
	}

	db, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Rollback() }()
	for _, tid := range ids {
		if _, err := db.Exec(
			`UPDATE "transaction" SET deleted_at = NULL WHERE id = ?`, tid); err != nil {
			return nil, fmt.Errorf("恢复失败: %w", err)
		}
	}
	if err := db.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

// PurgeTrash 物理清除回收站中已过期的交易，返回清除条数（需求 7.20「到期物理清除」）。
func (s *Store) PurgeTrash() (int, error) {
	days, err := s.TrashRetentionDays()
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format(timeLayout)
	res, err := s.db.Exec(
		`DELETE FROM "transaction" WHERE deleted_at IS NOT NULL AND deleted_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("清理回收站失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// PurgeExpiredTransaction 立刻物理清除指定的回收站记录（用户手动「彻底删除」）。
func (s *Store) PurgeExpiredTransaction(id int64) error {
	tx, err := s.GetTransaction(id)
	if err != nil {
		return err
	}
	if tx.DeletedAt == nil {
		return fmt.Errorf("%w: 该交易不在回收站，不能彻底删除", ErrInvalid)
	}
	ids := []int64{id}
	if tx.TransferPairID != nil {
		ids = append(ids, *tx.TransferPairID)
	}
	db, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = db.Rollback() }()
	for _, tid := range ids {
		if _, err := db.Exec(`DELETE FROM "transaction" WHERE id = ? AND deleted_at IS NOT NULL`, tid); err != nil {
			return err
		}
	}
	return db.Commit()
}
