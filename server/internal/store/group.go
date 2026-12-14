package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// AccountGroup 是账户分组（ADR-0010）。
//
// 分组只是展示与汇总维度：每个账户仍然独立持有余额，
// 组内转账在合计里自动抵消，不需要任何特殊处理。
type AccountGroup struct {
	ID               int64
	Name             string
	Kind             string // platform | bank | custom
	SortOrder        int64
	DefaultAccountID *int64 // 导入时未命中规则的记录落到这里（09 文档 5.4）
}

// CreateAccountGroup 新建分组。
func (s *Store) CreateAccountGroup(name, kind string) (*AccountGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: 分组名不能为空", ErrInvalid)
	}
	switch kind {
	case "platform", "bank", "custom":
	case "":
		kind = "custom"
	default:
		return nil, fmt.Errorf("%w: 分组类型只能是 platform / bank / custom", ErrInvalid)
	}

	res, err := s.db.Exec(
		`INSERT INTO account_group (owner_id, name, kind, created_at) VALUES (1, ?, ?, ?)`,
		name, kind, time.Now().UTC().Format(timeLayout))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("%w: 已存在同名分组 %q", ErrInvalid, name)
		}
		return nil, fmt.Errorf("新建分组失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetAccountGroup(id)
}

// GetAccountGroup 按 ID 取分组。
func (s *Store) GetAccountGroup(id int64) (*AccountGroup, error) {
	row := s.db.QueryRow(
		`SELECT id, name, kind, sort_order, default_account_id FROM account_group WHERE id = ?`, id)
	g, err := scanAccountGroup(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

// ListAccountGroups 返回全部分组。
func (s *Store) ListAccountGroups() ([]AccountGroup, error) {
	rows, err := s.db.Query(
		`SELECT id, name, kind, sort_order, default_account_id FROM account_group ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []AccountGroup
	for rows.Next() {
		g, err := scanAccountGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// UpdateAccountGroup 改分组名称与类型。
func (s *Store) UpdateAccountGroup(id int64, name, kind *string) (*AccountGroup, error) {
	current, err := s.GetAccountGroup(id)
	if err != nil {
		return nil, err
	}
	newName := current.Name
	if name != nil {
		newName = strings.TrimSpace(*name)
		if newName == "" {
			return nil, fmt.Errorf("%w: 分组名不能为空", ErrInvalid)
		}
	}
	newKind := current.Kind
	if kind != nil && *kind != "" {
		switch *kind {
		case "platform", "bank", "custom":
			newKind = *kind
		default:
			return nil, fmt.Errorf("%w: 分组类型只能是 platform / bank / custom", ErrInvalid)
		}
	}
	if _, err := s.db.Exec(
		`UPDATE account_group SET name = ?, kind = ? WHERE id = ?`, newName, newKind, id); err != nil {
		return nil, fmt.Errorf("更新分组失败: %w", err)
	}
	return s.GetAccountGroup(id)
}

// DeleteAccountGroup 删除分组。组内还有账户时拒绝，避免账户变成孤儿。
func (s *Store) DeleteAccountGroup(id int64) error {
	var used int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM account WHERE group_id = ?`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%w: 分组下还有 %d 个账户，请先移出或删除", ErrInvalid, used)
	}
	res, err := s.db.Exec(`DELETE FROM account_group WHERE id = ?`, id)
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

// SetAccountGroup 把账户归入某个分组；groupID 为 nil 表示移出分组。
func (s *Store) SetAccountGroup(accountID int64, groupID *int64) error {
	if groupID != nil {
		var exists int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM account_group WHERE id = ?`, *groupID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return fmt.Errorf("%w: 分组 %d 不存在", ErrInvalid, *groupID)
		}
	}
	res, err := s.db.Exec(`UPDATE account SET group_id = ? WHERE id = ?`, nullInt64(groupID), accountID)
	if err != nil {
		return fmt.Errorf("设置账户分组失败: %w", err)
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

func scanAccountGroup(r rowScanner) (*AccountGroup, error) {
	var g AccountGroup
	var def sql.NullInt64
	if err := r.Scan(&g.ID, &g.Name, &g.Kind, &g.SortOrder, &def); err != nil {
		return nil, err
	}
	g.DefaultAccountID = fromNullInt64(def)
	return &g, nil
}
