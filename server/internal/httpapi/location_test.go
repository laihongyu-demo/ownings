package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type apiLocation struct {
	ID                 int64  `json:"id"`
	ParentID           *int64 `json:"parent_id"`
	Name               string `json:"name"`
	Note               string `json:"note"`
	LocationCode       string `json:"location_code"`
	StocktakeCycleDays *int64 `json:"stocktake_cycle_days"`
	CreatedAt          string `json:"created_at"`
}

type apiLocationList struct {
	Locations []apiLocation `json:"locations"`
}

func locationList(t *testing.T, h http.Handler) apiLocationList {
	t.Helper()
	code, body := apiTestRequest(t, h, http.MethodGet, "/api/locations", nil)
	if code != http.StatusOK {
		t.Fatalf("列出位置状态码 = %d，响应 %s", code, body)
	}
	var list apiLocationList
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("解析位置列表失败: %v (%s)", err, body)
	}
	return list
}

func locationCreate(t *testing.T, h http.Handler, payload map[string]any) (apiLocation, map[string]json.RawMessage) {
	t.Helper()
	code, body := apiTestRequest(t, h, http.MethodPost, "/api/locations", payload)
	if code != http.StatusCreated {
		t.Fatalf("新建位置状态码 = %d，响应 %s", code, body)
	}
	var l apiLocation
	if err := json.Unmarshal(body, &l); err != nil {
		t.Fatalf("解析新建位置响应失败: %v (%s)", err, body)
	}
	return l, apiTestRaw(t, body)
}

func locationErrorText(body []byte) string {
	var m struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &m)
	return m.Error
}

