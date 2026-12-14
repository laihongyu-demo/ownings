package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// expandWithTransferPartners 把转账成对的对手方一并纳入操作集合。
//
// 转账是「一笔资金移动的两半」，批量删除/恢复时只处理一边会让两个账户余额失真。
func (s *Store) expandWithTransferPartners(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders, args := inClause(ids)
	rows, err := s.db.Query(
		`SELECT id, transfer_pair_id FROM "transaction" WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	seen := map[int64]bool{}
	var out []int64
	for rows.Next() {
		var id int64
		var pair sql.NullInt64
		if err := rows.Scan(&id, &pair); err != nil {
			return nil, err
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
		if pair.Valid && !seen[pair.Int64] {
			seen[pair.Int64] = true
			out = append(out, pair.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func inClause(ids []int64) (string, []any) {
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	ph := strings.Repeat("?,", len(ids))
	return strings.TrimSuffix(ph, ","), args
}

// SoftDeleteTransactions 批量移入回收站，返回受影响的 id（含转账对手方）。
func (s *Store) SoftDeleteTransactions(ids []int64) ([]int64, error) {
	expanded, err := s.expandWithTransferPartners(ids)
	if err != nil {
		return nil, err
	}
	if len(expanded) == 0 {
		return nil, fmt.Errorf("%w: 没有可删除的交易", ErrInvalid)
	}

	now := time.Now().UTC().Format(timeLayout)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	placeholders, args := inClause(expanded)
	args = append([]any{now}, args...)
	res, err := tx.Exec(
		`UPDATE "transaction" SET deleted_at = ? WHERE deleted_at IS NULL AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("批量移入回收站失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: 所选交易都已在回收站或不存在", ErrInvalid)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return expanded, nil
}

// RestoreTransactions 批量从回收站恢复，返回恢复的 id（含转账对手方）。
func (s *Store) RestoreTransactions(ids []int64) ([]int64, error) {
	expanded, err := s.expandWithTransferPartners(ids)
	if err != nil {
		return nil, err
	}
	if len(expanded) == 0 {
		return nil, fmt.Errorf("%w: 没有可恢复的交易", ErrInvalid)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	placeholders, args := inClause(expanded)
	res, err := tx.Exec(
		`UPDATE "transaction" SET deleted_at = NULL WHERE deleted_at IS NOT NULL AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: 所选交易都不在回收站", ErrInvalid)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return expanded, nil
}

// SetTransactionsCategory 批量改分类；categoryID 为 nil 表示清空分类。
func (s *Store) SetTransactionsCategory(ids []int64, categoryID *int64) (int, error) {
	if categoryID != nil {
		if _, err := s.GetCategory(*categoryID); err != nil {
			return 0, fmt.Errorf("%w: 分类 %d 不存在", ErrInvalid, *categoryID)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	placeholders, args := inClause(ids)
	execArgs := append([]any{nullInt64(categoryID)}, args...)
	res, err := tx.Exec(
		`UPDATE "transaction" SET category_id = ? WHERE deleted_at IS NULL AND id IN (`+placeholders+`)`, execArgs...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(n), nil
}

// BatchTagMode 是批量打标签的方式。
const (
	TagModeAdd     = "add"
	TagModeRemove  = "remove"
	TagModeReplace = "replace"
)

// UpdateTransactionsTags 批量增删标签。
//
// 与单笔的「整体替换」不同，批量场景用户通常想的是「把这笔也加上某标签」，
// 所以默认 add；replace 用于「统一改成某组标签」。
func (s *Store) UpdateTransactionsTags(ids []int64, tagIDs []int64, mode string) (int, error) {
	if mode == "" {
		mode = TagModeAdd
	}
	if mode != TagModeAdd && mode != TagModeRemove && mode != TagModeReplace {
		return 0, fmt.Errorf("%w: 未知的批量打标方式 %q", ErrInvalid, mode)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	// 校验标签存在
	for _, tagID := range tagIDs {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM tag WHERE id = ?`, tagID).Scan(&exists); err != nil {
			return 0, err
		}
		if exists == 0 {
			return 0, fmt.Errorf("%w: 标签 %d 不存在", ErrInvalid, tagID)
		}
	}

	affected := 0
	for _, id := range ids {
		var exists int
		if err := tx.QueryRow(
			`SELECT COUNT(*) FROM "transaction" WHERE id = ? AND deleted_at IS NULL`, id).Scan(&exists); err != nil {
			return 0, err
		}
		if exists == 0 {
			continue
		}
		affected++
		if mode == TagModeReplace {
			if _, err := tx.Exec(`DELETE FROM transaction_tag WHERE transaction_id = ?`, id); err != nil {
				return 0, err
			}
		}
		for _, tagID := range tagIDs {
			switch mode {
			case TagModeAdd, TagModeReplace:
				if _, err := tx.Exec(
					`INSERT OR IGNORE INTO transaction_tag (transaction_id, tag_id) VALUES (?, ?)`,
					id, tagID); err != nil {
					return 0, err
				}
			case TagModeRemove:
				if _, err := tx.Exec(
					`DELETE FROM transaction_tag WHERE transaction_id = ? AND tag_id = ?`,
					id, tagID); err != nil {
					return 0, err
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}
