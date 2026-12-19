package store

import (
	"fmt"
	"strings"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/adapter"
)

// AccountMapRule 是导入时的账户分流规则（09 文档 5.4）。
//
// 一条规则：记录的商品名或商户包含关键词 → 落到指定子账户。
// 未命中任何规则的记录落到分组的默认账户。
type AccountMapRule struct {
	ID              int64
	GroupID         int64
	Keyword         string
	TargetAccountID int64
	Priority        int
}

// ListAccountMapRules 列出某分组的规则（按优先级降序）。
func (s *Store) ListAccountMapRules(groupID int64) ([]AccountMapRule, error) {
	rows, err := s.db.Query(
		`SELECT id, group_id, keyword, target_account_id, priority
		   FROM account_map_rule WHERE group_id = ? ORDER BY priority DESC, id`, groupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []AccountMapRule
	for rows.Next() {
		var r AccountMapRule
		if err := rows.Scan(&r.ID, &r.GroupID, &r.Keyword, &r.TargetAccountID, &r.Priority); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateAccountMapRule 新建分流规则。
func (s *Store) CreateAccountMapRule(groupID, targetAccountID int64, keyword string, priority int) (*AccountMapRule, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("%w: 关键词不能为空", ErrInvalid)
	}
	if _, err := s.GetAccountGroup(groupID); err != nil {
		return nil, fmt.Errorf("%w: 分组 %d 不存在", ErrInvalid, groupID)
	}
	acc, err := s.GetAccount(targetAccountID)
	if err != nil {
		return nil, fmt.Errorf("%w: 账户 %d 不存在", ErrInvalid, targetAccountID)
	}
	if acc.GroupID == nil || *acc.GroupID != groupID {
		return nil, fmt.Errorf("%w: 账户「%s」不在该分组里", ErrInvalid, acc.Name)
	}

	res, err := s.db.Exec(
		`INSERT INTO account_map_rule (owner_id, group_id, keyword, target_account_id, priority, created_at)
		 VALUES (1, ?, ?, ?, ?, ?)`,
		groupID, keyword, targetAccountID, priority, time.Now().UTC().Format(timeLayout))
	if err != nil {
		return nil, fmt.Errorf("新建分流规则失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &AccountMapRule{
		ID: id, GroupID: groupID, Keyword: keyword,
		TargetAccountID: targetAccountID, Priority: priority,
	}, nil
}

// DeleteAccountMapRule 删除分流规则。
func (s *Store) DeleteAccountMapRule(id int64) error {
	res, err := s.db.Exec(`DELETE FROM account_map_rule WHERE id = ?`, id)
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

// SetGroupDefaultAccount 设置分组的默认账户；accountID 为 nil 表示清除。
func (s *Store) SetGroupDefaultAccount(groupID int64, accountID *int64) error {
	if accountID != nil {
		acc, err := s.GetAccount(*accountID)
		if err != nil {
			return fmt.Errorf("%w: 账户 %d 不存在", ErrInvalid, *accountID)
		}
		if acc.GroupID == nil || *acc.GroupID != groupID {
			return fmt.Errorf("%w: 账户「%s」不在该分组里", ErrInvalid, acc.Name)
		}
	}
	res, err := s.db.Exec(
		`UPDATE account_group SET default_account_id = ? WHERE id = ?`, nullInt64(accountID), groupID)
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

// RouteGroupRecords 为一批记录算出各自应落到的账户。
//
// 规则：对每条记录，按优先级取第一条命中的规则（匹配 raw_description 或 merchant
// 是否包含关键词）；未命中则落到分组的默认账户。
func (s *Store) RouteGroupRecords(groupID int64, records []adapter.Record) ([]int64, error) {
	g, err := s.GetAccountGroup(groupID)
	if err != nil {
		return nil, err
	}
	if g.DefaultAccountID == nil {
		return nil, fmt.Errorf("%w: 分组「%s」还没有设置默认账户，无法按组导入", ErrInvalid, g.Name)
	}
	rules, err := s.ListAccountMapRules(groupID)
	if err != nil {
		return nil, err
	}

	out := make([]int64, len(records))
	for i, rec := range records {
		haystack := strings.ToLower(rec.RawDescription + "\x00" + rec.Merchant)
		target := *g.DefaultAccountID
		for _, rule := range rules {
			if strings.Contains(haystack, strings.ToLower(rule.Keyword)) {
				target = rule.TargetAccountID
				break // 已按优先级排序，第一条命中的即最高优
			}
		}
		out[i] = target
	}
	return out, nil
}

// GroupAccounts 返回组内全部账户（按 id 升序）。
func (s *Store) GroupAccounts(groupID int64) ([]Account, error) {
	rows, err := s.db.Query(
		`SELECT id, owner_id, name, type, currency, opening_balance, opening_date, description,
		        group_id, billing_day, due_day, balance_mode, is_active, created_at
		   FROM account WHERE group_id = ? ORDER BY id`, groupID)
	if err != nil {
		return nil, err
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
