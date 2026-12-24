package store_test

import (
	"errors"
	"math"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func TestItems_CreateDefaultsAndDraft(t *testing.T) {
	_, s := setup(t)
	assetCat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_资产类", DefaultItemType: store.ItemTypeAsset,
		DefaultPeriodDays: itemInt64(365), ResidualRatio: itemFloat64(0.2),
	})
	if err != nil {
		t.Fatalf("新建资产类类目失败: %v", err)
	}
	consCat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_消耗类", DefaultItemType: store.ItemTypeConsumable, DefaultExpiryTracking: true,
	})
	if err != nil {
		t.Fatalf("新建消耗品类目失败: %v", err)
	}
	loc, err := s.CreateLocation(store.CreateLocationInput{Name: "T_物品位置"})
	if err != nil {
		t.Fatalf("新建位置失败: %v", err)
	}

	// 资产类：类型、预期周期继承类目；status 默认 in_use；source/name_source 默认 manual。
	a, err := s.CreateItem(store.CreateItemInput{Name: " T_继承资产 ", CategoryID: assetCat.ID})
	if err != nil {
		t.Fatalf("新建继承资产失败: %v", err)
	}
	if a.Name != "T_继承资产" || a.ItemType != store.ItemTypeAsset || a.Status != store.ItemStatusInUse ||
		a.NameSource != store.NameSourceManual || a.Source != store.ItemSourceManual ||
		a.ExpectedPeriodDays == nil || *a.ExpectedPeriodDays != 365 ||
		a.ResidualRatioOverride != nil || a.ExpiryTracking || a.ExpireDate != "" ||
		a.PurchasePrice != nil || a.LocationID != nil || !a.IsDraft || a.PhotoCount != 0 || a.MainPhotoID != nil ||
		a.CreatedAt.IsZero() || a.UpdatedAt.IsZero() {
		t.Errorf("继承资产字段不符: %+v", a)
	}

	// 消耗品：效期跟踪开关继承类目默认开；status 留空不落库；不继承资产周期。
	c, err := s.CreateItem(store.CreateItemInput{Name: "T_继承消耗", CategoryID: consCat.ID})
	if err != nil {
		t.Fatalf("新建继承消耗品失败: %v", err)
	}
	if c.ItemType != store.ItemTypeConsumable || c.Status != "" || !c.ExpiryTracking ||
		c.ExpireDate != "" || c.ExpectedPeriodDays != nil || c.ResidualRatioOverride != nil || !c.IsDraft {
		t.Errorf("继承消耗品字段不符: %+v", c)
	}

	// 完整覆盖：显式值优先于类目默认；ρ=0 与 purchase_price=0 都原样保存。
	full, err := s.CreateItem(store.CreateItemInput{
		Name: " T_完整资产 ", Alias: " 小名 ", NameSource: store.NameSourcePlatform,
		CategoryID: assetCat.ID, ItemType: store.ItemTypeAsset, Status: store.ItemStatusIdle,
		Brand: " 品牌 ", Model: " 型号 ", Spec: " 规格 ", Barcode: " 12345678 ",
		BarcodeType: store.BarcodeTypeManufacturer, PurchaseDate: "2026-12-01",
		PurchasePrice: itemInt64(0), Source: store.ItemSourceMobileCapture, LocationID: &loc.ID,
		ExpectedPeriodDays: itemInt64(730), StartUseDate: "2026-12-02",
		ResidualRatioOverride: itemFloat64(0),
	})
	if err != nil {
		t.Fatalf("新建完整资产失败: %v", err)
	}
	if full.Name != "T_完整资产" || full.Alias != "小名" || full.NameSource != store.NameSourcePlatform ||
		full.ItemType != store.ItemTypeAsset || full.Status != store.ItemStatusIdle ||
		full.Brand != "品牌" || full.Model != "型号" || full.Spec != "规格" ||
		full.Barcode != "12345678" || full.BarcodeType != store.BarcodeTypeManufacturer ||
		full.PurchaseDate != "2026-12-01" || full.PurchasePrice == nil || *full.PurchasePrice != 0 ||
		full.Source != store.ItemSourceMobileCapture || full.LocationID == nil || *full.LocationID != loc.ID ||
		full.ExpectedPeriodDays == nil || *full.ExpectedPeriodDays != 730 || full.StartUseDate != "2026-12-02" ||
		full.ResidualRatioOverride == nil || *full.ResidualRatioOverride != 0 || full.ExpiryTracking {
		t.Errorf("完整资产字段不符: %+v", full)
	}

	// 逐项覆盖：消耗品类目默认开效期跟踪，但本物品关闭并填整档到期日。
	off := false
	single, err := s.CreateItem(store.CreateItemInput{
		Name: "T_单效期消耗", CategoryID: consCat.ID, ExpiryTracking: &off,
		ExpireDate: "2027-01-31", ExpectedPeriodDays: itemInt64(30),
	})
	if err != nil {
		t.Fatalf("新建单效期消耗品失败: %v", err)
	}
	if single.ExpiryTracking || single.ExpireDate != "2027-01-31" ||
		single.ExpectedPeriodDays == nil || *single.ExpectedPeriodDays != 30 {
		t.Errorf("单效期消耗品覆盖值不符: %+v", single)
	}

	// 列表按 id 倒序；无照片全部是草稿。
	all, err := s.ListItems(nil)
	if err != nil {
		t.Fatalf("列出全部物品失败: %v", err)
	}
	if len(all) != 4 {
		t.Fatalf("物品数 = %d，期望 4", len(all))
	}
	wantOrder := []int64{single.ID, full.ID, c.ID, a.ID}
	for i, want := range wantOrder {
		if all[i].ID != want {
			t.Errorf("列表第 %d 项 id = %d，期望 %d（按 id 倒序）", i, all[i].ID, want)
		}
	}
	drafts, err := s.ListItems(itemBool(true))
	if err != nil || len(drafts) != 4 {
		t.Errorf("草稿筛选应返回 4 条，实际 len=%d err=%v", len(drafts), err)
	}
	active, err := s.ListItems(itemBool(false))
	if err != nil || len(active) != 0 {
		t.Errorf("正式档案筛选初始应为 0 条，实际 len=%d err=%v", len(active), err)
	}
}

