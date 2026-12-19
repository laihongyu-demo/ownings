package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Tag 是交易标签（业主 2026-12-14 新增需求）。
//
// 与分类的区别：分类只能有一个且参与统计；标签可以有多个且**不参与任何统计或预算**，
// 只作为跨维度筛选。
type Tag struct {
	ID   int64
	Name string
}

// CreateTag 新建标签；同名已存在时直接返回已有的（打标签是高频动作，不该因重名报错）。
func (s *Store) CreateTag(name string) (*Tag, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: 标签名不能为空", ErrInvalid)
	}
	if len([]rune(name)) > 20 {
		return nil, fmt.Errorf("%w: 标签名不能超过 20 个字", ErrInvalid)
	}

	if existing, err := s.findTagByName(name); err == nil {
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	res, err := s.db.Exec(
		`INSERT INTO tag (owner_id, name, created_at) VALUES (1, ?, ?)`,
		name, time.Now().UTC().Format(timeLayout))
	if err != nil {
		return nil, fmt.Errorf("新建标签失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Tag{ID: id, Name: name}, nil
}

func (s *Store) findTagByName(name string) (*Tag, error) {
	var t Tag
	err := s.db.QueryRow(`SELECT id, name FROM tag WHERE owner_id = 1 AND name = ?`, name).
		Scan(&t.ID, &t.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListTags 返回全部标签，按名称排序。
func (s *Store) ListTags() ([]Tag, error) {
	rows, err := s.db.Query(`SELECT id, name FROM tag WHERE owner_id = 1 ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Tag{}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteTag 删除标签；关联关系由外键 ON DELETE CASCADE 一并清除。
func (s *Store) DeleteTag(id int64) error {
	res, err := s.db.Exec(`DELETE FROM tag WHERE id = ?`, id)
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

// SetTransactionTags 用给定集合替换某笔交易的全部标签。
//
// 采用"整体替换"而不是增删：前端拿到完整勾选状态，一次请求即可，避免并发下的半更新。
func (s *Store) SetTransactionTags(txID int64, tagIDs []int64) error {
	if _, err := s.GetTransaction(txID); err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM transaction_tag WHERE transaction_id = ?`, txID); err != nil {
		return err
	}
	for _, tid := range tagIDs {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM tag WHERE id = ?`, tid).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return fmt.Errorf("%w: 标签 %d 不存在", ErrInvalid, tid)
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO transaction_tag (transaction_id, tag_id) VALUES (?, ?)`, txID, tid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TagsForTransactions 批量取多笔交易的标签，避免列表页 N+1 查询。
func (s *Store) TagsForTransactions(txIDs []int64) (map[int64][]Tag, error) {
	out := make(map[int64][]Tag, len(txIDs))
	if len(txIDs) == 0 {
		return out, nil
	}

	placeholders := strings.Repeat("?,", len(txIDs))
	placeholders = strings.TrimSuffix(placeholders, ",")
	args := make([]any, 0, len(txIDs))
	for _, id := range txIDs {
		args = append(args, id)
	}

	rows, err := s.db.Query(
		`SELECT tt.transaction_id, t.id, t.name
		   FROM transaction_tag tt JOIN tag t ON t.id = tt.tag_id
		  WHERE tt.transaction_id IN (`+placeholders+`)
		  ORDER BY t.name`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var txID int64
		var t Tag
		if err := rows.Scan(&txID, &t.ID, &t.Name); err != nil {
			return nil, err
		}
		out[txID] = append(out[txID], t)
	}
	return out, rows.Err()
}
