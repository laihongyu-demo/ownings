package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

func locInt64(v int64) *int64    { return &v }
func locString(v string) *string { return &v }

func TestLocations_CRUDAndTree(t *testing.T) {
	_, s := setup(t)

	// 不预置位置：初始为空树。
	initial, err := s.ListLocations()
	if err != nil {
		t.Fatalf("列出初始位置失败: %v", err)
	}
	if len(initial) != 0 {
		t.Fatalf("初始位置数 = %d，期望 0（不预置）", len(initial))
	}

	root, err := s.CreateLocation(store.CreateLocationInput{
		Name: " 家 ", Note: " 自住 ", LocationCode: " HOME ",
	})
	if err != nil {
		t.Fatalf("新建顶级位置失败: %v", err)
	}
	if root.Name != "家" || root.Note != "自住" || root.LocationCode != "HOME" ||
		root.ParentID != nil || root.StocktakeCycleDays != nil || root.CreatedAt.IsZero() {
		t.Errorf("新建顶级位置字段不符: %+v", root)
	}

	living, err := s.CreateLocation(store.CreateLocationInput{
		ParentID: &root.ID, Name: "客厅", Note: "一楼南侧",
		LocationCode: "HOME-LIVING", StocktakeCycleDays: locInt64(30),
	})
	if err != nil {
		t.Fatalf("新建二层位置失败: %v", err)
	}
	if living.ParentID == nil || *living.ParentID != root.ID ||
		living.StocktakeCycleDays == nil || *living.StocktakeCycleDays != 30 {
		t.Errorf("二层位置字段不符: %+v", living)
	}

	tv, err := s.CreateLocation(store.CreateLocationInput{
		ParentID: &living.ID, Name: "电视柜",
	})
	if err != nil {
		t.Fatalf("新建三层位置失败: %v", err)
	}
	if tv.ParentID == nil || *tv.ParentID != living.ID || tv.LocationCode != "" ||
		tv.StocktakeCycleDays != nil || tv.Note != "" {
		t.Errorf("三层位置默认字段不符: %+v", tv)
	}

	firstLayer, err := s.CreateLocation(store.CreateLocationInput{
		ParentID: &tv.ID, Name: "第一层", LocationCode: "HOME-LIVING-TV-1",
		StocktakeCycleDays: locInt64(7),
	})
	if err != nil {
		t.Fatalf("新建四层位置失败: %v", err)
	}

	// 列表为扁平数组，按 id 升序；四级父子链通过 ParentID 表达。
	list, err := s.ListLocations()
	if err != nil {
		t.Fatalf("列出位置失败: %v", err)
	}
	if len(list) != 4 {
		t.Fatalf("位置数 = %d，期望 4", len(list))
	}
	wantIDs := []int64{root.ID, living.ID, tv.ID, firstLayer.ID}
	for i, want := range wantIDs {
		if list[i].ID != want {
			t.Errorf("列表第 %d 项 id = %d，期望 %d（按 id 升序）", i, list[i].ID, want)
		}
	}
	if list[1].ParentID == nil || *list[1].ParentID != root.ID ||
		list[2].ParentID == nil || *list[2].ParentID != living.ID ||
		list[3].ParentID == nil || *list[3].ParentID != tv.ID {
		t.Errorf("四级父子链在列表中不完整: %+v", list)
	}

	// 只改备注：其他字段（名称、父级、位置码、盘点周期）原样保留。
	got, err := s.UpdateLocation(living.ID, store.UpdateLocationInput{Note: locString(" 一楼南侧窗边 ")})
	if err != nil {
		t.Fatalf("只改备注失败: %v", err)
	}
	if got.Note != "一楼南侧窗边" || got.Name != "客厅" || got.LocationCode != "HOME-LIVING" ||
		got.ParentID == nil || *got.ParentID != root.ID ||
		got.StocktakeCycleDays == nil || *got.StocktakeCycleDays != 30 {
		t.Errorf("只改备注后其他字段应保留: %+v", got)
	}

	// 位置码前后空白归一后仍是自己的码，不应被误判为重码。
	got, err = s.UpdateLocation(living.ID, store.UpdateLocationInput{LocationCode: locString("  HOME-LIVING  ")})
	if err != nil {
		t.Fatalf("保存自身位置码（带首尾空白）应成功: %v", err)
	}
	if got.LocationCode != "HOME-LIVING" {
		t.Errorf("位置码应去除首尾空白，实际 %q", got.LocationCode)
	}

	// 清空盘点周期 → NULL；其他字段不变。
	got, err = s.UpdateLocation(firstLayer.ID, store.UpdateLocationInput{ClearStocktakeCycleDays: true})
	if err != nil {
		t.Fatalf("清空盘点周期失败: %v", err)
	}
	if got.StocktakeCycleDays != nil {
		t.Errorf("清空后盘点周期应为 nil，实际 %d", *got.StocktakeCycleDays)
	}
	if got.LocationCode != "HOME-LIVING-TV-1" || got.Name != "第一层" {
		t.Errorf("清空盘点周期不应影响其他字段: %+v", got)
	}

	// 盘点周期上界 3650 合法；位置码清成空白串等价于未设置。
	got, err = s.UpdateLocation(firstLayer.ID, store.UpdateLocationInput{
		LocationCode: locString("   "), StocktakeCycleDays: locInt64(3650),
	})
	if err != nil {
		t.Fatalf("设置边界盘点周期/清空位置码失败: %v", err)
	}
	if got.LocationCode != "" || got.StocktakeCycleDays == nil || *got.StocktakeCycleDays != 3650 {
		t.Errorf("边界更新结果不符: %+v", got)
	}

	// 移动到另一个根下，再升为顶级。
	office, err := s.CreateLocation(store.CreateLocationInput{Name: "办公室", LocationCode: "OFFICE"})
	if err != nil {
		t.Fatalf("新建办公室失败: %v", err)
	}
	moved, err := s.UpdateLocation(tv.ID, store.UpdateLocationInput{ParentID: &office.ID})
	if err != nil {
		t.Fatalf("移动父级失败: %v", err)
	}
	if moved.ParentID == nil || *moved.ParentID != office.ID {
		t.Errorf("移动父级后 parent_id 不对: %v", moved.ParentID)
	}
	toRoot, err := s.UpdateLocation(tv.ID, store.UpdateLocationInput{ClearParent: true})
	if err != nil {
		t.Fatalf("清空父级失败: %v", err)
	}
	if toRoot.ParentID != nil {
		t.Errorf("清空父级后应为 nil，实际 %d", *toRoot.ParentID)
	}

	// 删除保护：有子位置拒绝；叶子可删；重复删除 ErrNotFound。
	if _, err := s.UpdateLocation(tv.ID, store.UpdateLocationInput{ParentID: &living.ID}); err != nil {
		t.Fatalf("重新挂回客厅失败: %v", err)
	}
	if err := s.DeleteLocation(root.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("有子位置时删除应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := s.GetLocation(root.ID); err != nil {
		t.Errorf("删除被拒后根位置应保留: %v", err)
	}
	if err := s.DeleteLocation(tv.ID); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("有孙级（第一层）的电视柜删除应被拒，实际 %v", err)
	}

	for _, id := range []int64{firstLayer.ID, tv.ID, living.ID, root.ID, office.ID} {
		if err := s.DeleteLocation(id); err != nil {
			t.Fatalf("删除叶子位置 %d 失败: %v", id, err)
		}
	}
	if err := s.DeleteLocation(firstLayer.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("重复删除应返回 ErrNotFound，实际 %v", err)
	}
	empty, err := s.ListLocations()
	if err != nil || len(empty) != 0 {
		t.Errorf("全部删除后列表应为空，实际 len=%d err=%v", len(empty), err)
	}

	if _, err := s.GetLocation(999999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("读取不存在位置应返回 ErrNotFound，实际 %v", err)
	}
	if _, err := s.UpdateLocation(999999, store.UpdateLocationInput{Name: locString("x")}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("更新不存在位置应返回 ErrNotFound，实际 %v", err)
	}
	if err := s.DeleteLocation(999999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("删除不存在位置应返回 ErrNotFound，实际 %v", err)
	}
}

