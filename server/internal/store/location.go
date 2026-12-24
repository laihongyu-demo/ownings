package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	minStocktakeCycleDays = 1
	maxStocktakeCycleDays = 3650
)

// Location 是位置树中的一个节点（需求 7.5.5、8.3 location）。
//
// StocktakeCycleDays 为 nil 表示跟随全局；有值时是独立的盘点周期（天）。
// LocationCode 为空串表示未设置；非空时全局唯一，供后续位置标签打印/扫码使用。
type Location struct {
	ID                 int64
	ParentID           *int64
	Name               string
	Note               string
	LocationCode       string
	StocktakeCycleDays *int64
	CreatedAt          time.Time
}

// CreateLocationInput 是新建位置的入参。
type CreateLocationInput struct {
	ParentID           *int64
	Name               string
	Note               string
	LocationCode       string
	StocktakeCycleDays *int64
}

// UpdateLocationInput 是修改位置的入参，只更新非 nil 的字段。
//
// ClearParent / ClearStocktakeCycleDays 用于把可空字段显式清回空 / NULL；
// 与对应指针同时给出视为非法。
type UpdateLocationInput struct {
	ParentID                *int64
	ClearParent             bool
	Name                    *string
	Note                    *string
	LocationCode            *string
	StocktakeCycleDays      *int64
	ClearStocktakeCycleDays bool
}

const locationColumns = `id, parent_id, name, note, location_code, stocktake_cycle_days, created_at`

// ListLocations 返回全部位置（扁平列表，按 id 升序）；树形由调用方按 ParentID 组装。
func (s *Store) ListLocations() ([]Location, error) {
	rows, err := s.db.Query(`SELECT ` + locationColumns + ` FROM location ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("查询位置失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Location, 0)
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, fmt.Errorf("读取位置失败: %w", err)
		}
		out = append(out, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历位置失败: %w", err)
	}
	return out, nil
}

// GetLocation 按 ID 取位置。
func (s *Store) GetLocation(id int64) (*Location, error) {
	row := s.db.QueryRow(`SELECT `+locationColumns+` FROM location WHERE id = ?`, id)
	l, err := scanLocation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取位置失败: %w", err)
	}
	return l, nil
}

// CreateLocation 新建位置（需求 7.5.5：多级位置树、备注、位置码、独立盘点周期）。
func (s *Store) CreateLocation(in CreateLocationInput) (*Location, error) {
	name, note, code, err := normalizeLocationFields(in.Name, in.Note, in.LocationCode)
	if err != nil {
		return nil, err
	}
	if err := validateStocktakeCycleDays(in.StocktakeCycleDays); err != nil {
		return nil, err
	}
	if err := s.validateLocationParent(in.ParentID, nil); err != nil {
		return nil, err
	}
	if err := s.validateLocationCode(code, nil); err != nil {
		return nil, err
	}

	res, err := s.db.Exec(
		`INSERT INTO location (owner_id, parent_id, name, note, location_code, stocktake_cycle_days, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?)`,
		nullInt64(in.ParentID), name, note, code, nullInt64(in.StocktakeCycleDays),
		time.Now().UTC().Format(timeLayout),
	)
	if err != nil {
		return nil, locationWriteError(err, name, code)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("读取新建位置 ID 失败: %w", err)
	}
	return s.GetLocation(id)
}

// UpdateLocation 修改位置的名称、父级、备注、位置码或盘点周期。
//
// 不允许把自己或自己的后代设为父级，避免位置树成环。
func (s *Store) UpdateLocation(id int64, in UpdateLocationInput) (*Location, error) {
	current, err := s.GetLocation(id)
	if err != nil {
		return nil, err
	}
	next := *current

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 位置名称不能为空", ErrInvalid)
		}
		next.Name = name
	}
	if in.Note != nil {
		next.Note = strings.TrimSpace(*in.Note)
	}
	if in.LocationCode != nil {
		next.LocationCode = strings.TrimSpace(*in.LocationCode)
	}
	if in.ParentID != nil && in.ClearParent {
		return nil, fmt.Errorf("%w: 不能同时设置并清空上级位置", ErrInvalid)
	}
	if in.ClearParent {
		next.ParentID = nil
	} else if in.ParentID != nil {
		next.ParentID = in.ParentID
	}
	if in.StocktakeCycleDays != nil && in.ClearStocktakeCycleDays {
		return nil, fmt.Errorf("%w: 不能同时设置并清空盘点周期", ErrInvalid)
	}
	if in.ClearStocktakeCycleDays {
		next.StocktakeCycleDays = nil
	} else if in.StocktakeCycleDays != nil {
		next.StocktakeCycleDays = in.StocktakeCycleDays
	}

	if err := validateStocktakeCycleDays(next.StocktakeCycleDays); err != nil {
		return nil, err
	}
	if err := s.validateLocationParent(next.ParentID, &id); err != nil {
		return nil, err
	}
	if err := s.validateLocationCode(next.LocationCode, &id); err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(
		`UPDATE location
		    SET parent_id = ?, name = ?, note = ?, location_code = ?, stocktake_cycle_days = ?
		  WHERE id = ?`,
		nullInt64(next.ParentID), next.Name, next.Note, next.LocationCode,
		nullInt64(next.StocktakeCycleDays), id,
	); err != nil {
		return nil, locationWriteError(err, next.Name, next.LocationCode)
	}
	return s.GetLocation(id)
}

// DeleteLocation 删除位置。
//
// 有子位置时拒绝，不做级联删除；M2-02 引入物品档案后还需检查物品引用。
func (s *Store) DeleteLocation(id int64) error {
	var children int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM location WHERE parent_id = ?`, id).Scan(&children); err != nil {
		return fmt.Errorf("检查子位置失败: %w", err)
	}
	if children > 0 {
		return fmt.Errorf("%w: 还有 %d 个子位置，请先处理子位置", ErrInvalid, children)
	}
	var items int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE location_id = ?`, id).Scan(&items); err != nil {
		return fmt.Errorf("检查位置下的物品失败: %w", err)
	}
	if items > 0 {
		return fmt.Errorf("%w: 还有 %d 个物品使用该位置，无法删除", ErrInvalid, items)
	}
	res, err := s.db.Exec(`DELETE FROM location WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除位置失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("读取位置删除结果失败: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func normalizeLocationFields(name, note, code string) (string, string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", "", fmt.Errorf("%w: 位置名称不能为空", ErrInvalid)
	}
	return name, strings.TrimSpace(note), strings.TrimSpace(code), nil
}