func TestItems_UpdateAndTypeSwitch(t *testing.T) {
	_, s := setup(t)
	cat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_更新用类目", DefaultItemType: store.ItemTypeAsset, DefaultPeriodDays: itemInt64(365),
	})
	if err != nil {
		t.Fatalf("新建类目失败: %v", err)
	}
	loc, err := s.CreateLocation(store.CreateLocationInput{Name: "T_更新用位置"})
	if err != nil {
		t.Fatalf("新建位置失败: %v", err)
	}
	it, err := s.CreateItem(store.CreateItemInput{Name: "T_更新物品", CategoryID: cat.ID})
	if err != nil {
		t.Fatalf("新建物品失败: %v", err)
	}

	// 局部更新：只改别名、备注类字段，其他保持不变。
	got, err := s.UpdateItem(it.ID, store.UpdateItemInput{
		Alias: itemString(" 备用名 "), Brand: itemString(" 新品牌 "), Model: itemString("M1"), Spec: itemString("S1"),
	})
	if err != nil {
		t.Fatalf("局部更新失败: %v", err)
	}
	if got.Alias != "备用名" || got.Brand != "新品牌" || got.Model != "M1" || got.Spec != "S1" ||
		got.Name != "T_更新物品" || got.ItemType != store.ItemTypeAsset || got.Status != store.ItemStatusInUse ||
		got.ExpectedPeriodDays == nil || *got.ExpectedPeriodDays != 365 || !got.IsDraft {
		t.Errorf("局部更新结果不符: %+v", got)
	}

	// 设置可空数值 / 外键 / 日期，并验证 ρ=0。
	got, err = s.UpdateItem(it.ID, store.UpdateItemInput{
		CategoryID: &cat.ID, PurchaseDate: itemString("2026-12-01"), PurchasePrice: itemInt64(12345),
		LocationID: &loc.ID, ExpectedPeriodDays: itemInt64(730), StartUseDate: itemString("2026-12-02"),
		ResidualRatioOverride: itemFloat64(0), Barcode: itemString("T123"), BarcodeType: itemString(store.BarcodeTypeInternal),
		Status: itemString(store.ItemStatusIdle), Source: itemString(store.ItemSourceManual),
	})
	if err != nil {
		t.Fatalf("设置字段失败: %v", err)
	}
	if got.PurchasePrice == nil || *got.PurchasePrice != 12345 || got.LocationID == nil || *got.LocationID != loc.ID ||
		got.ExpectedPeriodDays == nil || *got.ExpectedPeriodDays != 730 || got.ResidualRatioOverride == nil || *got.ResidualRatioOverride != 0 ||
		got.PurchaseDate != "2026-12-01" || got.StartUseDate != "2026-12-02" || got.Status != store.ItemStatusIdle ||
		got.Barcode != "T123" || got.BarcodeType != store.BarcodeTypeInternal {
		t.Errorf("设置字段结果不符: %+v", got)
	}

	// 显式清空可空字段。
	got, err = s.UpdateItem(it.ID, store.UpdateItemInput{
		ClearPurchasePrice: true, ClearLocation: true, ClearExpectedPeriodDays: true, ClearResidualRatioOverride: true,
		Barcode: itemString("   "), BarcodeType: itemString("   "),
	})
	if err != nil {
		t.Fatalf("清空可空字段失败: %v", err)
	}
	if got.PurchasePrice != nil || got.LocationID != nil || got.ExpectedPeriodDays != nil ||
		got.ResidualRatioOverride != nil || got.Barcode != "" || got.BarcodeType != "" {
		t.Errorf("清空后字段应为空: %+v", got)
	}
	if got.Name != "T_更新物品" || got.Status != store.ItemStatusIdle {
		t.Errorf("清空可空字段不应影响其他字段: %+v", got)
	}

	// 设置 ρ 后切换为消耗品：自动清空 ρ 覆盖与资产 status。
	if _, err := s.UpdateItem(it.ID, store.UpdateItemInput{ResidualRatioOverride: itemFloat64(0.2)}); err != nil {
		t.Fatalf("设置 ρ 失败: %v", err)
	}
	trackingOn := true
	got, err = s.UpdateItem(it.ID, store.UpdateItemInput{
		ItemType: itemString(store.ItemTypeConsumable), Status: itemString(""), ExpiryTracking: &trackingOn,
		ExpireDate: itemString(""),
	})
	if err != nil {
		t.Fatalf("切换为消耗品失败: %v", err)
	}
	if got.ItemType != store.ItemTypeConsumable || got.Status != "" || got.ResidualRatioOverride != nil ||
		!got.ExpiryTracking || got.ExpireDate != "" {
		t.Errorf("切换为消耗品后字段不符: %+v", got)
	}

	// 关闭效期跟踪并设置整档到期日。
	trackingOff := false
	got, err = s.UpdateItem(it.ID, store.UpdateItemInput{
		ExpiryTracking: &trackingOff, ExpireDate: itemString("2027-06-30"),
	})
	if err != nil {
		t.Fatalf("消耗品设置整档效期失败: %v", err)
	}
	if got.ExpiryTracking || got.ExpireDate != "2027-06-30" {
		t.Errorf("整档效期结果不符: %+v", got)
	}

	// 切回资产：自动清效期字段并恢复默认 status=in_use，保留其他档案字段。
	got, err = s.UpdateItem(it.ID, store.UpdateItemInput{ItemType: itemString(store.ItemTypeAsset)})
	if err != nil {
		t.Fatalf("切回资产失败: %v", err)
	}
	if got.ItemType != store.ItemTypeAsset || got.Status != store.ItemStatusInUse ||
		got.ExpiryTracking || got.ExpireDate != "" || got.Name != "T_更新物品" {
		t.Errorf("切回资产后字段不符: %+v", got)
	}
	got, err = s.UpdateItem(it.ID, store.UpdateItemInput{Status: itemString(store.ItemStatusSold)})
	if err != nil || got.Status != store.ItemStatusSold {
		t.Errorf("资产状态应可手动维护为 sold: status=%q err=%v", got.Status, err)
	}
	if _, err := s.UpdateItem(999999, store.UpdateItemInput{Alias: itemString("x")}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("更新不存在物品应返回 ErrNotFound，实际 %v", err)
	}
}

