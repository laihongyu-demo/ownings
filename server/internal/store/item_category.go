package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// 物品类目的默认物品类型（需求 7.5.1 / 8.3）。
const (
	ItemTypeAsset      = "asset"
	ItemTypeConsumable = "consumable"
)

// ItemCategory 是物品类目及其建档模板（需求 7.5.1、8.3 category）。
//
// 与交易分类 Category 相互独立（ADR-0008）：这些模板字段只对物品建档有意义。
// 可空字段中，nil 表示「未设置」而不是零值：
// 预期周期/临期天数的 0 没有意义，残值比例 ρ 的 0 则是合法的归零折旧。
type ItemCategory struct {
	ID                    int64
	ParentID              *int64
	Name                  string
	DefaultItemType       string
	DefaultPeriodDays     *int64
	DefaultExpireWarnDays *int64
	ResidualRatio         *float64
	DefaultExpiryTracking bool
	SuggestCreateItem     bool
	CreatedAt             time.Time
}

// CreateItemCategoryInput 是新建物品类目的入参。
type CreateItemCategoryInput struct {
	ParentID              *int64
	Name                  string
	DefaultItemType       string
	DefaultPeriodDays     *int64
	DefaultExpireWarnDays *int64
	ResidualRatio         *float64
	DefaultExpiryTracking bool
	SuggestCreateItem     bool
}

// UpdateItemCategoryInput 是修改物品类目的入参，只更新非 nil 的字段。
//
// Clear* 用于把可空字段显式清回「未设置」；与同名字段的指针同时给出视为非法。
type UpdateItemCategoryInput struct {
	ParentID                   *int64
	ClearParent                bool
	Name                       *string
	DefaultItemType            *string
	DefaultPeriodDays          *int64
	ClearDefaultPeriodDays     bool
	DefaultExpireWarnDays      *int64
	ClearDefaultExpireWarnDays bool
	ResidualRatio              *float64
	ClearResidualRatio         bool
	DefaultExpiryTracking      *bool
	SuggestCreateItem          *bool
}

const itemCategoryColumns = `id, parent_id, name, default_item_type, default_period_days,
	default_expire_warn_days, residual_ratio, default_expiry_tracking, suggest_create_item, created_at`