func validateStocktakeCycleDays(days *int64) error {
	if days == nil {
		return nil
	}
	if *days < minStocktakeCycleDays || *days > maxStocktakeCycleDays {
		return fmt.Errorf("%w: 盘点周期必须是 %d～%d 天的整数，或留空跟随全局",
			ErrInvalid, minStocktakeCycleDays, maxStocktakeCycleDays)
	}
	return nil
}

// validateLocationParent 检查父级存在且不会让 movingID 的子树成环。
func (s *Store) validateLocationParent(parentID, movingID *int64) error {
	if parentID == nil {
		return nil
	}
	seen := make(map[int64]bool)
	cur := *parentID
	for {
		if movingID != nil && cur == *movingID {
			return fmt.Errorf("%w: 上级位置不能是自己或自己的后代", ErrInvalid)
		}
		if seen[cur] {
			return fmt.Errorf("%w: 位置父子链存在循环引用", ErrInvalid)
		}
		seen[cur] = true

		var parent sql.NullInt64
		err := s.db.QueryRow(`SELECT parent_id FROM location WHERE id = ?`, cur).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: 上级位置 %d 不存在", ErrInvalid, cur)
		}
		if err != nil {
			return fmt.Errorf("检查上级位置失败: %w", err)
		}
		if !parent.Valid {
			return nil
		}
		cur = parent.Int64
	}
}

// validateLocationCode 检查非空位置码没有被其他位置占用；空位置码允许重复。
func (s *Store) validateLocationCode(code string, movingID *int64) error {
	if code == "" {
		return nil
	}
	var id int64
	err := s.db.QueryRow(`SELECT id FROM location WHERE location_code = ? LIMIT 1`, code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("检查位置码失败: %w", err)
	}
	if movingID != nil && id == *movingID {
		return nil
	}
	return fmt.Errorf("%w: 位置码 %q 已被其他位置使用", ErrInvalid, code)
}

func locationWriteError(err error, name, code string) error {
	if strings.Contains(err.Error(), "UNIQUE") {
		if code != "" && strings.Contains(err.Error(), "location_code") {
			return fmt.Errorf("%w: 位置码 %q 已被其他位置使用", ErrInvalid, code)
		}
		return fmt.Errorf("%w: 同级下已存在同名位置 %q", ErrInvalid, name)
	}
	return fmt.Errorf("写入位置失败: %w", err)
}

func scanLocation(r rowScanner) (*Location, error) {
	var (
		l         Location
		parentID  sql.NullInt64
		cycleDays sql.NullInt64
		createdAt string
	)
	if err := r.Scan(
		&l.ID, &parentID, &l.Name, &l.Note, &l.LocationCode, &cycleDays, &createdAt,
	); err != nil {
		return nil, err
	}
	l.ParentID = fromNullInt64(parentID)
	l.StocktakeCycleDays = fromNullInt64(cycleDays)
	t, err := time.Parse(timeLayout, createdAt)
	if err != nil {
		return nil, fmt.Errorf("解析位置创建时间 %q 失败: %w", createdAt, err)
	}
	l.CreatedAt = t
	return &l, nil
}
