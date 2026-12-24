package store_test

import (
	"errors"
	"math"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func itemInt64(v int64) *int64       { return &v }
func itemFloat64(v float64) *float64 { return &v }
func itemString(v string) *string    { return &v }
func itemBool(v bool) *bool          { return &v }

// 预置类目只写需求明确的默认值：资产类 ρ 与消耗品效期跟踪开关；
// 预期周期、临期天数留空，suggest_create_item 全部默认关（任务包裁决）。
func TestItemCategories_Seeds(t *testing.T) {
	_, s := setup(t)
	list, err := s.ListItemCategories()
	if err != nil {
		t.Fatalf("列出物品类目失败: %v", err)
	}
	if len(list) != 9 {
		t.Fatalf("预置类目数 = %d，期望 9", len(list))
	}
	byName := make(map[string]store.ItemCategory, len(list))
	for _, c := range list {
		byName[c.Name] = c
		if c.ID <= 0 || c.ParentID != nil || c.CreatedAt.IsZero() {
			t.Errorf("预置类目 %q 基础字段异常: %+v", c.Name, c)
		}
		if c.DefaultPeriodDays != nil || c.DefaultExpireWarnDays != nil || c.SuggestCreateItem {
			t.Errorf("预置类目 %q 的留空/默认字段不符: %+v", c.Name, c)
		}
	}

	assets := map[string]float64{"电子/数码": 0.20, "服装/鞋": 0.05, "家具/大件": 0.30}
	for name, wantRatio := range assets {
		c, ok := byName[name]
		if !ok {
			t.Errorf("缺少预置资产类目 %q", name)
			continue
		}
		if c.DefaultItemType != store.ItemTypeAsset {
			t.Errorf("%s 类型 = %q，期望 asset", name, c.DefaultItemType)
		}
		if c.ResidualRatio == nil || math.Abs(*c.ResidualRatio-wantRatio) > 1e-9 {
			t.Errorf("%s ρ = %v，期望 %v", name, c.ResidualRatio, wantRatio)
		}
		if c.DefaultExpiryTracking {
			t.Errorf("%s 是资产类，效期开关应默认关", name)
		}
	}

	consumables := map[string]bool{
		"食品": true, "生鲜": true, "药品": true, "化妆品": true,
		"纸品": false, "清洁剂": false,
	}
	for name, wantTracking := range consumables {
		c, ok := byName[name]
		if !ok {
			t.Errorf("缺少预置消耗品类目 %q", name)
			continue
		}
		if c.DefaultItemType != store.ItemTypeConsumable {
			t.Errorf("%s 类型 = %q，期望 consumable", name, c.DefaultItemType)
		}
		if c.ResidualRatio != nil {
			t.Errorf("%s 消耗品类 ρ 应留空，实际 %v", name, *c.ResidualRatio)
		}
		if c.DefaultExpiryTracking != wantTracking {
			t.Errorf("%s 效期跟踪默认 = %v，期望 %v", name, c.DefaultExpiryTracking, wantTracking)
		}
	}
}

func TestItemCategories_CRUDAndTemplates(t *testing.T) {
	_, s := setup(t)

	period, warn, ratio := int64(1095), int64(15), 0.2
	root, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: " T_数码 ", DefaultItemType: store.ItemTypeAsset,
		DefaultPeriodDays: &period, DefaultExpireWarnDays: &warn,
		ResidualRatio: &ratio, SuggestCreateItem: true,
	})
	if err != nil {
		t.Fatalf("新建根类目失败: %v", err)
	}
	if root.Name != "T_数码" {
		t.Errorf("名称应去除首尾空白，实际 %q", root.Name)
	}
	if root.ParentID != nil || root.DefaultItemType != store.ItemTypeAsset ||
		root.DefaultPeriodDays == nil || *root.DefaultPeriodDays != 1095 ||
		root.DefaultExpireWarnDays == nil || *root.DefaultExpireWarnDays != 15 ||
		root.ResidualRatio == nil || math.Abs(*root.ResidualRatio-0.2) > 1e-9 ||
		root.DefaultExpiryTracking || !root.SuggestCreateItem {
		t.Errorf("新建根类目字段不符: %+v", root)
	}

	childPeriod, zeroRatio := int64(730), 0.0
	child, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		ParentID: &root.ID, Name: "T_手机", DefaultItemType: store.ItemTypeAsset,
		DefaultPeriodDays: &childPeriod, ResidualRatio: &zeroRatio,
	})
	if err != nil {
		t.Fatalf("新建子类目失败: %v", err)
	}
	if child.ParentID == nil || *child.ParentID != root.ID {
		t.Fatalf("子类目 parent_id 不对: %v", child.ParentID)
	}
	if child.ResidualRatio == nil || *child.ResidualRatio != 0 {
		t.Errorf("ρ=0 是合法覆盖值，必须原样保存且不为 NULL: %v", child.ResidualRatio)
	}
	if child.DefaultExpireWarnDays != nil || child.DefaultExpiryTracking || child.SuggestCreateItem {
		t.Errorf("子类目未设置的默认字段不符: %+v", child)
	}

	list, err := s.ListItemCategories()
	if err != nil {
		t.Fatalf("列出物品类目失败: %v", err)
	}
	if len(list) != 11 {
		t.Errorf("列表应有 9 个预置 + 2 个新建，实际 %d", len(list))
	}

	// 局部更新模板，不改动未传入的字段（周期仍应保留 730）。
	updated, err := s.UpdateItemCategory(child.ID, store.UpdateItemCategoryInput{
		Name: itemString("T_手机改名"), DefaultItemType: itemString(store.ItemTypeConsumable),
		DefaultExpireWarnDays: itemInt64(7), ResidualRatio: itemFloat64(0),
		DefaultExpiryTracking: itemBool(true), SuggestCreateItem: itemBool(false),
	})
	if err != nil {
		t.Fatalf("更新子类目失败: %v", err)
	}
	if updated.Name != "T_手机改名" || updated.DefaultItemType != store.ItemTypeConsumable ||
		updated.DefaultPeriodDays == nil || *updated.DefaultPeriodDays != 730 ||
		updated.DefaultExpireWarnDays == nil || *updated.DefaultExpireWarnDays != 7 ||
		updated.ResidualRatio == nil || *updated.ResidualRatio != 0 ||
		!updated.DefaultExpiryTracking || updated.SuggestCreateItem {
		t.Errorf("局部更新结果不符: %+v", updated)
	}

	// 显式清空可空字段，必须回到 NULL；名称等非空字段保持不变。
	cleared, err := s.UpdateItemCategory(child.ID, store.UpdateItemCategoryInput{
		ClearDefaultPeriodDays: true, ClearDefaultExpireWarnDays: true, ClearResidualRatio: true,
	})
	if err != nil {
		t.Fatalf("清空可空模板字段失败: %v", err)
	}
	if cleared.DefaultPeriodDays != nil || cleared.DefaultExpireWarnDays != nil || cleared.ResidualRatio != nil {
		t.Errorf("清空后的可空字段应为 nil: %+v", cleared)
	}
	if cleared.Name != "T_手机改名" || !cleared.DefaultExpiryTracking {
		t.Errorf("清空可空字段不应影响其他字段: %+v", cleared)
	}

	otherRoot, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_其他根", DefaultItemType: store.ItemTypeConsumable,
	})
	if err != nil {
		t.Fatalf("新建第二个根类目失败: %v", err)
	}
	moved, err := s.UpdateItemCategory(child.ID, store.UpdateItemCategoryInput{ParentID: &otherRoot.ID})
	if err != nil {
		t.Fatalf("移动父级失败: %v", err)
	}
	if moved.ParentID == nil || *moved.ParentID != otherRoot.ID {
		t.Errorf("移动父级后 parent_id 不对: %v", moved.ParentID)
	}
	toRoot, err := s.UpdateItemCategory(child.ID, store.UpdateItemCategoryInput{ClearParent: true})
	if err != nil {
		t.Fatalf("清空父级（升为根类目）失败: %v", err)
	}
	if toRoot.ParentID != nil {
		t.Errorf("清空父级后 parent_id 应为 nil，实际 %v", *toRoot.ParentID)
	}

	// 删除：有子类目拒绝；叶子可删；重复删除返回 ErrNotFound。
	if _, err := s.UpdateItemCategory(child.ID, store.UpdateItemCategoryInput{ParentID: &root.ID}); err != nil {
		t.Fatalf("重新挂到根类目失败: %v", err)
	}
	if err := s.DeleteItemCategory(root.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("有子类目时删除应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := s.GetItemCategory(root.ID); err != nil {
		t.Errorf("删除被拒后根类目应保留: %v", err)
	}
	if err := s.DeleteItemCategory(child.ID); err != nil {
		t.Fatalf("删除叶子类目失败: %v", err)
	}
	if err := s.DeleteItemCategory(child.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复删除应返回 ErrNotFound，实际 %v", err)
	}
	if err := s.DeleteItemCategory(root.ID); err != nil {
		t.Fatalf("删除已无子级的根类目失败: %v", err)
	}
	if _, err := s.GetItemCategory(root.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("删除后查询应返回 ErrNotFound，实际 %v", err)
	}
	if _, err := s.UpdateItemCategory(999999, store.UpdateItemCategoryInput{Name: itemString("x")}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("更新不存在的类目应返回 ErrNotFound，实际 %v", err)
	}
	if err := s.DeleteItemCategory(999999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("删除不存在的类目应返回 ErrNotFound，实际 %v", err)
	}
}