func TestLocationAPI_ListAndCreate(t *testing.T) {
	h := newAPITestServer(t)

	// 初始为空数组而不是 null。
	code, body := apiTestRequest(t, h, http.MethodGet, "/api/locations", nil)
	if code != http.StatusOK {
		t.Fatalf("列出初始位置状态码 = %d，响应 %s", code, body)
	}
	initialRaw := apiTestRaw(t, body)
	if got := bytes.TrimSpace(initialRaw["locations"]); string(got) != "[]" {
		t.Errorf("初始列表 locations = %s，期望空数组 []", got)
	}

	// 顶级位置：可空字段 null 显式输出；文本字段去首尾空白。
	root, rootRaw := locationCreate(t, h, map[string]any{
		"name": " 家 ", "note": " 自住 ", "location_code": " HOME ",
	})
	if root.Name != "家" || root.Note != "自住" || root.LocationCode != "HOME" ||
		root.ParentID != nil || root.StocktakeCycleDays != nil || root.CreatedAt == "" {
		t.Errorf("新建顶级位置响应不符: %+v", root)
	}
	if got := apiTestJSONKeyString(rootRaw, "parent_id"); got != "null" {
		t.Errorf("根位置 parent_id = %s，期望 null", got)
	}
	if got := apiTestJSONKeyString(rootRaw, "stocktake_cycle_days"); got != "null" {
		t.Errorf("未设置盘点周期 = %s，期望 null", got)
	}

	// 二、三、四级位置。
	living, _ := locationCreate(t, h, map[string]any{
		"name": "客厅", "parent_id": root.ID, "note": "一楼", "location_code": "HOME-LIVING",
		"stocktake_cycle_days": 30,
	})
	if living.ParentID == nil || *living.ParentID != root.ID || living.Note != "一楼" ||
		living.LocationCode != "HOME-LIVING" || living.StocktakeCycleDays == nil || *living.StocktakeCycleDays != 30 {
		t.Errorf("二层位置响应不符: %+v", living)
	}
	tv, tvRaw := locationCreate(t, h, map[string]any{
		"name": "电视柜", "parent_id": living.ID,
	})
	if tv.ParentID == nil || *tv.ParentID != living.ID || tv.LocationCode != "" ||
		tv.Note != "" || tv.StocktakeCycleDays != nil {
		t.Errorf("三层位置默认值不符: %+v", tv)
	}
	if got := apiTestJSONKeyString(tvRaw, "location_code"); got != `""` {
		t.Errorf("未设置位置码 location_code = %s，期望空字符串", got)
	}
	layer4, _ := locationCreate(t, h, map[string]any{
		"name": "第一层", "parent_id": tv.ID, "location_code": "HOME-LIVING-TV-1",
		"stocktake_cycle_days": 3650,
	})
	if layer4.ParentID == nil || *layer4.ParentID != tv.ID ||
		layer4.StocktakeCycleDays == nil || *layer4.StocktakeCycleDays != 3650 {
		t.Errorf("四层位置响应不符: %+v", layer4)
	}

	// 列表返回 4 条扁平数据，按创建顺序，父子链完整。
	list := locationList(t, h)
	if len(list.Locations) != 4 {
		t.Fatalf("位置数 = %d，期望 4", len(list.Locations))
	}
	wantIDs := []int64{root.ID, living.ID, tv.ID, layer4.ID}
	for i, want := range wantIDs {
		if list.Locations[i].ID != want {
			t.Errorf("列表第 %d 项 id = %d，期望 %d", i, list.Locations[i].ID, want)
		}
	}
	if list.Locations[1].ParentID == nil || *list.Locations[1].ParentID != root.ID ||
		list.Locations[2].ParentID == nil || *list.Locations[2].ParentID != living.ID ||
		list.Locations[3].ParentID == nil || *list.Locations[3].ParentID != tv.ID {
		t.Errorf("列表中的父子链不完整: %+v", list.Locations)
	}

	// 非法新建 → 400 且带可读 error。
	badRequests := []struct {
		name    string
		payload any
		needle  string
	}{
		{"根级重名", map[string]any{"name": "家"}, "同名位置"},
		{"同级重名", map[string]any{"name": "客厅", "parent_id": root.ID}, "同名位置"},
		{"重复位置码", map[string]any{"name": "T_重复码", "location_code": "HOME"}, "位置码"},
		{"父级不存在", map[string]any{"name": "T_无效父级", "parent_id": 999999}, "上级位置"},
		{"周期为 0", map[string]any{"name": "T_周期0", "stocktake_cycle_days": 0}, "盘点周期"},
		{"周期超过 3650", map[string]any{"name": "T_周期大", "stocktake_cycle_days": 3651}, "盘点周期"},
		{"名称类型错误", map[string]any{"name": 123}, "JSON"},
		{"非法 JSON", "{", "JSON"},
	}
	for _, tc := range badRequests {
		code, resp := apiTestRequest(t, h, http.MethodPost, "/api/locations", tc.payload)
		if code != http.StatusBadRequest {
			t.Errorf("%s: 状态码 = %d，期望 400，响应 %s", tc.name, code, resp)
			continue
		}
		msg := locationErrorText(resp)
		if msg == "" {
			t.Errorf("%s: 响应缺少 error 文案: %s", tc.name, resp)
		} else if tc.needle != "" && !strings.Contains(msg, tc.needle) {
			t.Errorf("%s: 错误文案应包含 %q，实际 %q", tc.name, tc.needle, msg)
		}
	}

	// 失败的新建不应污染列表。
	if again := locationList(t, h); len(again.Locations) != 4 {
		t.Errorf("非法新建后位置数 = %d，期望仍为 4", len(again.Locations))
	}
}

