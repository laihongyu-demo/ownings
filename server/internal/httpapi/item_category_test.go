package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/db"
	"github.com/laihongyu-demo/ownings/server/internal/httpapi"
	"github.com/laihongyu-demo/ownings/server/internal/migrate"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

type apiItemCategory struct {
	ID                    int64    `json:"id"`
	ParentID              *int64   `json:"parent_id"`
	Name                  string   `json:"name"`
	DefaultItemType       string   `json:"default_item_type"`
	DefaultPeriodDays     *int64   `json:"default_period_days"`
	DefaultExpireWarnDays *int64   `json:"default_expire_warn_days"`
	ResidualRatio         *float64 `json:"residual_ratio"`
	DefaultExpiryTracking bool     `json:"default_expiry_tracking"`
	SuggestCreateItem     bool     `json:"suggest_create_item"`
	CreatedAt             string   `json:"created_at"`
}

type apiItemCategoryList struct {
	Categories []apiItemCategory `json:"categories"`
}

func newAPITestServerAndData(t *testing.T) (http.Handler, string) {
	t.Helper()
	dataDir := t.TempDir()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := migrate.Up(d, migrate.UpOptions{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return httpapi.New(store.New(d), dataDir).Routes(), dataDir
}

func newAPITestServer(t *testing.T) http.Handler {
	t.Helper()
	h, _ := newAPITestServerAndData(t)
	return h
}

// apiTestRequest 发本机请求（L0 放行，无需配对）。body 为 string 时按原始文本发送，
// 其他值用 JSON 编码；用于覆盖非法 JSON 与带 null 的 PATCH。
func apiTestRequest(t *testing.T, h http.Handler, method, path string, body any) (int, []byte) {
	t.Helper()
	var reader *bytes.Reader
	switch v := body.(type) {
	case nil:
		reader = bytes.NewReader(nil)
	case string:
		reader = bytes.NewReader([]byte(v))
	default:
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("构造请求体失败: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func apiTestRaw(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("响应不是 JSON 对象: %v (%s)", err, body)
	}
	return m
}

func itemList(t *testing.T, h http.Handler) apiItemCategoryList {
	t.Helper()
	code, body := apiTestRequest(t, h, http.MethodGet, "/api/item-categories", nil)
	if code != http.StatusOK {
		t.Fatalf("列出物品类目状态码 = %d，响应 %s", code, body)
	}
	var list apiItemCategoryList
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("解析物品类目列表失败: %v (%s)", err, body)
	}
	return list
}

func itemCreate(t *testing.T, h http.Handler, payload map[string]any) (apiItemCategory, map[string]json.RawMessage) {
	t.Helper()
	code, body := apiTestRequest(t, h, http.MethodPost, "/api/item-categories", payload)
	if code != http.StatusCreated {
		t.Fatalf("新建物品类目状态码 = %d，响应 %s", code, body)
	}
	var c apiItemCategory
	if err := json.Unmarshal(body, &c); err != nil {
		t.Fatalf("解析新建响应失败: %v (%s)", err, body)
	}
	return c, apiTestRaw(t, body)
}

func apiTestJSONKeyString(raw map[string]json.RawMessage, key string) string {
	return strings.TrimSpace(string(raw[key]))
}

func TestItemCategoryAPI_ListAndCreate(t *testing.T) {
	h := newAPITestServer(t)

	// 列表：9 个预置类目，可空字段以 null 显式返回，便于前端区分未设置与 0。
	code, body := apiTestRequest(t, h, http.MethodGet, "/api/item-categories", nil)
	if code != http.StatusOK {
		t.Fatalf("列出初始类目状态码 = %d，响应 %s", code, body)
	}
	var rawList struct {
		Categories []map[string]json.RawMessage `json:"categories"`
	}
	if err := json.Unmarshal(body, &rawList); err != nil {
		t.Fatalf("解析初始列表失败: %v", err)
	}
	if len(rawList.Categories) != 9 {
		t.Fatalf("预置类目数 = %d，期望 9", len(rawList.Categories))
	}
	var electronicsRaw map[string]json.RawMessage
	for _, m := range rawList.Categories {
		var name string
		_ = json.Unmarshal(m["name"], &name)
		if name == "电子/数码" {
			electronicsRaw = m
		}
	}
	if electronicsRaw == nil {
		t.Fatal("列表中没有预置的「电子/数码」")
	}
	if got := apiTestJSONKeyString(electronicsRaw, "residual_ratio"); got != "0.2" {
		t.Errorf("电子/数码 residual_ratio = %s，期望 0.2", got)
	}
	if got := apiTestJSONKeyString(electronicsRaw, "default_period_days"); got != "null" {
		t.Errorf("电子/数码 default_period_days = %s，期望显式 null", got)
	}
	if got := apiTestJSONKeyString(electronicsRaw, "default_expire_warn_days"); got != "null" {
		t.Errorf("电子/数码 default_expire_warn_days = %s，期望显式 null", got)
	}

	// 新建根类目：完整模板字段。
	root, rootRaw := itemCreate(t, h, map[string]any{
		"name": " T_API根 ", "default_item_type": "asset",
		"default_period_days": 1095, "default_expire_warn_days": 15,
		"residual_ratio": 0.2, "default_expiry_tracking": false, "suggest_create_item": true,
	})
	if root.Name != "T_API根" || root.ParentID != nil || root.DefaultItemType != "asset" ||
		root.DefaultPeriodDays == nil || *root.DefaultPeriodDays != 1095 ||
		root.DefaultExpireWarnDays == nil || *root.DefaultExpireWarnDays != 15 ||
		root.ResidualRatio == nil || *root.ResidualRatio != 0.2 ||
		root.DefaultExpiryTracking || !root.SuggestCreateItem || root.CreatedAt == "" {
		t.Errorf("新建根类目响应不符: %+v", root)
	}
	if got := apiTestJSONKeyString(rootRaw, "parent_id"); got != "null" {
		t.Errorf("根类目 parent_id = %s，期望 null", got)
	}

	// 新建子类目：ρ=0 必须返回数字 0 而不是 null。
	child, childRaw := itemCreate(t, h, map[string]any{
		"name": "T_API子", "parent_id": root.ID, "default_item_type": "asset",
		"default_period_days": 365, "residual_ratio": 0,
	})
	if child.ParentID == nil || *child.ParentID != root.ID {
		t.Errorf("子类目 parent_id 不对: %v", child.ParentID)
	}
	if child.ResidualRatio == nil || *child.ResidualRatio != 0 {
		t.Errorf("ρ=0 应保存为数值 0: %v", child.ResidualRatio)
	}
	if got := apiTestJSONKeyString(childRaw, "residual_ratio"); got != "0" {
		t.Errorf("ρ=0 在 JSON 中 = %s，期望 0", got)
	}
	if got := apiTestJSONKeyString(childRaw, "default_expire_warn_days"); got != "null" {
		t.Errorf("未设置的临期天数 = %s，期望 null", got)
	}

	// 列表应变为 11 条。
	if list := itemList(t, h); len(list.Categories) != 11 {
		t.Errorf("新建后类目数 = %d，期望 11", len(list.Categories))
	}

	// 错误路径：重名、非法类型、非法 ρ、非法 JSON 均为 400。
	badRequests := []struct {
		name    string
		payload any
	}{
		{"根级重名", map[string]any{"name": "T_API根", "default_item_type": "asset"}},
		{"重名预置", map[string]any{"name": "食品", "default_item_type": "consumable"}},
		{"非法物品类型", map[string]any{"name": "T_API坏类型", "default_item_type": "weird"}},
		{"ρ 越界", map[string]any{"name": "T_API坏ρ", "default_item_type": "asset", "residual_ratio": 1.5}},
		{"周期为 0", map[string]any{"name": "T_API坏周期", "default_item_type": "asset", "default_period_days": 0}},
		{"小数周期", map[string]any{"name": "T_API小数周期", "default_item_type": "asset", "default_period_days": 1.5}},
		{"非法 JSON", "{"},
	}
	for _, tc := range badRequests {
		code, resp := apiTestRequest(t, h, http.MethodPost, "/api/item-categories", tc.payload)
		if code != http.StatusBadRequest {
			t.Errorf("%s: 状态码 = %d，期望 400，响应 %s", tc.name, code, resp)
			continue
		}
		var errBody struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(resp, &errBody); err != nil || errBody.Error == "" {
			t.Errorf("%s: 错误响应应带 error 文案: %s", tc.name, resp)
		}
	}

	// 既有交易分类接口不受影响，仍是 V0006 预置的 14 个交易分类。
	code, legacy := apiTestRequest(t, h, http.MethodGet, "/api/categories", nil)
	if code != http.StatusOK {
		t.Fatalf("交易分类接口状态码 = %d，响应 %s", code, legacy)
	}
	var legacyList struct {
		Categories []json.RawMessage `json:"categories"`
	}
	if err := json.Unmarshal(legacy, &legacyList); err != nil {
		t.Fatalf("解析交易分类列表失败: %v", err)
	}
	if len(legacyList.Categories) != 14 {
		t.Errorf("交易分类数 = %d，期望 14（物品类目写入不得影响既有分类）", len(legacyList.Categories))
	}
}

func TestItemCategoryAPI_PatchSemantics(t *testing.T) {
	h := newAPITestServer(t)
	root, _ := itemCreate(t, h, map[string]any{
		"name": "T_PATCH根", "default_item_type": "asset", "residual_ratio": 0.10,
	})
	child, _ := itemCreate(t, h, map[string]any{
		"name": "T_PATCH子", "parent_id": root.ID, "default_item_type": "asset",
		"default_period_days": 365, "residual_ratio": 0,
	})
	childPath := fmt.Sprintf("/api/item-categories/%d", child.ID)
	rootPath := fmt.Sprintf("/api/item-categories/%d", root.ID)

	patch := func(path string, payload any) (int, []byte) {
		t.Helper()
		return apiTestRequest(t, h, http.MethodPatch, path, payload)
	}
	requireOK := func(step string, code int, body []byte) apiItemCategory {
		t.Helper()
		if code != http.StatusOK {
			t.Fatalf("%s: 状态码 = %d，响应 %s", step, code, body)
		}
		var c apiItemCategory
		if err := json.Unmarshal(body, &c); err != nil {
			t.Fatalf("%s: 解析响应失败: %v (%s)", step, err, body)
		}
		return c
	}

	// 只改名称：其他字段（含 ρ=0、父级、周期）原样保留。
	code, body := patch(childPath, map[string]any{"name": "T_PATCH子改名"})
	got := requireOK("只改名称", code, body)
	if got.Name != "T_PATCH子改名" || got.ParentID == nil || *got.ParentID != root.ID ||
		got.DefaultPeriodDays == nil || *got.DefaultPeriodDays != 365 ||
		got.ResidualRatio == nil || *got.ResidualRatio != 0 {
		t.Errorf("只改名称后其他字段应保留: %+v", got)
	}

	// 布尔字段与临期天数可单独修改。
	code, body = patch(childPath, map[string]any{
		"default_expire_warn_days": 7, "default_expiry_tracking": true, "suggest_create_item": true,
	})
	got = requireOK("改布尔与临期", code, body)
	if got.DefaultExpireWarnDays == nil || *got.DefaultExpireWarnDays != 7 ||
		!got.DefaultExpiryTracking || !got.SuggestCreateItem || got.Name != "T_PATCH子改名" {
		t.Errorf("布尔/临期更新结果不符: %+v", got)
	}

	// 显式 null 清空可空字段：响应里必须是 null，而不是 0。
	code, body = patch(childPath, map[string]any{"residual_ratio": nil, "default_period_days": nil})
	got = requireOK("显式 null 清空", code, body)
	raw := apiTestRaw(t, body)
	if got.ResidualRatio != nil || got.DefaultPeriodDays != nil {
		t.Errorf("显式 null 后字段应为 nil: %+v", got)
	}
	if apiTestJSONKeyString(raw, "residual_ratio") != "null" || apiTestJSONKeyString(raw, "default_period_days") != "null" {
		t.Errorf("清空字段在 JSON 中应为 null: %s", body)
	}
	if got.Name != "T_PATCH子改名" || got.DefaultExpireWarnDays == nil || *got.DefaultExpireWarnDays != 7 ||
		!got.DefaultExpiryTracking {
		t.Errorf("清空可空字段不应影响其他字段: %+v", got)
	}

	// parent_id: null 升为根类目。
	code, body = patch(childPath, map[string]any{"parent_id": nil})
	got = requireOK("清空父级", code, body)
	if got.ParentID != nil {
		t.Errorf("parent_id:null 后应为根类目，实际 %v", *got.ParentID)
	}

	// 重新挂回根类目，再把根挂到自己的后代下 → 400，且数据不变。
	code, body = patch(childPath, map[string]any{"parent_id": root.ID})
	got = requireOK("重新挂回根类目", code, body)
	if got.ParentID == nil || *got.ParentID != root.ID {
		t.Fatalf("重新挂回失败: %+v", got)
	}
	code, body = patch(rootPath, map[string]any{"parent_id": child.ID})
	if code != http.StatusBadRequest {
		t.Errorf("根挂到后代下状态码 = %d，期望 400，响应 %s", code, body)
	}
	rootStaysRoot := false
	for _, c := range itemList(t, h).Categories {
		if c.ID == root.ID {
			rootStaysRoot = c.ParentID == nil
		}
	}
	if !rootStaysRoot {
		t.Error("成环更新被拒后根类目应保持为根")
	}

	// 各类非法 PATCH → 400，不存在的 ID → 404，非法 ID → 400。
	for _, tc := range []struct {
		name    string
		path    string
		payload any
	}{
		{"ρ 越界", childPath, map[string]any{"residual_ratio": 1.5}},
		{"负 ρ", childPath, map[string]any{"residual_ratio": -0.01}},
		{"周期为 0", childPath, map[string]any{"default_period_days": 0}},
		{"非法类型", childPath, map[string]any{"default_item_type": "unknown"}},
		{"空名称", childPath, map[string]any{"name": "   "}},
		{"父级不存在", childPath, map[string]any{"parent_id": 999999}},
		{"非法 JSON", childPath, "{"},
		{"类型错误", childPath, map[string]any{"name": 123}},
	} {
		code, resp := patch(tc.path, tc.payload)
		if code != http.StatusBadRequest {
			t.Errorf("%s: 状态码 = %d，期望 400，响应 %s", tc.name, code, resp)
		}
	}
	if code, resp := patch("/api/item-categories/999999", map[string]any{"name": "x"}); code != http.StatusNotFound {
		t.Errorf("更新不存在类目状态码 = %d，期望 404，响应 %s", code, resp)
	}
	if code, resp := patch("/api/item-categories/abc", map[string]any{"name": "x"}); code != http.StatusBadRequest {
		t.Errorf("非法 ID 状态码 = %d，期望 400，响应 %s", code, resp)
	}

	// 删除：根类目还有子级 → 400；叶子 → 204；重复删除 → 404。
	if code, resp := apiTestRequest(t, h, http.MethodDelete, rootPath, nil); code != http.StatusBadRequest {
		t.Errorf("删除有子级类目状态码 = %d，期望 400，响应 %s", code, resp)
	} else if !strings.Contains(string(resp), "子类目") {
		t.Errorf("拒绝删除时应说明有子类目，实际 %s", resp)
	}
	if code, resp := apiTestRequest(t, h, http.MethodDelete, childPath, nil); code != http.StatusNoContent {
		t.Errorf("删除叶子状态码 = %d，期望 204，响应 %s", code, resp)
	} else if len(resp) != 0 {
		t.Errorf("204 响应不应带响应体: %s", resp)
	}
	if code, _ := apiTestRequest(t, h, http.MethodDelete, childPath, nil); code != http.StatusNotFound {
		t.Errorf("重复删除状态码 = %d，期望 404", code)
	}
	if code, resp := apiTestRequest(t, h, http.MethodDelete, rootPath, nil); code != http.StatusNoContent {
		t.Errorf("删除已无子级的根类目状态码 = %d，期望 204，响应 %s", code, resp)
	}
	if code, _ := apiTestRequest(t, h, http.MethodDelete, "/api/item-categories/999999", nil); code != http.StatusNotFound {
		t.Errorf("删除不存在类目状态码 = %d，期望 404", code)
	}
	if list := itemList(t, h); len(list.Categories) != 9 {
		t.Errorf("清理自建类目后应回到 9 个预置类目，实际 %d", len(list.Categories))
	}
}