func TestItemCategories_CreateValidation(t *testing.T) {
	_, s := setup(t)
	missing := int64(999999)

	cases := []struct {
		name string
		in   store.CreateItemCategoryInput
	}{
		{"空名称", store.CreateItemCategoryInput{Name: "  ", DefaultItemType: store.ItemTypeAsset}},
		{"空类型", store.CreateItemCategoryInput{Name: "T_无效类型1"}},
		{"未知类型", store.CreateItemCategoryInput{Name: "T_无效类型2", DefaultItemType: "other"}},
		{"父级不存在", store.CreateItemCategoryInput{Name: "T_无效父级", DefaultItemType: store.ItemTypeAsset, ParentID: &missing}},
		{"周期为 0", store.CreateItemCategoryInput{Name: "T_周期0", DefaultItemType: store.ItemTypeAsset, DefaultPeriodDays: itemInt64(0)}},
		{"周期为负", store.CreateItemCategoryInput{Name: "T_周期负", DefaultItemType: store.ItemTypeAsset, DefaultPeriodDays: itemInt64(-3)}},
		{"临期为 0", store.CreateItemCategoryInput{Name: "T_临期0", DefaultItemType: store.ItemTypeConsumable, DefaultExpireWarnDays: itemInt64(0)}},
		{"临期为负", store.CreateItemCategoryInput{Name: "T_临期负", DefaultItemType: store.ItemTypeConsumable, DefaultExpireWarnDays: itemInt64(-1)}},
		{"ρ 为负", store.CreateItemCategoryInput{Name: "T_ρ负", DefaultItemType: store.ItemTypeAsset, ResidualRatio: itemFloat64(-0.01)}},
		{"ρ 大于 1", store.CreateItemCategoryInput{Name: "T_ρ大", DefaultItemType: store.ItemTypeAsset, ResidualRatio: itemFloat64(1.01)}},
		{"ρ 为 NaN", store.CreateItemCategoryInput{Name: "T_ρNaN", DefaultItemType: store.ItemTypeAsset, ResidualRatio: itemFloat64(math.NaN())}},
		{"ρ 为 Inf", store.CreateItemCategoryInput{Name: "T_ρInf", DefaultItemType: store.ItemTypeAsset, ResidualRatio: itemFloat64(math.Inf(1))}},
		{"根类目重名（预置）", store.CreateItemCategoryInput{Name: "电子/数码", DefaultItemType: store.ItemTypeAsset}},
	}
	for _, tc := range cases {
		if _, err := s.CreateItemCategory(tc.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", tc.name, err)
		}
	}

	// 合法边界：ρ=0、ρ=1、最小正整数周期与临期天数。
	edge, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_边界", DefaultItemType: store.ItemTypeAsset,
		DefaultPeriodDays: itemInt64(1), DefaultExpireWarnDays: itemInt64(1),
		ResidualRatio: itemFloat64(0),
	})
	if err != nil {
		t.Fatalf("合法边界值应被接受: %v", err)
	}
	if edge.ResidualRatio == nil || *edge.ResidualRatio != 0 {
		t.Errorf("ρ=0 应原样保存: %+v", edge)
	}
	if _, err := s.UpdateItemCategory(edge.ID, store.UpdateItemCategoryInput{ResidualRatio: itemFloat64(1)}); err != nil {
		t.Errorf("ρ=1 应被接受: %v", err)
	}

	// 同级重名：根与根、同一父级下均拒绝；不同父级下允许同名。
	parentA, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_父A", DefaultItemType: store.ItemTypeAsset})
	if err != nil {
		t.Fatalf("新建父A失败: %v", err)
	}
	parentB, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_父B", DefaultItemType: store.ItemTypeAsset})
	if err != nil {
		t.Fatalf("新建父B失败: %v", err)
	}
	if _, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_同名", DefaultItemType: store.ItemTypeAsset, ParentID: &parentA.ID}); err != nil {
		t.Fatalf("首次建子级失败: %v", err)
	}
	if _, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_同名", DefaultItemType: store.ItemTypeAsset, ParentID: &parentA.ID}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同父级下重名应被拒绝，实际 %v", err)
	}
	if _, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_同名", DefaultItemType: store.ItemTypeAsset, ParentID: &parentB.ID}); err != nil {
		t.Errorf("不同父级下允许同名: %v", err)
	}
}