func TestLocations_CreateValidation(t *testing.T) {
	_, s := setup(t)
	missing := int64(999999)

	cases := []struct {
		name string
		in   store.CreateLocationInput
	}{
		{"空名称", store.CreateLocationInput{Name: ""}},
		{"纯空白名称", store.CreateLocationInput{Name: "   "}},
		{"父级不存在", store.CreateLocationInput{Name: "T_无效父级", ParentID: &missing}},
		{"周期为 0", store.CreateLocationInput{Name: "T_周期0", StocktakeCycleDays: locInt64(0)}},
		{"周期为负", store.CreateLocationInput{Name: "T_周期负", StocktakeCycleDays: locInt64(-1)}},
		{"周期超过 3650", store.CreateLocationInput{Name: "T_周期大", StocktakeCycleDays: locInt64(3651)}},
	}
	for _, tc := range cases {
		if _, err := s.CreateLocation(tc.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", tc.name, err)
		}
	}

	// 边界值 1 与 3650 合法。
	root, err := s.CreateLocation(store.CreateLocationInput{
		Name: "T_边界根", LocationCode: "T_BOUND", StocktakeCycleDays: locInt64(1),
	})
	if err != nil {
		t.Fatalf("盘点周期 1 天应被接受: %v", err)
	}
	child, err := s.CreateLocation(store.CreateLocationInput{
		ParentID: &root.ID, Name: "T_边界子", LocationCode: "T_BOUND-CHILD", StocktakeCycleDays: locInt64(3650),
	})
	if err != nil {
		t.Fatalf("盘点周期 3650 天应被接受: %v", err)
	}
	if root.StocktakeCycleDays == nil || *root.StocktakeCycleDays != 1 ||
		child.StocktakeCycleDays == nil || *child.StocktakeCycleDays != 3650 {
		t.Errorf("边界盘点周期保存值不符: root=%v child=%v", root.StocktakeCycleDays, child.StocktakeCycleDays)
	}

	// 根级重名拒绝。
	if _, err := s.CreateLocation(store.CreateLocationInput{Name: "T_边界根"}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("根级重名应返回 ErrInvalid，实际 %v", err)
	}
	// 同父级下重名拒绝。
	if _, err := s.CreateLocation(store.CreateLocationInput{ParentID: &root.ID, Name: "T_边界子"}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("同父级下重名应返回 ErrInvalid，实际 %v", err)
	}
	// 不同父级下允许同名。
	otherRoot, err := s.CreateLocation(store.CreateLocationInput{Name: "T_另一个根"})
	if err != nil {
		t.Fatalf("新建另一个根失败: %v", err)
	}
	if _, err := s.CreateLocation(store.CreateLocationInput{ParentID: &otherRoot.ID, Name: "T_边界子"}); err != nil {
		t.Errorf("不同父级下允许同名: %v", err)
	}

	// 位置码：非空全局唯一（无论是否同父级），空 / 纯空白允许多个位置同时未设置。
	for _, tc := range []struct {
		name string
		code string
		pid  *int64
	}{
		{"重复根级位置码", "T_BOUND", nil},
		{"重复子级位置码", "T_BOUND-CHILD", &root.ID},
	} {
		_, err := s.CreateLocation(store.CreateLocationInput{Name: "T_" + tc.name, ParentID: tc.pid, LocationCode: tc.code})
		if !errors.Is(err, store.ErrInvalid) || !strings.Contains(err.Error(), "位置码") {
			t.Errorf("%s: 期望 ErrInvalid 且提示位置码，实际 %v", tc.name, err)
		}
	}
	for i, code := range []string{"", "   ", ""} {
		name := "T_空码" + string(rune('A'+i))
		l, err := s.CreateLocation(store.CreateLocationInput{Name: name, LocationCode: code})
		if err != nil {
			t.Errorf("第 %d 个空位置码应被接受: %v", i+1, err)
			continue
		}
		if l.LocationCode != "" {
			t.Errorf("空白位置码应归一为空串，实际 %q", l.LocationCode)
		}
	}
}