// ListItemCategories 返回全部物品类目（扁平列表，按创建顺序的 id 排序）。
// 树形结构由调用方按 ParentID 组装。
func (s *Store) ListItemCategories() ([]ItemCategory, error) {
	rows, err := s.db.Query(`SELECT ` + itemCategoryColumns + ` FROM category ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("查询物品类目失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]ItemCategory, 0)
	for rows.Next() {
		c, err := scanItemCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("读取物品类目失败: %w", err)
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历物品类目失败: %w", err)
	}
	return out, nil
}

// GetItemCategory 按 ID 取物品类目。
func (s *Store) GetItemCategory(id int64) (*ItemCategory, error) {
	row := s.db.QueryRow(`SELECT `+itemCategoryColumns+` FROM category WHERE id = ?`, id)
	c, err := scanItemCategory(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取物品类目失败: %w", err)
	}
	return c, nil
}

// CreateItemCategory 新建物品类目（需求 7.5.1：多级类目树 + 模板默认）。
//
// 顶级类目的 ParentID 为 nil；同父级下不允许重名（区分顶级与子级）。
func (s *Store) CreateItemCategory(in CreateItemCategoryInput) (*ItemCategory, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: 类目名称不能为空", ErrInvalid)
	}
	if err := validateItemType(in.DefaultItemType); err != nil {
		return nil, err
	}
	if err := validateItemCategoryNumbers(in.DefaultPeriodDays, in.DefaultExpireWarnDays, in.ResidualRatio); err != nil {
		return nil, err
	}
	if err := s.validateItemCategoryParent(in.ParentID, nil); err != nil {
		return nil, err
	}

	res, err := s.db.Exec(
		`INSERT INTO category (owner_id, parent_id, name, default_item_type,
		     default_period_days, default_expire_warn_days, residual_ratio,
		     default_expiry_tracking, suggest_create_item, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullInt64(in.ParentID), name, in.DefaultItemType,
		nullInt64(in.DefaultPeriodDays), nullInt64(in.DefaultExpireWarnDays), nullFloat64(in.ResidualRatio),
		boolToInt(in.DefaultExpiryTracking), boolToInt(in.SuggestCreateItem),
		time.Now().UTC().Format(timeLayout),
	)
	if err != nil {
		return nil, itemCategoryWriteError(err, "新建物品类目", name)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("读取新建物品类目 ID 失败: %w", err)
	}
	return s.GetItemCategory(id)
}

// UpdateItemCategory 修改物品类目的名称、父级或模板默认值。
//
// 不允许把自己或自己的后代设为父级，避免类目树成环。
func (s *Store) UpdateItemCategory(id int64, in UpdateItemCategoryInput) (*ItemCategory, error) {
	current, err := s.GetItemCategory(id)
	if err != nil {
		return nil, err
	}
	next := *current

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 类目名称不能为空", ErrInvalid)
		}
		next.Name = name
	}
	if in.DefaultItemType != nil {
		if err := validateItemType(*in.DefaultItemType); err != nil {
			return nil, err
		}
		next.DefaultItemType = *in.DefaultItemType
	}
	if in.ParentID != nil && in.ClearParent {
		return nil, fmt.Errorf("%w: 不能同时设置并清空上级类目", ErrInvalid)
	}
	if in.ClearParent {
		next.ParentID = nil
	} else if in.ParentID != nil {
		next.ParentID = in.ParentID
	}
	if in.DefaultPeriodDays != nil && in.ClearDefaultPeriodDays {
		return nil, fmt.Errorf("%w: 不能同时设置并清空预期周期", ErrInvalid)
	}
	if in.ClearDefaultPeriodDays {
		next.DefaultPeriodDays = nil
	} else if in.DefaultPeriodDays != nil {
		next.DefaultPeriodDays = in.DefaultPeriodDays
	}
	if in.DefaultExpireWarnDays != nil && in.ClearDefaultExpireWarnDays {
		return nil, fmt.Errorf("%w: 不能同时设置并清空临期提醒天数", ErrInvalid)
	}
	if in.ClearDefaultExpireWarnDays {
		next.DefaultExpireWarnDays = nil
	} else if in.DefaultExpireWarnDays != nil {
		next.DefaultExpireWarnDays = in.DefaultExpireWarnDays
	}
	if in.ResidualRatio != nil && in.ClearResidualRatio {
		return nil, fmt.Errorf("%w: 不能同时设置并清空残值比例", ErrInvalid)
	}
	if in.ClearResidualRatio {
		next.ResidualRatio = nil
	} else if in.ResidualRatio != nil {
		next.ResidualRatio = in.ResidualRatio
	}
	if in.DefaultExpiryTracking != nil {
		next.DefaultExpiryTracking = *in.DefaultExpiryTracking
	}
	if in.SuggestCreateItem != nil {
		next.SuggestCreateItem = *in.SuggestCreateItem
	}

	if err := validateItemCategoryNumbers(next.DefaultPeriodDays, next.DefaultExpireWarnDays, next.ResidualRatio); err != nil {
		return nil, err
	}
	if err := s.validateItemCategoryParent(next.ParentID, &id); err != nil {
		return nil, err
	}

	if _, err := s.db.Exec(
		`UPDATE category
		    SET parent_id = ?, name = ?, default_item_type = ?,
		        default_period_days = ?, default_expire_warn_days = ?, residual_ratio = ?,
		        default_expiry_tracking = ?, suggest_create_item = ?
		  WHERE id = ?`,
		nullInt64(next.ParentID), next.Name, next.DefaultItemType,
		nullInt64(next.DefaultPeriodDays), nullInt64(next.DefaultExpireWarnDays), nullFloat64(next.ResidualRatio),
		boolToInt(next.DefaultExpiryTracking), boolToInt(next.SuggestCreateItem), id,
	); err != nil {
		return nil, itemCategoryWriteError(err, "更新物品类目", next.Name)
	}
	return s.GetItemCategory(id)
}

