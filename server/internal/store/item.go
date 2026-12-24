package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// 名称来源（需求 7.5.2 / 8.3 name_source）。
const (
	NameSourcePlatform     = "platform"
	NameSourceProductLabel = "product_label"
	NameSourceTemplate     = "template"
	NameSourceManual       = "manual"
)

// 资产类手动状态（需求 8.3 status）。消耗品状态由库存计数派生，不落库。
const (
	ItemStatusInUse     = "in_use"
	ItemStatusIdle      = "idle"
	ItemStatusDiscarded = "discarded"
	ItemStatusSold      = "sold"
)

// 物品购入渠道（需求 7.5.2）。
const (
	ItemSourceManual        = "manual"
	ItemSourceOrderImport   = "order_import"
	ItemSourceMobileCapture = "mobile_capture"
)

// 条码类型（需求 8.3，可空可后补）。
const (
	BarcodeTypeManufacturer = "manufacturer"
	BarcodeTypeInternal     = "internal"
)

// Item 是物品档案（需求 7.5.2、8.3 item）。
//
// 本包只承载档案核心字段；库存计数、估值覆盖与软删列由后续任务包迁移补充。
// IsDraft / PhotoCount / MainPhotoID 是读取时派生值：
// 草稿 = 尚无任何照片（需求 7.5.3），不写入 status 枚举。
type Item struct {
	ID                    int64
	Name                  string
	Alias                 string
	NameSource            string
	CategoryID            int64
	ItemType              string
	Status                string // asset：in_use/idle/discarded/sold；consumable：空串（待派生）
	Brand                 string
	Model                 string
	Spec                  string
	Barcode               string
	BarcodeType           string // "" | manufacturer | internal
	PurchaseDate          string // "" 或 YYYY-MM-DD
	PurchasePrice         *int64 // 分；nil = 未填
	Source                string
	LocationID            *int64
	ExpectedPeriodDays    *int64
	StartUseDate          string // "" 或 YYYY-MM-DD
	ExpiryTracking        bool
	ExpireDate            string   // "" 或 YYYY-MM-DD；仅关闭效期跟踪的消耗品可用
	ResidualRatioOverride *float64 // nil = 继承类目；0 为合法覆盖
	CreatedAt             time.Time
	UpdatedAt             time.Time

	PhotoCount  int
	MainPhotoID *int64
	IsDraft     bool
}

// CreateItemInput 是新建物品档案的入参。
//
// ItemType 为空时继承类目的 default_item_type；ExpiryTracking 为 nil 时，
// 消耗品继承类目的 default_expiry_tracking；ExpectedPeriodDays 为 nil 时，
// 资产类继承类目的 default_period_days；ResidualRatioOverride 为 nil 表示不覆盖。
type CreateItemInput struct {
	Name                  string
	Alias                 string
	NameSource            string
	CategoryID            int64
	ItemType              string
	Status                string
	Brand                 string
	Model                 string
	Spec                  string
	Barcode               string
	BarcodeType           string
	PurchaseDate          string
	PurchasePrice         *int64
	Source                string
	LocationID            *int64
	ExpectedPeriodDays    *int64
	StartUseDate          string
	ExpiryTracking        *bool
	ExpireDate            string
	ResidualRatioOverride *float64
}

// UpdateItemInput 是修改物品档案的入参，只更新非 nil 的字段。
//
// Clear* 用于显式清空可空的数值 / 外键字段；与对应指针同时给出视为非法。
// 字符串字段传空串即清空；ExpiryTracking 为 nil 表示不修改。
type UpdateItemInput struct {
	Name                       *string
	Alias                      *string
	NameSource                 *string
	CategoryID                 *int64
	ItemType                   *string
	Status                     *string
	Brand                      *string
	Model                      *string
	Spec                       *string
	Barcode                    *string
	BarcodeType                *string
	PurchaseDate               *string
	PurchasePrice              *int64
	ClearPurchasePrice         bool
	Source                     *string
	LocationID                 *int64
	ClearLocation              bool
	ExpectedPeriodDays         *int64
	ClearExpectedPeriodDays    bool
	StartUseDate               *string
	ExpiryTracking             *bool
	ExpireDate                 *string
	ResidualRatioOverride      *float64
	ClearResidualRatioOverride bool
}