func TestItems_CreateValidation(t *testing.T) {
	_, s := setup(t)
	assetCat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_校验资产类", DefaultItemType: store.ItemTypeAsset,
	})
	if err != nil {
		t.Fatalf("新建资产类失败: %v", err)
	}
	consCat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_校验消耗类", DefaultItemType: store.ItemTypeConsumable,
	})
	if err != nil {
		t.Fatalf("新建消耗品类失败: %v", err)
	}
	missing := int64(999999)
	on := true

	assetBase := func() store.CreateItemInput {
		return store.CreateItemInput{Name: "T_校验物品", CategoryID: assetCat.ID}
	}
	consBase := func() store.CreateItemInput {
		return store.CreateItemInput{Name: "T_校验消耗品", CategoryID: consCat.ID}
	}
	cases := []struct {
		name string
		in   store.CreateItemInput
	}{
		{"空名称", store.CreateItemInput{Name: "   ", CategoryID: assetCat.ID}},
		{"类目为 0", store.CreateItemInput{Name: "T_坏", CategoryID: 0}},
		{"类目不存在", store.CreateItemInput{Name: "T_坏", CategoryID: missing}},
		{"非法物品类型", func() store.CreateItemInput { v := assetBase(); v.ItemType = "bad"; return v }()},
		{"非法名称来源", func() store.CreateItemInput { v := assetBase(); v.NameSource = "weird"; return v }()},
		{"非法购入渠道", func() store.CreateItemInput { v := assetBase(); v.Source = "gift"; return v }()},
		{"非法资产状态", func() store.CreateItemInput { v := assetBase(); v.Status = "broken"; return v }()},
		{"消耗品手工状态", func() store.CreateItemInput { v := consBase(); v.Status = store.ItemStatusInUse; return v }()},
		{"负购入价格", func() store.CreateItemInput { v := assetBase(); v.PurchasePrice = itemInt64(-1); return v }()},
		{"非法购入日期", func() store.CreateItemInput { v := assetBase(); v.PurchaseDate = "2026-02-30"; return v }()},
		{"非法日期格式", func() store.CreateItemInput { v := assetBase(); v.PurchaseDate = "2026-1-1"; return v }()},
		{"非法启用日期", func() store.CreateItemInput { v := assetBase(); v.StartUseDate = "2026-13-01"; return v }()},
		{"预期周期为 0", func() store.CreateItemInput { v := assetBase(); v.ExpectedPeriodDays = itemInt64(0); return v }()},
		{"预期周期为负", func() store.CreateItemInput { v := assetBase(); v.ExpectedPeriodDays = itemInt64(-5); return v }()},
		{"位置不存在", func() store.CreateItemInput { v := assetBase(); v.LocationID = &missing; return v }()},
		{"ρ 为负", func() store.CreateItemInput { v := assetBase(); v.ResidualRatioOverride = itemFloat64(-0.01); return v }()},
		{"ρ 大于 1", func() store.CreateItemInput { v := assetBase(); v.ResidualRatioOverride = itemFloat64(1.01); return v }()},
		{"ρ 为 NaN", func() store.CreateItemInput {
			v := assetBase()
			v.ResidualRatioOverride = itemFloat64(math.NaN())
			return v
		}()},
		{"ρ 为 Inf", func() store.CreateItemInput {
			v := assetBase()
			v.ResidualRatioOverride = itemFloat64(math.Inf(1))
			return v
		}()},
		{"资产效期跟踪开", func() store.CreateItemInput { v := assetBase(); v.ExpiryTracking = &on; return v }()},
		{"资产设置到期日", func() store.CreateItemInput { v := assetBase(); v.ExpireDate = "2027-01-01"; return v }()},
		{"消耗品设 ρ 覆盖", func() store.CreateItemInput { v := consBase(); v.ResidualRatioOverride = itemFloat64(0.1); return v }()},
		{"消耗品追踪开且填到期日", func() store.CreateItemInput {
			v := consBase()
			v.ExpiryTracking = &on
			v.ExpireDate = "2027-01-01"
			return v
		}()},
		{"消耗品非法到期日", func() store.CreateItemInput {
			off := false
			v := consBase()
			v.ExpiryTracking = &off
			v.ExpireDate = "2027-02-29"
			return v
		}()},
		{"有条码无类型", func() store.CreateItemInput { v := assetBase(); v.Barcode = "12345678"; return v }()},
		{"有类型无条码", func() store.CreateItemInput { v := assetBase(); v.BarcodeType = store.BarcodeTypeInternal; return v }()},
		{"非法条码类型", func() store.CreateItemInput { v := assetBase(); v.Barcode = "123"; v.BarcodeType = "other"; return v }()},
	}
	for _, tc := range cases {
		if _, err := s.CreateItem(tc.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", tc.name, err)
		}
	}

	// 合法边界：ρ=1、价格 0、采购日期真值闰日 2028-02-29（消耗品单效期）。
	valid, err := s.CreateItem(store.CreateItemInput{
		Name: "T_边界物品", CategoryID: assetCat.ID, PurchasePrice: itemInt64(0),
		ResidualRatioOverride: itemFloat64(1), PurchaseDate: "2028-02-29",
	})
	if err != nil {
		t.Fatalf("合法边界值应被接受: %v", err)
	}
	if valid.ResidualRatioOverride == nil || *valid.ResidualRatioOverride != 1 ||
		valid.PurchasePrice == nil || *valid.PurchasePrice != 0 || valid.PurchaseDate != "2028-02-29" {
		t.Errorf("边界值保存不符: %+v", valid)
	}
}