func TestLocationAPI_PatchAndDelete(t *testing.T) {
	h := newAPITestServer(t)
	root, _ := locationCreate(t, h, map[string]any{"name": "T_API家", "location_code": "T-HOME"})
	child, _ := locationCreate(t, h, map[string]any{
		"name": "T_API客厅", "parent_id": root.ID, "location_code": "T-HOME-LIVING",
		"stocktake_cycle_days": 30, "note": "旧备注",
	})
	grandchild, _ := locationCreate(t, h, map[string]any{
		"name": "T_API柜子", "parent_id": child.ID, "stocktake_cycle_days": 14,
	})
	other, _ := locationCreate(t, h, map[string]any{"name": "T_API仓库", "location_code": "T-WAREHOUSE"})
	sibling, _ := locationCreate(t, h, map[string]any{"name": "T_API抽屉", "parent_id": child.ID})
	childPath := fmt.Sprintf("/api/locations/%d", child.ID)
	grandchildPath := fmt.Sprintf("/api/locations/%d", grandchild.ID)
	siblingPath := fmt.Sprintf("/api/locations/%d", sibling.ID)
	rootPath := fmt.Sprintf("/api/locations/%d", root.ID)
	otherPath := fmt.Sprintf("/api/locations/%d", other.ID)

	requireOK := func(step string, code int, body []byte) (apiLocation, map[string]json.RawMessage) {
		t.Helper()
		if code != http.StatusOK {
			t.Fatalf("%s: 状态码 = %d，响应 %s", step, code, body)
		}
		var l apiLocation
		if err := json.Unmarshal(body, &l); err != nil {
			t.Fatalf("%s: 解析响应失败: %v (%s)", step, err, body)
		}
		return l, apiTestRaw(t, body)
	}

	// 只改备注：其他字段（名称、父级、位置码、盘点周期）原样保留。
	code, body := apiTestRequest(t, h, http.MethodPatch, childPath, map[string]any{"note": " 新备注 "})
	got, _ := requireOK("只改备注", code, body)
	if got.Note != "新备注" || got.Name != "T_API客厅" || got.LocationCode != "T-HOME-LIVING" ||
		got.ParentID == nil || *got.ParentID != root.ID ||
		got.StocktakeCycleDays == nil || *got.StocktakeCycleDays != 30 {
		t.Errorf("只改备注后其他字段应保留: %+v", got)
	}

	// 显式 null / 空白串清空盘点周期与位置码。
	code, body = apiTestRequest(t, h, http.MethodPatch, grandchildPath, map[string]any{
		"stocktake_cycle_days": nil, "location_code": "   ",
	})
	got, raw := requireOK("清空周期与位置码", code, body)
	if got.StocktakeCycleDays != nil || got.LocationCode != "" {
		t.Errorf("清空结果不符: %+v", got)
	}
	if apiTestJSONKeyString(raw, "stocktake_cycle_days") != "null" {
		t.Errorf("清空后 stocktake_cycle_days 应为 null: %s", body)
	}
	if apiTestJSONKeyString(raw, "location_code") != `""` {
		t.Errorf("清空后 location_code 应为空串: %s", body)
	}
	if got.Name != "T_API柜子" || got.ParentID == nil || *got.ParentID != child.ID {
		t.Errorf("清空可空字段不应影响其他字段: %+v", got)
	}

	// 设置非空位置码与盘点周期；位置码全局唯一（包括跨父级）。
	code, body = apiTestRequest(t, h, http.MethodPatch, grandchildPath, map[string]any{
		"location_code": "T-GRANDCHILD", "stocktake_cycle_days": 7,
	})
	got, _ = requireOK("设置位置码与周期", code, body)
	if got.LocationCode != "T-GRANDCHILD" || got.StocktakeCycleDays == nil || *got.StocktakeCycleDays != 7 {
		t.Errorf("设置位置码/周期结果不符: %+v", got)
	}
	code, body = apiTestRequest(t, h, http.MethodPatch, grandchildPath, map[string]any{"location_code": "T-WAREHOUSE"})
	if code != http.StatusBadRequest || !strings.Contains(locationErrorText(body), "位置码") {
		t.Errorf("改成他人位置码应 400 且提示位置码，实际 %d %s", code, body)
	}
	// 保存自己的位置码（带空白）不算冲突。
	code, body = apiTestRequest(t, h, http.MethodPatch, grandchildPath, map[string]any{"location_code": "  T-GRANDCHILD  "})
	got, _ = requireOK("保存自身位置码", code, body)
	if got.LocationCode != "T-GRANDCHILD" {
		t.Errorf("自身位置码归一化失败: %+v", got)
	}

	// parent_id:null 升为顶级；再挂回原父级。
	code, body = apiTestRequest(t, h, http.MethodPatch, childPath, map[string]any{"parent_id": nil})
	got, raw = requireOK("清空父级", code, body)
	if got.ParentID != nil || apiTestJSONKeyString(raw, "parent_id") != "null" {
		t.Errorf("parent_id:null 后应为顶级且返回 null: %+v %s", got, body)
	}
	code, body = apiTestRequest(t, h, http.MethodPatch, childPath, map[string]any{"parent_id": root.ID})
	got, _ = requireOK("挂回原父级", code, body)
	if got.ParentID == nil || *got.ParentID != root.ID {
		t.Errorf("挂回原父级失败: %+v", got)
	}

	// 成环：根挂到后代下、自己挂到自己下均 400，数据保持不变。
	code, body = apiTestRequest(t, h, http.MethodPatch, rootPath, map[string]any{"parent_id": grandchild.ID})
	if code != http.StatusBadRequest || !strings.Contains(locationErrorText(body), "后代") {
		t.Errorf("根挂到后代下应 400 且提示后代，实际 %d %s", code, body)
	}
	code, body = apiTestRequest(t, h, http.MethodPatch, grandchildPath, map[string]any{"parent_id": grandchild.ID})
	if code != http.StatusBadRequest {
		t.Errorf("自己挂到自己下应 400，实际 %d %s", code, body)
	}
	rootStillRoot := false
	for _, l := range locationList(t, h).Locations {
		if l.ID == root.ID {
			rootStillRoot = l.ParentID == nil
		}
	}
	if !rootStillRoot {
		t.Error("成环更新被拒后根位置应保持为顶级")
	}

	// 其他非法 PATCH → 400；未知 ID → 404；非法 ID → 400。
	for _, tc := range []struct {
		name    string
		path    string
		payload any
	}{
		{"空名称", childPath, map[string]any{"name": "   "}},
		{"周期为 0", childPath, map[string]any{"stocktake_cycle_days": 0}},
		{"周期超过 3650", childPath, map[string]any{"stocktake_cycle_days": 3651}},
		{"父级不存在", childPath, map[string]any{"parent_id": 999999}},
		{"同级重名", grandchildPath, map[string]any{"name": "T_API抽屉"}},
		{"根级重名", otherPath, map[string]any{"name": "T_API家"}},
		{"名称类型错误", childPath, map[string]any{"name": 123}},
		{"位置码类型错误", childPath, map[string]any{"location_code": 123}},
		{"非法 JSON", childPath, "{"},
	} {
		code, resp := apiTestRequest(t, h, http.MethodPatch, tc.path, tc.payload)
		if code != http.StatusBadRequest {
			t.Errorf("%s: 状态码 = %d，期望 400，响应 %s", tc.name, code, resp)
		}
	}
	if code, resp := apiTestRequest(t, h, http.MethodPatch, "/api/locations/999999", map[string]any{"name": "x"}); code != http.StatusNotFound {
		t.Errorf("更新不存在位置状态码 = %d，期望 404，响应 %s", code, resp)
	}
	if code, resp := apiTestRequest(t, h, http.MethodPatch, "/api/locations/abc", map[string]any{"name": "x"}); code != http.StatusBadRequest {
		t.Errorf("非法 ID 状态码 = %d，期望 400，响应 %s", code, resp)
	}

	// 删除：有子位置 → 400；叶子 → 204；重复删除 → 404。
	if code, resp := apiTestRequest(t, h, http.MethodDelete, rootPath, nil); code != http.StatusBadRequest {
		t.Errorf("删除有子位置状态码 = %d，期望 400，响应 %s", code, resp)
	} else if !strings.Contains(locationErrorText(resp), "子位置") {
		t.Errorf("拒绝删除时应说明有子位置，实际 %s", resp)
	}
	if code, resp := apiTestRequest(t, h, http.MethodDelete, grandchildPath, nil); code != http.StatusNoContent {
		t.Errorf("删除叶子状态码 = %d，期望 204，响应 %s", code, resp)
	} else if len(resp) != 0 {
		t.Errorf("204 响应不应带响应体: %s", resp)
	}
	if code, _ := apiTestRequest(t, h, http.MethodDelete, grandchildPath, nil); code != http.StatusNotFound {
		t.Errorf("重复删除状态码 = %d，期望 404", code)
	}
	for _, path := range []string{siblingPath, childPath, rootPath, otherPath} {
		if code, resp := apiTestRequest(t, h, http.MethodDelete, path, nil); code != http.StatusNoContent {
			t.Errorf("按叶子顺序删除 %s 状态码 = %d，期望 204，响应 %s", path, code, resp)
		}
	}
	if list := locationList(t, h); len(list.Locations) != 0 {
		t.Errorf("全部删除后位置数 = %d，期望 0", len(list.Locations))
	}
	if code, _ := apiTestRequest(t, h, http.MethodDelete, "/api/locations/999999", nil); code != http.StatusNotFound {
		t.Errorf("删除不存在位置状态码 = %d，期望 404", code)
	}
	if code, _ := apiTestRequest(t, h, http.MethodDelete, "/api/locations/abc", nil); code != http.StatusBadRequest {
		t.Errorf("删除非法 ID 状态码 = %d，期望 400", code)
	}
}
