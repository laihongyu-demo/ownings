package store

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Category 是交易分类（ADR-0008）。
//
// Kind 区分收入类与支出类：「餐饮」是支出，「工资」是收入，
// 混在一张清单里用户没法选。
type Category struct {
	ID        int64
	ParentID  *int64
	Name      string
	Kind      string // expense | income
	SortOrder int64
}

// CreateCategory 新建分类。kind 为空时按支出类处理。
func (s *Store) CreateCategory(name string, parentID *int64, kind string) (*Category, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: 分类名不能为空", ErrInvalid)
	}
	if kind == "" {
		kind = "expense"
	}
	if kind != "expense" && kind != "income" {
		return nil, fmt.Errorf("%w: 分类类型只能是 expense 或 income", ErrInvalid)
	}
	if parentID != nil {
		var exists int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM transaction_category WHERE id = ?`, *parentID).Scan(&exists); err != nil {
			return nil, err
		}
		if exists == 0 {
			return nil, fmt.Errorf("%w: 上级分类 %d 不存在", ErrInvalid, *parentID)
		}
	}
	res, err := s.db.Exec(
		`INSERT INTO transaction_category (owner_id, parent_id, name, kind, created_at) VALUES (1, ?, ?, ?, ?)`,
		nullInt64(parentID), name, kind, time.Now().UTC().Format(timeLayout))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("%w: 同级下已存在同名分类 %q", ErrInvalid, name)
		}
		return nil, fmt.Errorf("新建分类失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetCategory(id)
}

// GetCategory 按 ID 取分类。
func (s *Store) GetCategory(id int64) (*Category, error) {
	row := s.db.QueryRow(`SELECT id, parent_id, name, kind, sort_order FROM transaction_category WHERE id = ?`, id)
	c, err := scanCategory(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// ListCategories 返回全部分类（按父级、排序）。
func (s *Store) ListCategories() ([]Category, error) {
	rows, err := s.db.Query(
		`SELECT id, parent_id, name, kind, sort_order FROM transaction_category ORDER BY kind, sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Category
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// DeleteCategory 删除分类。仍有交易或规则引用时拒绝，避免产生悬空外键。
func (s *Store) DeleteCategory(id int64) error {
	var children int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM transaction_category WHERE parent_id = ?`, id).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return fmt.Errorf("%w: 还有 %d 个子分类，请先处理子分类", ErrInvalid, children)
	}

	var used int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM "transaction" WHERE category_id = ?`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%w: 还有 %d 笔交易使用该分类，无法删除", ErrInvalid, used)
	}
	var rules int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM classify_rule WHERE category_id = ?`, id).Scan(&rules); err != nil {
		return err
	}
	if rules > 0 {
		return fmt.Errorf("%w: 还有 %d 条分类规则指向该分类，无法删除", ErrInvalid, rules)
	}
	res, err := s.db.Exec(`DELETE FROM transaction_category WHERE id = ?`, id)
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

func scanCategory(r rowScanner) (*Category, error) {
	var (
		c        Category
		parentID sql.NullInt64
	)
	if err := r.Scan(&c.ID, &parentID, &c.Name, &c.Kind, &c.SortOrder); err != nil {
		return nil, err
	}
	c.ParentID = fromNullInt64(parentID)
	return &c, nil
}

// ---------- 分类规则（需求 8.2 classify_rule） ----------

// RuleMatchType 是规则匹配方式。
type RuleMatchType string

const (
	RuleMerchantContains RuleMatchType = "merchant_contains"
	RuleAmountRange      RuleMatchType = "amount_range"
	RuleAccount          RuleMatchType = "account"
)

// Rule 是一条自动化分类规则。
type Rule struct {
	ID         int64
	MatchType  RuleMatchType
	MatchValue string
	CategoryID int64
	Priority   int64
	Enabled    bool
}

// CreateRuleInput 是新建规则入参。
type CreateRuleInput struct {
	MatchType  RuleMatchType
	MatchValue string
	CategoryID int64
	Priority   int64
}

// CreateRule 新建分类规则。
func (s *Store) CreateRule(in CreateRuleInput) (*Rule, error) {
	if in.CategoryID <= 0 {
		return nil, fmt.Errorf("%w: 必须指定分类", ErrInvalid)
	}
	if _, err := s.GetCategory(in.CategoryID); err != nil {
		return nil, fmt.Errorf("%w: 分类 %d 不存在", ErrInvalid, in.CategoryID)
	}
	value := strings.TrimSpace(in.MatchValue)
	switch in.MatchType {
	case RuleMerchantContains:
		if value == "" {
			return nil, fmt.Errorf("%w: 商家关键词不能为空", ErrInvalid)
		}
	case RuleAmountRange:
		if _, _, err := parseAmountRange(value); err != nil {
			return nil, err
		}
	case RuleAccount:
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return nil, fmt.Errorf("%w: 账户规则的值必须是账户 ID", ErrInvalid)
		}
	default:
		return nil, fmt.Errorf("%w: 未知匹配方式 %q", ErrInvalid, in.MatchType)
	}

	res, err := s.db.Exec(
		`INSERT INTO classify_rule (owner_id, match_type, match_value, category_id, priority, enabled)
		 VALUES (1, ?, ?, ?, ?, 1)`,
		string(in.MatchType), value, in.CategoryID, in.Priority)
	if err != nil {
		return nil, fmt.Errorf("新建规则失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetRule(id)
}

// GetRule 按 ID 取规则。
func (s *Store) GetRule(id int64) (*Rule, error) {
	row := s.db.QueryRow(
		`SELECT id, match_type, match_value, category_id, priority, enabled FROM classify_rule WHERE id = ?`, id)
	r, err := scanRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// ListRules 返回全部规则，按优先级降序（数值越大越先匹配）。
func (s *Store) ListRules() ([]Rule, error) {
	rows, err := s.db.Query(
		`SELECT id, match_type, match_value, category_id, priority, enabled
		   FROM classify_rule ORDER BY priority DESC, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []Rule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// DeleteRule 删除规则。
func (s *Store) DeleteRule(id int64) error {
	res, err := s.db.Exec(`DELETE FROM classify_rule WHERE id = ?`, id)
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

func scanRule(r rowScanner) (*Rule, error) {
	var (
		rule    Rule
		mt      string
		enabled int
	)
	if err := r.Scan(&rule.ID, &mt, &rule.MatchValue, &rule.CategoryID, &rule.Priority, &enabled); err != nil {
		return nil, err
	}
	rule.MatchType = RuleMatchType(mt)
	rule.Enabled = enabled == 1
	return &rule, nil
}

// parseAmountRange 解析 "1000-5000"（单位：分）。
func parseAmountRange(s string) (min, max int64, err error) {
	left, right, ok := strings.Cut(s, "-")
	if !ok {
		return 0, 0, fmt.Errorf("%w: 金额区间格式应为 最小-最大（单位：分）", ErrInvalid)
	}
	min, err = strconv.ParseInt(strings.TrimSpace(left), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: 金额区间下限非法", ErrInvalid)
	}
	max, err = strconv.ParseInt(strings.TrimSpace(right), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: 金额区间上限非法", ErrInvalid)
	}
	if min > max {
		return 0, 0, fmt.Errorf("%w: 金额区间下限大于上限", ErrInvalid)
	}
	return min, max, nil
}

func (r Rule) matches(tx Transaction) bool {
	if !r.Enabled {
		return false
	}
	switch r.MatchType {
	case RuleMerchantContains:
		return strings.Contains(tx.Merchant, r.MatchValue)
	case RuleAmountRange:
		min, max, err := parseAmountRange(r.MatchValue)
		if err != nil {
			return false
		}
		return tx.Amount >= min && tx.Amount <= max
	case RuleAccount:
		id, err := strconv.ParseInt(r.MatchValue, 10, 64)
		if err != nil {
			return false
		}
		return tx.AccountID == id
	}
	return false
}

// ApplyRules 给未分类的交易套用规则，返回归类条数。
//
// 只处理 category_id 为空的交易：用户手工改过的分类不会被规则覆盖
// （需求 7.1.5 的「记住规则」是显式动作，不该被自动逻辑反向覆写）。
func (s *Store) ApplyRules() (int, error) {
	rules, err := s.ListRules()
	if err != nil {
		return 0, err
	}
	if len(rules) == 0 {
		return 0, nil
	}
	// ListRules 已按 priority 降序，先匹配者胜出。
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority > rules[j].Priority })

	rows, err := s.db.Query(
		transactionColumns + ` WHERE category_id IS NULL AND deleted_at IS NULL`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	type pending struct {
		id       int64
		category int64
	}
	var updates []pending
	for rows.Next() {
		tx, err := scanTransaction(rows)
		if err != nil {
			return 0, err
		}
		for _, rule := range rules {
			if rule.matches(*tx) {
				updates = append(updates, pending{id: tx.ID, category: rule.CategoryID})
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	_ = rows.Close()

	if len(updates) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, u := range updates {
		if _, err := tx.Exec(`UPDATE "transaction" SET category_id = ? WHERE id = ?`, u.category, u.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(updates), nil
}

// SetTransactionCategory 手工归类一笔交易。
//
// rememberKeyword 非空时同时创建一条「商家名包含该关键词」的规则，
// 形成需求 7.1.5 说的学习闭环。规则只影响**后续**未分类的交易，不回溯已有分类。
func (s *Store) SetTransactionCategory(txID, categoryID int64, rememberKeyword string) error {
	if _, err := s.GetCategory(categoryID); err != nil {
		return fmt.Errorf("%w: 分类 %d 不存在", ErrInvalid, categoryID)
	}
	res, err := s.db.Exec(
		`UPDATE "transaction" SET category_id = ? WHERE id = ? AND deleted_at IS NULL`, categoryID, txID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: 交易 %d 不存在或已删除", ErrNotFound, txID)
	}

	// 退款沿用原单分类：原单归类后，它名下的退款单跟着归到同一分类。
	if _, err := s.db.Exec(
		`UPDATE "transaction" SET category_id = ? WHERE refund_of = ? AND deleted_at IS NULL`,
		categoryID, txID,
	); err != nil {
		return fmt.Errorf("同步退款分类失败: %w", err)
	}

	if kw := strings.TrimSpace(rememberKeyword); kw != "" {
		if _, err := s.CreateRule(CreateRuleInput{
			MatchType:  RuleMerchantContains,
			MatchValue: kw,
			CategoryID: categoryID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ---------- 统计（需求 7.1.5） ----------

// CategoryBreakdown 是分类维度的收支。
type CategoryBreakdown struct {
	CategoryID *int64
	Name       string
	ParentID   *int64
	RootID     *int64 // 顶层祖先（自身即顶层时等于 CategoryID）
	Income     int64
	Expense    int64
	Gross      int64 // 冲减前的支出毛额
}

// MonthBreakdown 是月份维度的收支。
type MonthBreakdown struct {
	Month   string // YYYY-MM（本地时区）
	Income  int64
	Expense int64
	Gross   int64
}

// Summary 是一次统计的结果。
type Summary struct {
	Income       int64
	Expense      int64
	GrossExpense int64 // 冲减前的支出毛额（退款不冲减）
	ByCategory   []CategoryBreakdown
	ByMonth      []MonthBreakdown
}

// StatsSummary 汇总区间内收支，并按分类与月份拆分。
//
// 口径与 SumForStatistics 一致：软删除、被标重复、转账三处都不计入收支；
// neutral 方向同样不计入。
func (s *Store) StatsSummary(from, to time.Time, accountID *int64) (Summary, error) {
	where := []string{
		"t.deleted_at IS NULL",
		"t.duplicate_of IS NULL",
		"t.transfer_pair_id IS NULL",
		"t.occur_date >= ?", "t.occur_date <= ?",
	}
	args := []any{from.UTC().Format(timeLayout), to.UTC().Format(timeLayout)}
	if accountID != nil {
		where = append(where, "t.account_id = ?")
		args = append(args, *accountID)
	}

	// 退款行自身通常没有分类：用 JOIN 直接取原支出的分类，
	// 避免在遍历 rows 时再发查询（单连接下会自我死锁）。
	query := `SELECT COALESCE(t.category_id, o.category_id), c.name,
	                 t.direction, t.amount, t.occur_date, t.refund_of
	            FROM "transaction" t
	            LEFT JOIN "transaction" o ON o.id = t.refund_of
	            LEFT JOIN transaction_category c ON c.id = COALESCE(t.category_id, o.category_id)
	           WHERE ` + strings.Join(where, " AND ")

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return Summary{}, fmt.Errorf("统计查询失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	catAgg := map[string]*CategoryBreakdown{}
	monthAgg := map[string]*MonthBreakdown{}
	out := Summary{}

	for rows.Next() {
		var (
			categoryID sql.NullInt64
			catName    sql.NullString
			direction  string
			amount     int64
			occurStr   string
			refundOf   sql.NullInt64
		)
		if err := rows.Scan(&categoryID, &catName, &direction, &amount, &occurStr, &refundOf); err != nil {
			return Summary{}, err
		}
		occur, err := time.Parse(timeLayout, occurStr)
		if err != nil {
			continue
		}
		// 月份按**本地时区**归集：库里存 UTC，若直接用 SQL 截取会出现
		// 「月初凌晨的交易被算到上个月」的错误（ADR-0005 的已知代价）。
		month := occur.In(time.Local).Format("2006-01")

		name := "未分类"
		var cid *int64
		if categoryID.Valid {
			cid = &categoryID.Int64
			if catName.Valid && catName.String != "" {
				name = catName.String
			}
		}
		key := name
		if cid != nil {
			key = fmt.Sprintf("#%d", *cid)
		}
		cb := catAgg[key]
		if cb == nil {
			cb = &CategoryBreakdown{CategoryID: cid, Name: name}
			catAgg[key] = cb
		}

		mb := monthAgg[month]
		if mb == nil {
			mb = &MonthBreakdown{Month: month}
			monthAgg[month] = mb
		}

		// 退款是收入方向但**不是收入**，而是对支出的冲减（业主裁决 2026-12-14）。
		isRefund := refundOf.Valid
		switch Direction(direction) {
		case DirIncome:
			if isRefund {
				out.Expense -= amount
				cb.Expense -= amount
				mb.Expense -= amount
				continue
			}
			out.Income += amount
			cb.Income += amount
			mb.Income += amount
		case DirExpense:
			out.Expense += amount
			out.GrossExpense += amount
			cb.Expense += amount
			cb.Gross += amount
			mb.Expense += amount
			mb.Gross += amount
		}
	}
	if err := rows.Err(); err != nil {
		return Summary{}, err
	}

	for _, cb := range catAgg {
		out.ByCategory = append(out.ByCategory, *cb)
	}

	// 补上父级链：统计页要按父级汇总展示，并支持下钻到子级。
	if err := s.fillCategoryAncestry(out.ByCategory); err != nil {
		return Summary{}, err
	}

	sort.Slice(out.ByCategory, func(i, j int) bool {
		// 支出大的排前面；同额按名称
		if out.ByCategory[i].Expense != out.ByCategory[j].Expense {
			return out.ByCategory[i].Expense > out.ByCategory[j].Expense
		}
		return out.ByCategory[i].Name < out.ByCategory[j].Name
	})

	for _, mb := range monthAgg {
		out.ByMonth = append(out.ByMonth, *mb)
	}
	sort.Slice(out.ByMonth, func(i, j int) bool { return out.ByMonth[i].Month < out.ByMonth[j].Month })

	return out, nil
}

// fillCategoryAncestry 为每个分类结果补 ParentID 与 RootID（顶层祖先）。
//
// 返回的是指向同一数组元素的指针，因此修改会反映到调用方的切片里。
func (s *Store) fillCategoryAncestry(rows []CategoryBreakdown) error {
	cats, err := s.ListCategories()
	if err != nil {
		return err
	}
	parent := make(map[int64]*int64, len(cats))
	for _, c := range cats {
		parent[c.ID] = c.ParentID
	}

	rootOf := func(id int64) int64 {
		cur := id
		// 防御成环：最多走 64 层
		for i := 0; i < 64; i++ {
			p := parent[cur]
			if p == nil {
				return cur
			}
			cur = *p
		}
		return cur
	}

	for i := range rows {
		if rows[i].CategoryID == nil {
			continue // 未分类
		}
		id := *rows[i].CategoryID
		rows[i].ParentID = parent[id]
		root := rootOf(id)
		rows[i].RootID = &root
	}
	return nil
}