func TestItems_UpdateValidation(t *testing.T) {
	_, s := setup(t)
	cat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_更新校验类目", DefaultItemType: store.ItemTypeAsset,
	})
	if err != nil {
		t.Fatalf("新建类目失败: %v", err)
	}
	consCat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_更新校验消耗类", DefaultItemType: store.ItemTypeConsumable,
	})
	if err != nil {
		t.Fatalf("新建消耗品类失败: %v", err)
	}
	loc, err := s.CreateLocation(store.CreateLocationInput{Name: "T_更新校验位置"})
	if err != nil {
		t.Fatalf("新建位置失败: %v", err)
	}
	it, err := s.CreateItem(store.CreateItemInput{
		Name: "T_更新校验物品", CategoryID: cat.ID, LocationID: &loc.ID,
		ExpectedPeriodDays: itemInt64(30), ResidualRatioOverride: itemFloat64(0.1),
	})
	if err != nil {
		t.Fatalf("新建校验物品失败: %v", err)
	}
	missing := int64(999999)
	on := true
	tracking := false
	consItem, err := s.CreateItem(store.CreateItemInput{
		Name: "T_更新校验消耗品", CategoryID: consCat.ID, ExpiryTracking: &tracking,
		ExpireDate: "2027-01-01",
	})
	if err != nil {
		t.Fatalf("新建校验消耗品失败: %v", err)
	}

	cases := []struct {
		name string
		id   int64
		in   store.UpdateItemInput
	}{
		{"空名称", it.ID, store.UpdateItemInput{Name: itemString("  ")}},
		{"非法名称来源", it.ID, store.UpdateItemInput{NameSource: itemString("bad")}},
		{"非法物品类型", it.ID, store.UpdateItemInput{ItemType: itemString("bad")}},
		{"非法资产状态", it.ID, store.UpdateItemInput{Status: itemString("broken")}},
		{"非法购入渠道", it.ID, store.UpdateItemInput{Source: itemString("gift")}},
		{"负购入价格", it.ID, store.UpdateItemInput{PurchasePrice: itemInt64(-1)}},
		{"非法购入日期", it.ID, store.UpdateItemInput{PurchaseDate: itemString("2026-02-30")}},
		{"周期为 0", it.ID, store.UpdateItemInput{ExpectedPeriodDays: itemInt64(0)}},
		{"类目不存在", it.ID, store.UpdateItemInput{CategoryID: &missing}},
		{"位置不存在", it.ID, store.UpdateItemInput{LocationID: &missing}},
		{"ρ 大于 1", it.ID, store.UpdateItemInput{ResidualRatioOverride: itemFloat64(1.2)}},
		{"ρ 为 NaN", it.ID, store.UpdateItemInput{ResidualRatioOverride: itemFloat64(math.NaN())}},
		{"有条码无类型", it.ID, store.UpdateItemInput{Barcode: itemString("12345678")}},
		{"有类型无条码", it.ID, store.UpdateItemInput{BarcodeType: itemString(store.BarcodeTypeInternal)}},
		{"同时设置并清空价格", it.ID, store.UpdateItemInput{PurchasePrice: itemInt64(1), ClearPurchasePrice: true}},
		{"同时设置并清空位置", it.ID, store.UpdateItemInput{LocationID: &loc.ID, ClearLocation: true}},
		{"同时设置并清空周期", it.ID, store.UpdateItemInput{ExpectedPeriodDays: itemInt64(10), ClearExpectedPeriodDays: true}},
		{"同时设置并清空 ρ", it.ID, store.UpdateItemInput{ResidualRatioOverride: itemFloat64(0.2), ClearResidualRatioOverride: true}},
		{"资产效期跟踪开", it.ID, store.UpdateItemInput{ExpiryTracking: &on}},
		{"资产设置到期日", it.ID, store.UpdateItemInput{ExpireDate: itemString("2027-01-01")}},
		{"切消耗品时手工状态", it.ID, store.UpdateItemInput{ItemType: itemString(store.ItemTypeConsumable), Status: itemString(store.ItemStatusInUse)}},
		{"切消耗品时带 ρ 覆盖", it.ID, store.UpdateItemInput{ItemType: itemString(store.ItemTypeConsumable), ResidualRatioOverride: itemFloat64(0.1)}},
		{"消耗品追踪开仍留到期日", consItem.ID, store.UpdateItemInput{ExpiryTracking: &on}},
		{"消耗品手工状态", consItem.ID, store.UpdateItemInput{Status: itemString(store.ItemStatusInUse)}},
	}
	for _, tc := range cases {
		if _, err := s.UpdateItem(tc.id, tc.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", tc.name, err)
		}
	}

	// 失败更新不能留下半更新的数据。
	after, err := s.GetItem(it.ID)
	if err != nil {
		t.Fatalf("重新读取物品失败: %v", err)
	}
	if after.Name != "T_更新校验物品" || after.ItemType != store.ItemTypeAsset ||
		after.Status != store.ItemStatusInUse || after.LocationID == nil || *after.LocationID != loc.ID ||
		after.ExpectedPeriodDays == nil || *after.ExpectedPeriodDays != 30 ||
		after.ResidualRatioOverride == nil || *after.ResidualRatioOverride != 0.1 {
		t.Errorf("失败的更新不应改动数据: %+v", after)
	}
	afterCons, err := s.GetItem(consItem.ID)
	if err != nil || afterCons.ExpiryTracking || afterCons.ExpireDate != "2027-01-01" {
		t.Errorf("消耗品失败更新不应改动数据: %+v err=%v", afterCons, err)
	}
}