// DeleteItemCategory 删除物品类目。
//
// 有子类目时拒绝，不做级联删除；M2-02 引入物品档案后还需检查物品引用。
func (s *Store) DeleteItemCategory(id int64) error {
	var children int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM category WHERE parent_id = ?`, id).Scan(&children); err != nil {
		return fmt.Errorf("检查物品子类目失败: %w", err)
	}
	if children > 0 {
		return fmt.Errorf("%w: 还有 %d 个子类目，请先处理子类目", ErrInvalid, children)
	}
	var items int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE category_id = ?`, id).Scan(&items); err != nil {
		return fmt.Errorf("检查类目下的物品失败: %w", err)
	}
	if items > 0 {
		return fmt.Errorf("%w: 还有 %d 个物品使用该分类，无法删除", ErrInvalid, items)
	}
	res, err := s.db.Exec(`DELETE FROM category WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除物品类目失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("读取物品类目删除结果失败: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// validateItemCategoryParent 检查父级存在且不会让 movingID 的子树成环。
// movingID 为 nil 表示新建，只需检查父级存在。
func (s *Store) validateItemCategoryParent(parentID, movingID *int64) error {
	if parentID == nil {
		return nil
	}
	seen := make(map[int64]bool)
	cur := *parentID
	for {
		if movingID != nil && cur == *movingID {
			return fmt.Errorf("%w: 上级类目不能是自己或自己的后代", ErrInvalid)
		}
		if seen[cur] {
			return fmt.Errorf("%w: 类目父子链存在循环引用", ErrInvalid)
		}
		seen[cur] = true

		var parent sql.NullInt64
		err := s.db.QueryRow(`SELECT parent_id FROM category WHERE id = ?`, cur).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: 上级类目 %d 不存在", ErrInvalid, cur)
		}
		if err != nil {
			return fmt.Errorf("检查上级类目失败: %w", err)
		}
		if !parent.Valid {
			return nil
		}
		cur = parent.Int64
	}
}

func validateItemType(t string) error {
	if t != ItemTypeAsset && t != ItemTypeConsumable {
		return fmt.Errorf("%w: 物品类型只能是 asset 或 consumable", ErrInvalid)
	}
	return nil
}

func validateItemCategoryNumbers(periodDays, warnDays *int64, ratio *float64) error {
	if periodDays != nil && *periodDays <= 0 {
		return fmt.Errorf("%w: 预期周期必须是正整数天数，或留空", ErrInvalid)
	}
	if warnDays != nil && *warnDays <= 0 {
		return fmt.Errorf("%w: 临期提醒天数必须是正整数天数，或留空", ErrInvalid)
	}
	if ratio != nil {
		r := *ratio
		if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 || r > 1 {
			return fmt.Errorf("%w: 残值比例 ρ 必须在 0 到 1 之间（0 合法）", ErrInvalid)
		}
	}
	return nil
}

func itemCategoryWriteError(err error, action, name string) error {
	if strings.Contains(err.Error(), "UNIQUE") {
		return fmt.Errorf("%w: 同级下已存在同名类目 %q", ErrInvalid, name)
	}
	return fmt.Errorf("%s失败: %w", action, err)
}

func scanItemCategory(r rowScanner) (*ItemCategory, error) {
	var (
		c                      ItemCategory
		parentID, period, warn sql.NullInt64
		ratio                  sql.NullFloat64
		tracking, suggest      int
		createdAt              string
	)
	if err := r.Scan(
		&c.ID, &parentID, &c.Name, &c.DefaultItemType,
		&period, &warn, &ratio, &tracking, &suggest, &createdAt,
	); err != nil {
		return nil, err
	}
	c.ParentID = fromNullInt64(parentID)
	c.DefaultPeriodDays = fromNullInt64(period)
	c.DefaultExpireWarnDays = fromNullInt64(warn)
	if ratio.Valid {
		v := ratio.Float64
		c.ResidualRatio = &v
	}
	c.DefaultExpiryTracking = tracking == 1
	c.SuggestCreateItem = suggest == 1
	t, err := time.Parse(timeLayout, createdAt)
	if err != nil {
		return nil, fmt.Errorf("解析物品类目创建时间 %q 失败: %w", createdAt, err)
	}
	c.CreatedAt = t
	return &c, nil
}

func nullFloat64(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