func TestLocations_UpdateValidation(t *testing.T) {
	_, s := setup(t)
	a, err := s.CreateLocation(store.CreateLocationInput{
		Name: "T_节点A", Note: "原备注", LocationCode: "T-A-CODE", StocktakeCycleDays: locInt64(30),
	})
	if err != nil {
		t.Fatalf("新建 A 失败: %v", err)
	}
	b, err := s.CreateLocation(store.CreateLocationInput{
		ParentID: &a.ID, Name: "T_节点B", LocationCode: "T-B-CODE",
	})
	if err != nil {
		t.Fatalf("新建 B 失败: %v", err)
	}
	c, err := s.CreateLocation(store.CreateLocationInput{
		ParentID: &b.ID, Name: "T_节点C", LocationCode: "T-C-CODE",
	})
	if err != nil {
		t.Fatalf("新建 C 失败: %v", err)
	}
	other, err := s.CreateLocation(store.CreateLocationInput{Name: "T_节点D", LocationCode: "T-D-CODE"})
	if err != nil {
		t.Fatalf("新建 D 失败: %v", err)
	}
	sibling, err := s.CreateLocation(store.CreateLocationInput{ParentID: &a.ID, Name: "T_节点E", LocationCode: "T-E-CODE"})
	if err != nil {
		t.Fatalf("新建 E 失败: %v", err)
	}
	missing := int64(999999)

	cases := []struct {
		name string
		id   int64
		in   store.UpdateLocationInput
	}{
		{"空名称", a.ID, store.UpdateLocationInput{Name: locString("   ")}},
		{"周期为 0", a.ID, store.UpdateLocationInput{StocktakeCycleDays: locInt64(0)}},
		{"周期为负", b.ID, store.UpdateLocationInput{StocktakeCycleDays: locInt64(-3)}},
		{"周期超过 3650", c.ID, store.UpdateLocationInput{StocktakeCycleDays: locInt64(3651)}},
		{"同时设置并清空父级", b.ID, store.UpdateLocationInput{ParentID: &other.ID, ClearParent: true}},
		{"同时设置并清空周期", a.ID, store.UpdateLocationInput{StocktakeCycleDays: locInt64(7), ClearStocktakeCycleDays: true}},
		{"父级不存在", b.ID, store.UpdateLocationInput{ParentID: &missing}},
		{"把自己设为父级", a.ID, store.UpdateLocationInput{ParentID: &a.ID}},
		{"挂到直接子级", a.ID, store.UpdateLocationInput{ParentID: &b.ID}},
		{"挂到后代", a.ID, store.UpdateLocationInput{ParentID: &c.ID}},
		{"根级重名", a.ID, store.UpdateLocationInput{Name: locString("T_节点D")}},
		{"同级重名", sibling.ID, store.UpdateLocationInput{Name: locString("T_节点B")}},
	}
	for _, tc := range cases {
		if _, err := s.UpdateLocation(tc.id, tc.in); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: 期望 ErrInvalid，实际 %v", tc.name, err)
		}
	}

	// 非空位置码全局唯一：改成其他位置的位置码应拒绝，并提示位置码。
	if _, err := s.UpdateLocation(c.ID, store.UpdateLocationInput{LocationCode: locString("T-D-CODE")}); !errors.Is(err, store.ErrInvalid) || !strings.Contains(err.Error(), "位置码") {
		t.Errorf("改成他人位置码应返回 ErrInvalid 且提示位置码，实际 %v", err)
	}

	// 失败更新不能留下半更新的数据。
	after, err := s.GetLocation(a.ID)
	if err != nil {
		t.Fatalf("重新读取 A 失败: %v", err)
	}
	if after.Name != "T_节点A" || after.Note != "原备注" || after.LocationCode != "T-A-CODE" ||
		after.ParentID != nil || after.StocktakeCycleDays == nil || *after.StocktakeCycleDays != 30 {
		t.Errorf("失败的更新不应改动数据: %+v", after)
	}

	// 合法更新：改名/备注（去空白）/周期上界，同时保留自己的位置码（带首尾空白）不算冲突。
	got, err := s.UpdateLocation(a.ID, store.UpdateLocationInput{
		Name: locString("T_节点A改"), Note: locString(" 新备注 "),
		LocationCode: locString("  T-A-CODE  "), StocktakeCycleDays: locInt64(3650),
	})
	if err != nil {
		t.Fatalf("合法更新失败: %v", err)
	}
	if got.Name != "T_节点A改" || got.Note != "新备注" || got.LocationCode != "T-A-CODE" ||
		got.ParentID != nil || got.StocktakeCycleDays == nil || *got.StocktakeCycleDays != 3650 {
		t.Errorf("合法更新结果不符: %+v", got)
	}

	// 把 C 从 B 下移到 A 下（非自己的后代目标，允许）；再升为顶级。
	if _, err := s.UpdateLocation(c.ID, store.UpdateLocationInput{ParentID: &a.ID}); err != nil {
		t.Errorf("移动 C 到 A 下应成功: %v", err)
	}
	rootC, err := s.UpdateLocation(c.ID, store.UpdateLocationInput{ClearParent: true})
	if err != nil {
		t.Fatalf("清空 C 的父级失败: %v", err)
	}
	if rootC.ParentID != nil {
		t.Errorf("清空父级后应为 nil，实际 %d", *rootC.ParentID)
	}
	if _, err := s.UpdateLocation(999999, store.UpdateLocationInput{Name: locString("x")}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("更新不存在位置应返回 ErrNotFound，实际 %v", err)
	}
}