func TestItemPhotos_MetadataAndDraftLifecycle(t *testing.T) {
	_, s := setup(t)
	cat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_照片类目", DefaultItemType: store.ItemTypeAsset,
	})
	if err != nil {
		t.Fatalf("新建类目失败: %v", err)
	}
	it, err := s.CreateItem(store.CreateItemInput{Name: "T_照片物品", CategoryID: cat.ID})
	if err != nil {
		t.Fatalf("新建物品失败: %v", err)
	}
	if !it.IsDraft {
		t.Fatal("无照片新建应为草稿")
	}

	p1, err := s.AddItemPhoto(it.ID, "uploads/items/1/p1.jpg")
	if err != nil {
		t.Fatalf("添加第一张照片失败: %v", err)
	}
	if !p1.IsMain || p1.SortOrder != 1 || p1.ItemID != it.ID {
		t.Errorf("第一张照片应自动为主图且排序 1: %+v", p1)
	}
	got, err := s.GetItem(it.ID)
	if err != nil {
		t.Fatalf("首张照片后读取物品失败: %v", err)
	}
	if got.IsDraft || got.PhotoCount != 1 || got.MainPhotoID == nil || *got.MainPhotoID != p1.ID {
		t.Errorf("首张照片后草稿/主图派生状态不符: %+v", got)
	}

	p2, err := s.AddItemPhoto(it.ID, "uploads/items/1/p2.jpg")
	if err != nil {
		t.Fatalf("添加第二张照片失败: %v", err)
	}
	p3, err := s.AddItemPhoto(it.ID, "uploads/items/1/p3.jpg")
	if err != nil {
		t.Fatalf("添加第三张照片失败: %v", err)
	}
	if p2.IsMain || p3.IsMain || p2.SortOrder != 2 || p3.SortOrder != 3 {
		t.Errorf("后续照片不应自动为主图，排序应递增: p2=%+v p3=%+v", p2, p3)
	}

	// 设主图：同一物品任意时刻只有一张主图。
	if err := s.SetMainItemPhoto(it.ID, p2.ID); err != nil {
		t.Fatalf("设置第二张为主图失败: %v", err)
	}
	photos, err := s.ListItemPhotos(it.ID)
	if err != nil {
		t.Fatalf("列出照片失败: %v", err)
	}
	if len(photos) != 3 || photos[0].ID != p1.ID || photos[1].ID != p2.ID || photos[2].ID != p3.ID {
		t.Errorf("照片应按 sort_order,id 升序: %+v", photos)
	}
	mainCount := 0
	for _, p := range photos {
		if p.IsMain {
			mainCount++
			if p.ID != p2.ID {
				t.Errorf("主图应为 p2，实际 id=%d", p.ID)
			}
		}
	}
	if mainCount != 1 {
		t.Errorf("主图数量 = %d，期望 1", mainCount)
	}
	got, _ = s.GetItem(it.ID)
	if got.MainPhotoID == nil || *got.MainPhotoID != p2.ID || got.PhotoCount != 3 || got.IsDraft {
		t.Errorf("设主图后物品派生值不符: %+v", got)
	}

	// 再切 p3 为主图，然后删除主图 p3：应自动提升排序最前的剩余照片 p1。
	if err := s.SetMainItemPhoto(it.ID, p3.ID); err != nil {
		t.Fatalf("设置第三张为主图失败: %v", err)
	}
	deleted, err := s.DeleteItemPhoto(it.ID, p3.ID)
	if err != nil {
		t.Fatalf("删除主图 p3 失败: %v", err)
	}
	if deleted.ID != p3.ID || !deleted.IsMain || deleted.FilePath != "uploads/items/1/p3.jpg" {
		t.Errorf("删除返回的记录不符: %+v", deleted)
	}
	got, _ = s.GetItem(it.ID)
	if got.PhotoCount != 2 || got.MainPhotoID == nil || *got.MainPhotoID != p1.ID || got.IsDraft {
		t.Errorf("删主图后应提升最早剩余照片 p1 并保持正式: %+v", got)
	}

	// 删除唯一/最后一张：物品回到草稿，主图为空。
	if _, err := s.DeleteItemPhoto(it.ID, p2.ID); err != nil {
		t.Fatalf("删除 p2 失败: %v", err)
	}
	if _, err := s.DeleteItemPhoto(it.ID, p1.ID); err != nil {
		t.Fatalf("删除最后一张 p1 失败: %v", err)
	}
	got, _ = s.GetItem(it.ID)
	if !got.IsDraft || got.PhotoCount != 0 || got.MainPhotoID != nil {
		t.Errorf("删到最后一张后应回落草稿: %+v", got)
	}
	photos, _ = s.ListItemPhotos(it.ID)
	if len(photos) != 0 {
		t.Errorf("删空后照片列表应为空，实际 %d", len(photos))
	}

	// 删空后再补一张：重新自动成为主图并转正。
	p4, err := s.AddItemPhoto(it.ID, "uploads/items/1/p4.jpg")
	if err != nil {
		t.Fatalf("删空后重新添加照片失败: %v", err)
	}
	if !p4.IsMain || p4.SortOrder != 1 {
		t.Errorf("删空后补照应自动为主图，排序从 1 重新开始: %+v", p4)
	}
	got, _ = s.GetItem(it.ID)
	if got.IsDraft || got.MainPhotoID == nil || *got.MainPhotoID != p4.ID {
		t.Errorf("补照后应转正: %+v", got)
	}

	// 列表筛选草稿 / 正式档案。
	draftItem, err := s.CreateItem(store.CreateItemInput{Name: "T_草稿物品", CategoryID: cat.ID})
	if err != nil {
		t.Fatalf("新建草稿物品失败: %v", err)
	}
	activeList, err := s.ListItems(itemBool(false))
	if err != nil || len(activeList) != 1 || activeList[0].ID != it.ID {
		t.Errorf("正式档案筛选应只含有一张以上照片的物品: %+v err=%v", activeList, err)
	}
	draftList, err := s.ListItems(itemBool(true))
	if err != nil || len(draftList) != 1 || draftList[0].ID != draftItem.ID {
		t.Errorf("草稿筛选应只含有无照片物品: %+v err=%v", draftList, err)
	}
	if all, _ := s.ListItems(nil); len(all) != 2 {
		t.Errorf("不筛选应返回全部 2 条，实际 %d", len(all))
	}

	// 跨物品 / 不存在的照片或物品：ErrNotFound；空路径 ErrInvalid。
	other, err := s.CreateItem(store.CreateItemInput{Name: "T_另一物品", CategoryID: cat.ID})
	if err != nil {
		t.Fatalf("新建另一物品失败: %v", err)
	}
	otherPhoto, err := s.AddItemPhoto(other.ID, "uploads/items/2/o1.jpg")
	if err != nil {
		t.Fatalf("给另一物品加照片失败: %v", err)
	}
	if err := s.SetMainItemPhoto(it.ID, otherPhoto.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("把别人照片设为主图应 ErrNotFound，实际 %v", err)
	}
	if _, err := s.DeleteItemPhoto(it.ID, otherPhoto.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("删除别人的照片应 ErrNotFound，实际 %v", err)
	}
	if _, err := s.AddItemPhoto(999999, "uploads/items/999/x.jpg"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("给不存在物品加照片应 ErrNotFound，实际 %v", err)
	}
	if _, err := s.AddItemPhoto(it.ID, "   "); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("空路径应 ErrInvalid，实际 %v", err)
	}
	if _, err := s.GetItemPhoto(999999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("读取不存在照片应 ErrNotFound，实际 %v", err)
	}
}