func TestItemCategories_UpdateValidation(t *testing.T) {
	_, s := setup(t)
	root, err := s.CreateItemCategory(store.CreateItemCategoryInput{
		Name: "T_校验根", DefaultItemType: store.ItemTypeAsset,
		DefaultPeriodDays: itemInt64(30), ResidualRatio: itemFloat64(0.1),
	})
	if err != nil {
		t.Fatalf("新建根类目失败: %v", err)
	}
	other, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_校验另一个根", DefaultItemType: store.ItemTypeAsset})
	if err != nil {
		t.Fatalf("新建第二个根类目失败: %v", err)
	}

	cases := []struct {
		name string
		id   int64
		in   store.UpdateItemCategoryInput
	}{
		{"空名称", root.ID, store.UpdateItemCategoryInput{Name: itemString("   ")}},
		{"非法类型", root.ID, store.UpdateItemCategoryInput{DefaultItemType: itemString("other")}},
		{"父级不存在", root.ID, store.UpdateItemCategoryInput{ParentID: itemInt64(999999)}},
		{"周期为 0", root.ID, store.UpdateItemCategoryInput{DefaultPeriodDays: itemInt64(0)}},
		{"临期为负", root.ID, store.UpdateItemCategoryInput{DefaultExpireWarnDays: itemInt64(-2)}},
		{"ρ 大于 1", root.ID, store.UpdateItemCategoryInput{ResidualRatio: itemFloat64(1.5)}},
		{"ρ 为 NaN", root.ID, store.UpdateItemCategoryInput{ResidualRatio: itemFloat64(math.NaN())}},
		{"ρ 为 -Inf", root.ID, store.UpdateItemCategoryInput{ResidualRatio: itemFloat64(math.Inf(-1))}},
		{"同时设置并清空父级", root.ID, store.UpdateItemCategoryInput{ParentID: &other.ID, ClearParent: true}},
		{"同时设置并清空周期", root.ID, store.UpdateItemCategoryInput{DefaultPeriodDays: itemInt64(10), ClearDefaultPeriodDays: true}},
		{"同时设置并清空临期", root.ID, store.UpdateItemCategoryInput{DefaultExpireWarnDays: itemInt64(10), ClearDefaultExpireWarnDays: true}},
		{"同时设置并清空 ρ", root.ID, store.UpdateItemCategoryInput{ResidualRatio: itemFloat64(0.2), ClearResidualRatio: true}},
		{"根级重名为预置类目", root.ID, store.UpdateItemCategoryInput{Name: itemString("家具/大件")}},
		{"根级重名为另一根", root.ID, store.UpdateItemCategoryInput{Name: itemString("T_校验另一个根")}},
		{"把自己设为父级", root.ID, store.UpdateItemCategoryInput{ParentID: &root.ID}},
	}
	for _, tc := range cases {
		if _, err := s.UpdateItemCategory(tc.id, tc.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", tc.name, err)
		}
	}

	// 校验失败不能留下半更新的数据。
	after, err := s.GetItemCategory(root.ID)
	if err != nil {
		t.Fatalf("重新读取根类目失败: %v", err)
	}
	if after.Name != "T_校验根" || after.ParentID != nil || after.DefaultPeriodDays == nil ||
		*after.DefaultPeriodDays != 30 || after.ResidualRatio == nil || *after.ResidualRatio != 0.1 {
		t.Errorf("失败的更新不应改动数据: %+v", after)
	}

	// 父子链 A → B → C：A 不能挂到自己的子或孙下。
	a := root
	b, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_环B", DefaultItemType: store.ItemTypeAsset, ParentID: &a.ID})
	if err != nil {
		t.Fatalf("新建 B 失败: %v", err)
	}
	c, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_环C", DefaultItemType: store.ItemTypeAsset, ParentID: &b.ID})
	if err != nil {
		t.Fatalf("新建 C 失败: %v", err)
	}
	if _, err := s.UpdateItemCategory(a.ID, store.UpdateItemCategoryInput{ParentID: &b.ID}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("挂到直接子级应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := s.UpdateItemCategory(a.ID, store.UpdateItemCategoryInput{ParentID: &c.ID}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("挂到后代应返回 ErrInvalid，实际 %v", err)
	}

	// 同一父级下改名为已有兄弟名应拒绝。
	d, err := s.CreateItemCategory(store.CreateItemCategoryInput{Name: "T_环D", DefaultItemType: store.ItemTypeAsset, ParentID: &a.ID})
	if err != nil {
		t.Fatalf("新建 D 失败: %v", err)
	}
	if _, err := s.UpdateItemCategory(d.ID, store.UpdateItemCategoryInput{Name: itemString("T_环B")}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同级改名冲突应返回 ErrInvalid，实际 %v", err)
	}
	// 移出父级成为根类目后，名字不再与 a 下的兄弟冲突（根级没有同名 T_环B）。
	if _, err := s.UpdateItemCategory(b.ID, store.UpdateItemCategoryInput{ClearParent: true}); err != nil {
		t.Errorf("子级升为根类目应成功: %v", err)
	}
}