// itemSelectColumns 统一带出照片数量与主图 ID，供草稿判定 / 列表缩略图使用。
const itemSelectColumns = `i.id, i.name, i.alias, i.name_source, i.category_id, i.item_type,
	i.status, i.brand, i.model, i.spec, i.barcode, i.barcode_type, i.purchase_date,
	i.purchase_price, i.source, i.location_id, i.expected_period_days, i.start_use_date,
	i.expiry_tracking, i.expire_date, i.residual_ratio_override, i.created_at, i.updated_at,
	(SELECT COUNT(*) FROM item_photo p WHERE p.item_id = i.id) AS photo_count,
	(SELECT p.id FROM item_photo p WHERE p.item_id = i.id AND p.is_main = 1 ORDER BY p.id LIMIT 1) AS main_photo_id`

// CreateItem 新建物品档案。无照片也是合法保存，此时读取结果 IsDraft=true。
func (s *Store) CreateItem(in CreateItemInput) (*Item, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: 物品名称不能为空", ErrInvalid)
	}
	cat, err := s.GetItemCategory(in.CategoryID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("%w: 类目 %d 不存在", ErrInvalid, in.CategoryID)
		}
		return nil, err
	}

	itemType := strings.TrimSpace(in.ItemType)
	if itemType == "" {
		itemType = cat.DefaultItemType
	}
	if err := validateItemType(itemType); err != nil {
		return nil, err
	}
	nameSource := strings.TrimSpace(in.NameSource)
	if nameSource == "" {
		nameSource = NameSourceManual
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = ItemSourceManual
	}

	status := ""
	if itemType == ItemTypeAsset {
		status = strings.TrimSpace(in.Status)
		if status == "" {
			status = ItemStatusInUse
		}
	} else if strings.TrimSpace(in.Status) != "" {
		return nil, fmt.Errorf("%w: 消耗品状态由库存计数派生，不能手工设置", ErrInvalid)
	}

	expiryTracking := false
	if itemType == ItemTypeConsumable {
		if in.ExpiryTracking != nil {
			expiryTracking = *in.ExpiryTracking
		} else {
			expiryTracking = cat.DefaultExpiryTracking
		}
	} else if in.ExpiryTracking != nil && *in.ExpiryTracking {
		return nil, fmt.Errorf("%w: 资产类不参与效期跟踪", ErrInvalid)
	}

	expectedPeriod := in.ExpectedPeriodDays
	if expectedPeriod == nil && itemType == ItemTypeAsset && cat.DefaultPeriodDays != nil {
		v := *cat.DefaultPeriodDays
		expectedPeriod = &v
	}

	now := time.Now().UTC()
	item := &Item{
		Name:                  name,
		Alias:                 strings.TrimSpace(in.Alias),
		NameSource:            nameSource,
		CategoryID:            in.CategoryID,
		ItemType:              itemType,
		Status:                status,
		Brand:                 strings.TrimSpace(in.Brand),
		Model:                 strings.TrimSpace(in.Model),
		Spec:                  strings.TrimSpace(in.Spec),
		Barcode:               strings.TrimSpace(in.Barcode),
		BarcodeType:           strings.TrimSpace(in.BarcodeType),
		PurchaseDate:          strings.TrimSpace(in.PurchaseDate),
		PurchasePrice:         in.PurchasePrice,
		Source:                source,
		LocationID:            in.LocationID,
		ExpectedPeriodDays:    expectedPeriod,
		StartUseDate:          strings.TrimSpace(in.StartUseDate),
		ExpiryTracking:        expiryTracking,
		ExpireDate:            strings.TrimSpace(in.ExpireDate),
		ResidualRatioOverride: in.ResidualRatioOverride,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := s.validateItemMaster(item); err != nil {
		return nil, err
	}

	res, err := s.db.Exec(
		`INSERT INTO item (owner_id, name, alias, name_source, category_id, item_type, status,
		     brand, model, spec, barcode, barcode_type, purchase_date, purchase_price, source,
		     location_id, expected_period_days, start_use_date, expiry_tracking, expire_date,
		     residual_ratio_override, created_at, updated_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.Name, item.Alias, item.NameSource, item.CategoryID, item.ItemType, item.Status,
		item.Brand, item.Model, item.Spec, item.Barcode, item.BarcodeType, item.PurchaseDate,
		nullInt64(item.PurchasePrice), item.Source, nullInt64(item.LocationID),
		nullInt64(item.ExpectedPeriodDays), item.StartUseDate, boolToInt(item.ExpiryTracking),
		item.ExpireDate, nullFloat64(item.ResidualRatioOverride),
		now.Format(timeLayout), now.Format(timeLayout),
	)
	if err != nil {
		return nil, fmt.Errorf("新建物品失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("读取新建物品 ID 失败: %w", err)
	}
	return s.GetItem(id)
}

// GetItem 按 ID 取物品档案，并带出派生草稿状态、照片数量与主图 ID。
func (s *Store) GetItem(id int64) (*Item, error) {
	row := s.db.QueryRow(`SELECT `+itemSelectColumns+` FROM item i WHERE i.id = ?`, id)
	it, err := scanItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取物品失败: %w", err)
	}
	return it, nil
}

// ListItems 返回物品列表（按 id 倒序，新档案在前）。
// draft 为 nil 返回全部；true 仅草稿（无照片）；false 仅正式档案（至少一张照片）。
func (s *Store) ListItems(draft *bool) ([]Item, error) {
	query := `SELECT ` + itemSelectColumns + ` FROM item i`
	if draft != nil {
		if *draft {
			query += ` WHERE NOT EXISTS (SELECT 1 FROM item_photo p WHERE p.item_id = i.id)`
		} else {
			query += ` WHERE EXISTS (SELECT 1 FROM item_photo p WHERE p.item_id = i.id)`
		}
	}
	query += ` ORDER BY i.id DESC`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("查询物品列表失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Item, 0)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("读取物品列表失败: %w", err)
		}
		out = append(out, *it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历物品列表失败: %w", err)
	}
	return out, nil
}

// UpdateItem 局部修改物品档案。
//
// 资产类切换到消耗品时清空 status 与 ρ 覆盖；消耗品切换到资产类时
// 清空效期字段并补默认 status=in_use，保持与字段约束一致。
func (s *Store) UpdateItem(id int64, in UpdateItemInput) (*Item, error) {
	current, err := s.GetItem(id)
	if err != nil {
		return nil, err
	}
	next := *current
	oldType := current.ItemType

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: 物品名称不能为空", ErrInvalid)
		}
		next.Name = name
	}
	if in.Alias != nil {
		next.Alias = strings.TrimSpace(*in.Alias)
	}
	if in.NameSource != nil {
		next.NameSource = strings.TrimSpace(*in.NameSource)
	}
	if in.CategoryID != nil {
		if _, err := s.GetItemCategory(*in.CategoryID); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("%w: 类目 %d 不存在", ErrInvalid, *in.CategoryID)
			}
			return nil, err
		}
		next.CategoryID = *in.CategoryID
	}
	if in.ItemType != nil {
		it := strings.TrimSpace(*in.ItemType)
		if err := validateItemType(it); err != nil {
			return nil, err
		}
		next.ItemType = it
	}
	if in.Brand != nil {
		next.Brand = strings.TrimSpace(*in.Brand)
	}
	if in.Model != nil {
		next.Model = strings.TrimSpace(*in.Model)
	}
	if in.Spec != nil {
		next.Spec = strings.TrimSpace(*in.Spec)
	}
	if in.Barcode != nil {
		next.Barcode = strings.TrimSpace(*in.Barcode)
	}
	if in.BarcodeType != nil {
		next.BarcodeType = strings.TrimSpace(*in.BarcodeType)
	}
	if in.PurchaseDate != nil {
		next.PurchaseDate = strings.TrimSpace(*in.PurchaseDate)
	}
	if in.PurchasePrice != nil && in.ClearPurchasePrice {
		return nil, fmt.Errorf("%w: 不能同时设置并清空购入价格", ErrInvalid)
	}
	if in.ClearPurchasePrice {
		next.PurchasePrice = nil
	} else if in.PurchasePrice != nil {
		v := *in.PurchasePrice
		next.PurchasePrice = &v
	}
	if in.Source != nil {
		next.Source = strings.TrimSpace(*in.Source)
	}
	if in.LocationID != nil && in.ClearLocation {
		return nil, fmt.Errorf("%w: 不能同时设置并清空位置", ErrInvalid)
	}
	if in.ClearLocation {
		next.LocationID = nil
	} else if in.LocationID != nil {
		v := *in.LocationID
		next.LocationID = &v
	}
	if in.ExpectedPeriodDays != nil && in.ClearExpectedPeriodDays {
		return nil, fmt.Errorf("%w: 不能同时设置并清空预期周期", ErrInvalid)
	}
	if in.ClearExpectedPeriodDays {
		next.ExpectedPeriodDays = nil
	} else if in.ExpectedPeriodDays != nil {
		v := *in.ExpectedPeriodDays
		next.ExpectedPeriodDays = &v
	}
	if in.StartUseDate != nil {
		next.StartUseDate = strings.TrimSpace(*in.StartUseDate)
	}
	if in.ExpiryTracking != nil {
		next.ExpiryTracking = *in.ExpiryTracking
	}
	if in.ExpireDate != nil {
		next.ExpireDate = strings.TrimSpace(*in.ExpireDate)
	}
	if in.ResidualRatioOverride != nil && in.ClearResidualRatioOverride {
		return nil, fmt.Errorf("%w: 不能同时设置并清空残值比例覆盖", ErrInvalid)
	}
	if in.ClearResidualRatioOverride {
		next.ResidualRatioOverride = nil
	} else if in.ResidualRatioOverride != nil {
		v := *in.ResidualRatioOverride
		next.ResidualRatioOverride = &v
	}

	// 类型切换时清理仅属于旧类型的字段；同一类型内的显式写入仍走统一校验。
	switch next.ItemType {
	case ItemTypeConsumable:
		if oldType != ItemTypeConsumable {
			if in.ResidualRatioOverride != nil {
				return nil, fmt.Errorf("%w: 消耗品不参与折旧，不能设置残值比例覆盖", ErrInvalid)
			}
			next.Status = ""
			next.ResidualRatioOverride = nil
		}
		if in.Status != nil && strings.TrimSpace(*in.Status) != "" {
			return nil, fmt.Errorf("%w: 消耗品状态由库存计数派生，不能手工设置", ErrInvalid)
		}
		next.Status = ""
	case ItemTypeAsset:
		if oldType != ItemTypeAsset {
			if in.ExpiryTracking != nil && *in.ExpiryTracking {
				return nil, fmt.Errorf("%w: 资产类不参与效期跟踪", ErrInvalid)
			}
			next.ExpiryTracking = false
			next.ExpireDate = ""
		}
		if in.Status != nil && strings.TrimSpace(*in.Status) != "" {
			next.Status = strings.TrimSpace(*in.Status)
		}
		if next.Status == "" {
			next.Status = ItemStatusInUse
		}
	}
	if err := s.validateItemMaster(&next); err != nil {
		return nil, err
	}

	next.UpdatedAt = time.Now().UTC()
	if _, err := s.db.Exec(
		`UPDATE item SET name = ?, alias = ?, name_source = ?, category_id = ?, item_type = ?,
		     status = ?, brand = ?, model = ?, spec = ?, barcode = ?, barcode_type = ?,
		     purchase_date = ?, purchase_price = ?, source = ?, location_id = ?,
		     expected_period_days = ?, start_use_date = ?, expiry_tracking = ?, expire_date = ?,
		     residual_ratio_override = ?, updated_at = ?
		 WHERE id = ?`,
		next.Name, next.Alias, next.NameSource, next.CategoryID, next.ItemType,
		next.Status, next.Brand, next.Model, next.Spec, next.Barcode, next.BarcodeType,
		next.PurchaseDate, nullInt64(next.PurchasePrice), next.Source, nullInt64(next.LocationID),
		nullInt64(next.ExpectedPeriodDays), next.StartUseDate, boolToInt(next.ExpiryTracking),
		next.ExpireDate, nullFloat64(next.ResidualRatioOverride), next.UpdatedAt.Format(timeLayout), id,
	); err != nil {
		return nil, fmt.Errorf("更新物品失败: %w", err)
	}
	return s.GetItem(id)
}

// validateItemMaster 校验完整物品档案；新建与修改共用。
func (s *Store) validateItemMaster(it *Item) error {
	if strings.TrimSpace(it.Name) == "" {
		return fmt.Errorf("%w: 物品名称不能为空", ErrInvalid)
	}
	if !validNameSources[it.NameSource] {
		return fmt.Errorf("%w: 名称来源只能是 platform / product_label / template / manual", ErrInvalid)
	}
	if err := validateItemType(it.ItemType); err != nil {
		return err
	}
	if !validItemSources[it.Source] {
		return fmt.Errorf("%w: 购入渠道只能是 manual / order_import / mobile_capture", ErrInvalid)
	}
	if it.PurchasePrice != nil && *it.PurchasePrice < 0 {
		return fmt.Errorf("%w: 购入价格不能为负数", ErrInvalid)
	}
	if it.ExpectedPeriodDays != nil && *it.ExpectedPeriodDays <= 0 {
		return fmt.Errorf("%w: 预期周期必须是正整数天数，或留空", ErrInvalid)
	}
	if it.ResidualRatioOverride != nil {
		r := *it.ResidualRatioOverride
		if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 || r > 1 {
			return fmt.Errorf("%w: 残值比例覆盖必须在 0 到 1 之间（0 合法）", ErrInvalid)
		}
	}

	if err := validateOptionalItemDate("购入日期", it.PurchaseDate); err != nil {
		return err
	}
	if err := validateOptionalItemDate("启用日期", it.StartUseDate); err != nil {
		return err
	}
	if err := validateOptionalItemDate("到期日", it.ExpireDate); err != nil {
		return err
	}

	switch it.BarcodeType {
	case "", BarcodeTypeManufacturer, BarcodeTypeInternal:
	default:
		return fmt.Errorf("%w: 条码类型只能是 manufacturer 或 internal", ErrInvalid)
	}
	if it.Barcode != "" && it.BarcodeType == "" {
		return fmt.Errorf("%w: 填写条码时还需选择条码类型", ErrInvalid)
	}
	if it.Barcode == "" && it.BarcodeType != "" {
		return fmt.Errorf("%w: 未填写条码时不能设置条码类型", ErrInvalid)
	}

	switch it.ItemType {
	case ItemTypeAsset:
		if !validAssetStatuses[it.Status] {
			return fmt.Errorf("%w: 资产状态只能是 in_use / idle / discarded / sold", ErrInvalid)
		}
		if it.ExpiryTracking {
			return fmt.Errorf("%w: 资产类不参与效期跟踪", ErrInvalid)
		}
		if it.ExpireDate != "" {
			return fmt.Errorf("%w: 到期日仅适用于消耗品", ErrInvalid)
		}
	case ItemTypeConsumable:
		if it.Status != "" {
			return fmt.Errorf("%w: 消耗品状态由库存计数派生，不能手工设置", ErrInvalid)
		}
		if it.ResidualRatioOverride != nil {
			return fmt.Errorf("%w: 消耗品不参与折旧，不能设置残值比例覆盖", ErrInvalid)
		}
		if it.ExpiryTracking && it.ExpireDate != "" {
			return fmt.Errorf("%w: 开启效期跟踪的消耗品按批次管理效期，不能在物品上设置到期日", ErrInvalid)
		}
	}

	if it.LocationID != nil {
		if _, err := s.GetLocation(*it.LocationID); err != nil {
			if errors.Is(err, ErrNotFound) {
				return fmt.Errorf("%w: 位置 %d 不存在", ErrInvalid, *it.LocationID)
			}
			return err
		}
	}
	return nil
}

var validNameSources = map[string]bool{
	NameSourcePlatform: true, NameSourceProductLabel: true, NameSourceTemplate: true, NameSourceManual: true,
}

var validItemSources = map[string]bool{
	ItemSourceManual: true, ItemSourceOrderImport: true, ItemSourceMobileCapture: true,
}

var validAssetStatuses = map[string]bool{
	ItemStatusInUse: true, ItemStatusIdle: true, ItemStatusDiscarded: true, ItemStatusSold: true,
}

func validateOptionalItemDate(label, value string) error {
	if value == "" {
		return nil
	}
	if len(value) != 10 {
		return fmt.Errorf("%w: %s格式应为 YYYY-MM-DD", ErrInvalid, label)
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil || t.Format("2006-01-02") != value {
		return fmt.Errorf("%w: %s不是合法日期（YYYY-MM-DD）", ErrInvalid, label)
	}
	return nil
}

func scanItem(r rowScanner) (*Item, error) {
	var (
		it                   Item
		purchasePrice        sql.NullInt64
		locationID           sql.NullInt64
		expectedPeriod       sql.NullInt64
		expiryTracking       int
		residualOverride     sql.NullFloat64
		createdAt, updatedAt string
		mainPhotoID          sql.NullInt64
	)
	if err := r.Scan(
		&it.ID, &it.Name, &it.Alias, &it.NameSource, &it.CategoryID, &it.ItemType,
		&it.Status, &it.Brand, &it.Model, &it.Spec, &it.Barcode, &it.BarcodeType,
		&it.PurchaseDate, &purchasePrice, &it.Source, &locationID, &expectedPeriod,
		&it.StartUseDate, &expiryTracking, &it.ExpireDate, &residualOverride,
		&createdAt, &updatedAt, &it.PhotoCount, &mainPhotoID,
	); err != nil {
		return nil, err
	}
	it.PurchasePrice = fromNullInt64(purchasePrice)
	it.LocationID = fromNullInt64(locationID)
	it.ExpectedPeriodDays = fromNullInt64(expectedPeriod)
	it.ExpiryTracking = expiryTracking == 1
	if residualOverride.Valid {
		v := residualOverride.Float64
		it.ResidualRatioOverride = &v
	}
	it.MainPhotoID = fromNullInt64(mainPhotoID)
	it.IsDraft = it.PhotoCount == 0
	created, err := time.Parse(timeLayout, createdAt)
	if err != nil {
		return nil, fmt.Errorf("解析物品创建时间 %q 失败: %w", createdAt, err)
	}
	updated, err := time.Parse(timeLayout, updatedAt)
	if err != nil {
		return nil, fmt.Errorf("解析物品更新时间 %q 失败: %w", updatedAt, err)
	}
	it.CreatedAt, it.UpdatedAt = created, updated
	return &it, nil
}