func TestItems_CategoryAndLocationDeleteGuards(t *testing.T) {
	_, s := setup(t)
	cat, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_引用保护类目", DefaultItemType: store.ItemTypeAsset,
	})
	if err != nil {
		t.Fatalf("新建类目失败: %v", err)
	}
	loc, err := s.CreateLocation(store.CreateLocationInput{Name: "T_引用保护位置"})
	if err != nil {
		t.Fatalf("新建位置失败: %v", err)
	}
	it, err := s.CreateItem(store.CreateItemInput{
		Name: "T_引用物品", CategoryID: cat.ID, LocationID: &loc.ID,
	})
	if err != nil {
		t.Fatalf("新建物品失败: %v", err)
	}

	if err := s.DeleteItemCategory(cat.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("类目被物品引用时删除应 ErrInvalid，实际 %v", err)
	}
	if _, err := s.GetItemCategory(cat.ID); err != nil {
		t.Errorf("删除被拒后类目应保留: %v", err)
	}
	if err := s.DeleteLocation(loc.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("位置被物品引用时删除应 ErrInvalid，实际 %v", err)
	}
	if _, err := s.GetLocation(loc.ID); err != nil {
		t.Errorf("删除被拒后位置应保留: %v", err)
	}

	// 清空物品的位置引用后，位置可删；类目仍被引用不可删。
	if _, err := s.UpdateItem(it.ID, store.UpdateItemInput{ClearLocation: true}); err != nil {
		t.Fatalf("清空物品位置失败: %v", err)
	}
	if err := s.DeleteLocation(loc.ID); err != nil {
		t.Errorf("解除引用后位置应可删除: %v", err)
	}
	if err := s.DeleteItemCategory(cat.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("类目仍被引用应继续拒绝删除，实际 %v", err)
	}
}
