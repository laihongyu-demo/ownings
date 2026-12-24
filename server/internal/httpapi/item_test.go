package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/photos"
)

type apiItem struct {
	ID                    int64          `json:"id"`
	Name                  string         `json:"name"`
	Alias                 string         `json:"alias"`
	NameSource            string         `json:"name_source"`
	CategoryID            int64          `json:"category_id"`
	ItemType              string         `json:"item_type"`
	Status                string         `json:"status"`
	Brand                 string         `json:"brand"`
	Model                 string         `json:"model"`
	Spec                  string         `json:"spec"`
	Barcode               string         `json:"barcode"`
	BarcodeType           string         `json:"barcode_type"`
	PurchaseDate          string         `json:"purchase_date"`
	PurchasePriceCents    *int64         `json:"purchase_price_cents"`
	Source                string         `json:"source"`
	LocationID            *int64         `json:"location_id"`
	ExpectedPeriodDays    *int64         `json:"expected_period_days"`
	StartUseDate          string         `json:"start_use_date"`
	ExpiryTracking        bool           `json:"expiry_tracking"`
	ExpireDate            string         `json:"expire_date"`
	ResidualRatioOverride *float64       `json:"residual_ratio_override"`
	CreatedAt             string         `json:"created_at"`
	UpdatedAt             string         `json:"updated_at"`
	IsDraft               bool           `json:"is_draft"`
	PhotoCount            int            `json:"photo_count"`
	MainPhotoID           *int64         `json:"main_photo_id"`
	Photos                []apiItemPhoto `json:"photos"`
}

type apiItemPhoto struct {
	ID         int64  `json:"id"`
	ItemID     int64  `json:"item_id"`
	IsMain     bool   `json:"is_main"`
	SortOrder  int64  `json:"sort_order"`
	UploadedAt string `json:"uploaded_at"`
	FileURL    string `json:"file_url"`
	ThumbURL   string `json:"thumb_url"`
}

func apiFindCategory(t *testing.T, h http.Handler, name string) apiItemCategory {
	t.Helper()
	code, body := apiTestRequest(t, h, http.MethodGet, "/api/item-categories", nil)
	if code != http.StatusOK {
		t.Fatalf("列出物品类目失败: %d %s", code, body)
	}
	var list apiItemCategoryList
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("解析物品类目失败: %v", err)
	}
	for _, c := range list.Categories {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("未找到类目 %q", name)
	return apiItemCategory{}
}

func itemAPIRequest(t *testing.T, h http.Handler, method, path string, payload any) (int, []byte) {
	t.Helper()
	return apiTestRequest(t, h, method, path, payload)
}

func itemAPICreate(t *testing.T, h http.Handler, payload map[string]any) (apiItem, map[string]json.RawMessage) {
	t.Helper()
	code, body := itemAPIRequest(t, h, http.MethodPost, "/api/items", payload)
	if code != http.StatusCreated {
		t.Fatalf("新建物品状态码 = %d，响应 %s", code, body)
	}
	var it apiItem
	if err := json.Unmarshal(body, &it); err != nil {
		t.Fatalf("解析新建物品响应失败: %v (%s)", err, body)
	}
	return it, apiTestRaw(t, body)
}

func itemAPIGet(t *testing.T, h http.Handler, id int64) apiItem {
	t.Helper()
	code, body := itemAPIRequest(t, h, http.MethodGet, fmt.Sprintf("/api/items/%d", id), nil)
	if code != http.StatusOK {
		t.Fatalf("读取物品详情状态码 = %d，响应 %s", code, body)
	}
	var it apiItem
	if err := json.Unmarshal(body, &it); err != nil {
		t.Fatalf("解析物品详情失败: %v (%s)", err, body)
	}
	return it
}

func itemAPIList(t *testing.T, h http.Handler, query string) []apiItem {
	t.Helper()
	code, body := itemAPIRequest(t, h, http.MethodGet, "/api/items"+query, nil)
	if code != http.StatusOK {
		t.Fatalf("列出物品状态码 = %d，响应 %s", code, body)
	}
	var out struct {
		Items []apiItem `json:"items"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("解析物品列表失败: %v (%s)", err, body)
	}
	return out.Items
}

func testImageJPEG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("生成测试 JPEG 失败: %v", err)
	}
	return buf.Bytes()
}

func testImagePNG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成测试 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func uploadPhotoAPI(t *testing.T, h http.Handler, itemID int64, filename string, data []byte, remoteAddr string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("构造 multipart 失败: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("写入 multipart 文件失败: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("关闭 multipart 失败: %v", err)
	}
	path := fmt.Sprintf("/api/items/%d/photos", itemID)
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if remoteAddr == "" {
		remoteAddr = "127.0.0.1:12345"
	}
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func countFilesInDir(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("读取照片目录失败: %v", err)
	}
	return len(entries)
}

func TestItemAPI_CreateListDraftAndGuards(t *testing.T) {
	h, _ := newAPITestServerAndData(t)
	assetSeed := apiFindCategory(t, h, "电子/数码")
	consSeed := apiFindCategory(t, h, "食品")

	// 自建一个带预期周期与 ρ 的资产类目，验证后端默认继承。
	code, body := itemAPIRequest(t, h, http.MethodPost, "/api/item-categories", map[string]any{
		"name": "T_API资产类", "default_item_type": "asset", "default_period_days": 365,
		"residual_ratio": 0.25, "default_expiry_tracking": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("新建测试类目失败: %d %s", code, body)
	}
	var cat apiItemCategory
	if err := json.Unmarshal(body, &cat); err != nil {
		t.Fatalf("解析测试类目失败: %v", err)
	}
	code, body = itemAPIRequest(t, h, http.MethodPost, "/api/locations", map[string]any{"name": "T_API物品位置"})
	if code != http.StatusCreated {
		t.Fatalf("新建测试位置失败: %d %s", code, body)
	}
	var loc apiLocation
	if err := json.Unmarshal(body, &loc); err != nil {
		t.Fatalf("解析测试位置失败: %v", err)
	}

	// 最小资产：类型/预期周期继承类目；status=in_use；无照片是草稿。
	draft, draftRaw := itemAPICreate(t, h, map[string]any{
		"name": " T_API继承资产 ", "category_id": cat.ID, "name_source": "product_label",
	})
	if draft.Name != "T_API继承资产" || draft.ItemType != "asset" || draft.Status != "in_use" ||
		draft.Source != "manual" || draft.NameSource != "product_label" ||
		draft.ExpectedPeriodDays == nil || *draft.ExpectedPeriodDays != 365 ||
		draft.ResidualRatioOverride != nil || draft.ExpiryTracking || !draft.IsDraft ||
		draft.PhotoCount != 0 || draft.MainPhotoID != nil || draft.CreatedAt == "" || draft.UpdatedAt == "" {
		t.Errorf("最小资产默认继承结果不符: %+v", draft)
	}
	for _, key := range []string{"purchase_price_cents", "location_id", "residual_ratio_override", "main_photo_id"} {
		if got := apiTestJSONKeyString(draftRaw, key); got != "null" {
			t.Errorf("未设置字段 %s = %s，期望显式 null", key, got)
		}
	}

	// 消耗品：继承类目“效期跟踪默认开”；status 为空串。
	cons, consRaw := itemAPICreate(t, h, map[string]any{
		"name": "T_API继承消耗", "category_id": consSeed.ID,
	})
	if cons.ItemType != "consumable" || cons.Status != "" || !cons.ExpiryTracking || cons.ExpireDate != "" ||
		cons.ExpectedPeriodDays != nil || cons.ResidualRatioOverride != nil || !cons.IsDraft ||
		cons.NameSource != "manual" {
		t.Errorf("消耗品继承结果不符: %+v", cons)
	}
	if got := apiTestJSONKeyString(consRaw, "status"); got != `""` {
		t.Errorf("消耗品 status 应输出空串，实际 %s", got)
	}

	// 完整覆盖字段，含 ρ=0 与价格=0（不能当 null）。
	full, fullRaw := itemAPICreate(t, h, map[string]any{
		"name": "T_API完整资产", "alias": " 小名 ", "name_source": "platform",
		"category_id": cat.ID, "item_type": "asset", "status": "idle",
		"brand": " 品牌 ", "model": "型号A", "spec": "规格S", "barcode": " 12345678 ",
		"barcode_type": "manufacturer", "purchase_date": "2026-12-01",
		"purchase_price_cents": 0, "source": "mobile_capture", "location_id": loc.ID,
		"expected_period_days": 730, "start_use_date": "2026-12-02", "expiry_tracking": false,
		"expire_date": "", "residual_ratio_override": 0,
	})
	if full.Name != "T_API完整资产" || full.Alias != "小名" || full.NameSource != "platform" ||
		full.Status != "idle" || full.Brand != "品牌" || full.Barcode != "12345678" ||
		full.BarcodeType != "manufacturer" || full.PurchaseDate != "2026-12-01" ||
		full.PurchasePriceCents == nil || *full.PurchasePriceCents != 0 || full.Source != "mobile_capture" ||
		full.LocationID == nil || *full.LocationID != loc.ID ||
		full.ExpectedPeriodDays == nil || *full.ExpectedPeriodDays != 730 || full.StartUseDate != "2026-12-02" ||
		full.ResidualRatioOverride == nil || *full.ResidualRatioOverride != 0 || !full.IsDraft {
		t.Errorf("完整资产响应不符: %+v", full)
	}
	if apiTestJSONKeyString(fullRaw, "residual_ratio_override") != "0" ||
		apiTestJSONKeyString(fullRaw, "purchase_price_cents") != "0" {
		t.Errorf("ρ=0 与价格=0 应输出数字 0: %s", fullRaw)
	}

	// 列表按 id 倒序；草稿筛选与正式筛选；初始没有正式档案。
	all := itemAPIList(t, h, "")
	if len(all) != 3 || all[0].ID != full.ID || all[1].ID != cons.ID || all[2].ID != draft.ID {
		t.Errorf("物品列表顺序/数量不符: %+v", all)
	}
	if got := itemAPIList(t, h, "?draft=true"); len(got) != 3 {
		t.Errorf("草稿筛选应返回 3 条，实际 %d", len(got))
	}
	if got := itemAPIList(t, h, "?draft=false"); len(got) != 0 {
		t.Errorf("正式档案筛选初始应为 0 条，实际 %d", len(got))
	}
	if code, body := itemAPIRequest(t, h, http.MethodGet, "/api/items?draft=maybe", nil); code != http.StatusBadRequest {
		t.Errorf("非法 draft 参数应 400，实际 %d %s", code, body)
	}

	// 详情：photos 键存在且为空数组；未知/非法 ID 状态码。
	code, detailRawBody := itemAPIRequest(t, h, http.MethodGet, fmt.Sprintf("/api/items/%d", draft.ID), nil)
	if code != http.StatusOK {
		t.Fatalf("读取草稿详情失败: %d %s", code, detailRawBody)
	}
	detailRaw := apiTestRaw(t, detailRawBody)
	if got := bytes.TrimSpace(detailRaw["photos"]); string(got) != "[]" {
		t.Errorf("草稿详情 photos 应为空数组，实际 %s", got)
	}
	if detail := itemAPIGet(t, h, draft.ID); len(detail.Photos) != 0 || !detail.IsDraft {
		t.Errorf("草稿详情不符: %+v", detail)
	}
	if code, _ := itemAPIRequest(t, h, http.MethodGet, "/api/items/999999", nil); code != http.StatusNotFound {
		t.Errorf("读取不存在物品应 404，实际 %d", code)
	}
	if code, _ := itemAPIRequest(t, h, http.MethodGet, "/api/items/abc", nil); code != http.StatusBadRequest {
		t.Errorf("非法物品 ID 应 400，实际 %d", code)
	}

	// 非法新建 → 400 且含可读错误；不污染列表。
	badCreates := []struct {
		name    string
		payload any
	}{
		{"空名称", map[string]any{"name": "  ", "category_id": assetSeed.ID}},
		{"类目不存在", map[string]any{"name": "T_API坏", "category_id": 999999}},
		{"非法物品类型", map[string]any{"name": "T_API坏", "category_id": cat.ID, "item_type": "other"}},
		{"非法名称来源", map[string]any{"name": "T_API坏", "category_id": cat.ID, "name_source": "weird"}},
		{"非法购入渠道", map[string]any{"name": "T_API坏", "category_id": cat.ID, "source": "gift"}},
		{"负价格", map[string]any{"name": "T_API坏", "category_id": cat.ID, "purchase_price_cents": -1}},
		{"非法日期", map[string]any{"name": "T_API坏", "category_id": cat.ID, "purchase_date": "2026-02-30"}},
		{"周期为 0", map[string]any{"name": "T_API坏", "category_id": cat.ID, "expected_period_days": 0}},
		{"位置不存在", map[string]any{"name": "T_API坏", "category_id": cat.ID, "location_id": 999999}},
		{"ρ 越界", map[string]any{"name": "T_API坏", "category_id": cat.ID, "residual_ratio_override": 1.5}},
		{"资产效期跟踪开", map[string]any{"name": "T_API坏", "category_id": assetSeed.ID, "item_type": "asset", "expiry_tracking": true}},
		{"消耗品手工状态", map[string]any{"name": "T_API坏", "category_id": consSeed.ID, "item_type": "consumable", "status": "in_use"}},
		{"消耗品带 ρ", map[string]any{"name": "T_API坏", "category_id": consSeed.ID, "item_type": "consumable", "residual_ratio_override": 0.1}},
		{"效期跟踪开且填到期日", map[string]any{"name": "T_API坏", "category_id": consSeed.ID, "item_type": "consumable", "expiry_tracking": true, "expire_date": "2027-01-01"}},
		{"有条码无类型", map[string]any{"name": "T_API坏", "category_id": assetSeed.ID, "item_type": "asset", "barcode": "12345678"}},
		{"名称类型错误", map[string]any{"name": 123, "category_id": assetSeed.ID}},
		{"非法 JSON", "{"},
	}
	for _, tc := range badCreates {
		code, resp := itemAPIRequest(t, h, http.MethodPost, "/api/items", tc.payload)
		if code != http.StatusBadRequest {
			t.Errorf("%s: 状态码 = %d，期望 400，响应 %s", tc.name, code, resp)
			continue
		}
		if locationErrorText(resp) == "" {
			t.Errorf("%s: 应返回非空 error 文案: %s", tc.name, resp)
		}
	}
	if after := itemAPIList(t, h, ""); len(after) != 3 {
		t.Errorf("非法新建后物品数应仍为 3，实际 %d", len(after))
	}

	// 被物品引用的类目与位置删除被拒且提示可读。
	if code, resp := itemAPIRequest(t, h, http.MethodDelete, fmt.Sprintf("/api/item-categories/%d", cat.ID), nil); code != http.StatusBadRequest {
		t.Errorf("删除被引用类目状态码 = %d，期望 400，响应 %s", code, resp)
	} else if !strings.Contains(locationErrorText(resp), "物品") {
		t.Errorf("删除被引用类目应提示物品，实际 %s", resp)
	}
	if code, resp := itemAPIRequest(t, h, http.MethodDelete, fmt.Sprintf("/api/locations/%d", loc.ID), nil); code != http.StatusBadRequest {
		t.Errorf("删除被引用位置状态码 = %d，期望 400，响应 %s", code, resp)
	} else if !strings.Contains(locationErrorText(resp), "物品") {
		t.Errorf("删除被引用位置应提示物品，实际 %s", resp)
	}
}

func TestItemAPI_UpdateAndClear(t *testing.T) {
	h, _ := newAPITestServerAndData(t)
	assetSeed := apiFindCategory(t, h, "电子/数码")
	code, body := itemAPIRequest(t, h, http.MethodPost, "/api/locations", map[string]any{"name": "T_API更新位置"})
	if code != http.StatusCreated {
		t.Fatalf("新建位置失败: %d %s", code, body)
	}
	var loc apiLocation
	_ = json.Unmarshal(body, &loc)
	it, _ := itemAPICreate(t, h, map[string]any{
		"name": "T_API更新物品", "category_id": assetSeed.ID, "item_type": "asset",
		"purchase_price_cents": 500, "location_id": loc.ID, "expected_period_days": 30,
		"residual_ratio_override": 0.2, "expiry_tracking": false,
	})
	path := fmt.Sprintf("/api/items/%d", it.ID)
	requireOK := func(step string, code int, body []byte) (apiItem, map[string]json.RawMessage) {
		t.Helper()
		if code != http.StatusOK {
			t.Fatalf("%s: 状态码 = %d，响应 %s", step, code, body)
		}
		var got apiItem
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("%s: 解析响应失败: %v (%s)", step, err, body)
		}
		return got, apiTestRaw(t, body)
	}

	// 只改别名：其他字段原样保留。
	code, body = itemAPIRequest(t, h, http.MethodPatch, path, map[string]any{"alias": " 备用机 "})
	got, _ := requireOK("只改别名", code, body)
	if got.Alias != "备用机" || got.Name != "T_API更新物品" || got.ItemType != "asset" || got.Status != "in_use" ||
		got.PurchasePriceCents == nil || *got.PurchasePriceCents != 500 || got.LocationID == nil || *got.LocationID != loc.ID ||
		got.ExpectedPeriodDays == nil || *got.ExpectedPeriodDays != 30 ||
		got.ResidualRatioOverride == nil || *got.ResidualRatioOverride != 0.2 {
		t.Errorf("只改别名后其他字段应保留: %+v", got)
	}

	// 显式 null 清空数值/外键；空白字符串清空条码对。
	code, body = itemAPIRequest(t, h, http.MethodPatch, path, map[string]any{
		"name": "T_API更新物品改", "purchase_price_cents": nil, "location_id": nil,
		"expected_period_days": nil, "residual_ratio_override": nil,
		"barcode": "  ", "barcode_type": "  ",
		"brand": "品牌X", "model": "型号X", "spec": "规格X", "purchase_date": "2026-12-05",
		"start_use_date": "2026-12-06", "name_source": "template", "status": "idle",
	})
	got, raw := requireOK("清空可空字段", code, body)
	if got.PurchasePriceCents != nil || got.LocationID != nil || got.ExpectedPeriodDays != nil || got.ResidualRatioOverride != nil {
		t.Errorf("显式 null 后字段应为 nil: %+v", got)
	}
	for _, k := range []string{"purchase_price_cents", "location_id", "expected_period_days", "residual_ratio_override"} {
		if apiTestJSONKeyString(raw, k) != "null" {
			t.Errorf("清空后 %s 应为 null: %s", k, body)
		}
	}
	if got.Name != "T_API更新物品改" || got.Alias != "备用机" || got.Brand != "品牌X" || got.Status != "idle" ||
		got.NameSource != "template" || got.PurchaseDate != "2026-12-05" || got.StartUseDate != "2026-12-06" ||
		got.Barcode != "" || got.BarcodeType != "" {
		t.Errorf("清空/更新后的字段不符: %+v", got)
	}

	// 显式设置 ρ=0 与条码类型。
	code, body = itemAPIRequest(t, h, http.MethodPatch, path, map[string]any{
		"barcode": "T12345678", "barcode_type": "internal", "residual_ratio_override": 0,
	})
	got, raw = requireOK("设置 ρ=0", code, body)
	if got.ResidualRatioOverride == nil || *got.ResidualRatioOverride != 0 ||
		got.Barcode != "T12345678" || got.BarcodeType != "internal" ||
		apiTestJSONKeyString(raw, "residual_ratio_override") != "0" {
		t.Errorf("ρ=0 或条码更新失败: %+v %s", got, body)
	}

	// 切换为消耗品：自动清 status 与 ρ 覆盖（前端发送 null / 空串）。
	code, body = itemAPIRequest(t, h, http.MethodPatch, path, map[string]any{
		"item_type": "consumable", "status": "", "residual_ratio_override": nil,
		"expiry_tracking": true, "expire_date": "", "expected_period_days": nil,
		"start_use_date": "", "barcode": "", "barcode_type": "",
	})
	got, _ = requireOK("切换为消耗品", code, body)
	if got.ItemType != "consumable" || got.Status != "" || got.ResidualRatioOverride != nil ||
		!got.ExpiryTracking || got.ExpireDate != "" || got.ExpectedPeriodDays != nil || got.StartUseDate != "" {
		t.Errorf("切换为消耗品结果不符: %+v", got)
	}

	// 切回资产：自动清效期字段并恢复 in_use。
	code, body = itemAPIRequest(t, h, http.MethodPatch, path, map[string]any{"item_type": "asset", "status": ""})
	got, _ = requireOK("切回资产", code, body)
	if got.ItemType != "asset" || got.Status != "in_use" || got.ExpiryTracking || got.ExpireDate != "" {
		t.Errorf("切回资产结果不符: %+v", got)
	}

	// 非法 PATCH → 400；未知 ID → 404；非法 ID → 400。
	invalid := []struct {
		name    string
		path    string
		payload any
	}{
		{"空名称", path, map[string]any{"name": "  "}},
		{"非法类型", path, map[string]any{"item_type": "other"}},
		{"非法状态", path, map[string]any{"status": "broken"}},
		{"负价格", path, map[string]any{"purchase_price_cents": -1}},
		{"非法日期", path, map[string]any{"purchase_date": "2026-02-30"}},
		{"周期为 0", path, map[string]any{"expected_period_days": 0}},
		{"位置不存在", path, map[string]any{"location_id": 999999}},
		{"ρ 越界", path, map[string]any{"residual_ratio_override": 2}},
		{"有条码无类型", path, map[string]any{"barcode": "123", "barcode_type": ""}},
		{"资产效期跟踪开", path, map[string]any{"expiry_tracking": true}},
		{"名称类型错误", path, map[string]any{"name": 123}},
		{"非法 JSON", path, "{"},
		{"未知物品", "/api/items/999999", map[string]any{"alias": "x"}},
		{"非法 ID", "/api/items/abc", map[string]any{"alias": "x"}},
	}
	for _, tc := range invalid {
		code, resp := itemAPIRequest(t, h, http.MethodPatch, tc.path, tc.payload)
		want := http.StatusBadRequest
		if tc.name == "未知物品" {
			want = http.StatusNotFound
		}
		if code != want {
			t.Errorf("%s: 状态码 = %d，期望 %d，响应 %s", tc.name, code, want, resp)
		}
	}
	if after := itemAPIGet(t, h, it.ID); after.Name != "T_API更新物品改" || after.ItemType != "asset" ||
		after.Status != "in_use" || after.Barcode != "" || after.BarcodeType != "" {
		t.Errorf("非法更新后原数据应保持不变: %+v", after)
	}
}

func TestItemPhotoAPI_LifecycleAndSecurity(t *testing.T) {
	h, dataDir := newAPITestServerAndData(t)
	assetSeed := apiFindCategory(t, h, "电子/数码")
	item, _ := itemAPICreate(t, h, map[string]any{"name": "T_API照片物品", "category_id": assetSeed.ID})
	itemPath := fmt.Sprintf("/api/items/%d", item.ID)
	uploadDir := filepath.Join(dataDir, "uploads", "items", fmt.Sprintf("%d", item.ID))

	// 第一张：自动主图、排序 1、物品转正；不暴露物理路径。
	code, body := uploadPhotoAPI(t, h, item.ID, "first.jpg", testImageJPEG(t, 60, 40, color.RGBA{30, 140, 220, 255}), "")
	if code != http.StatusCreated {
		t.Fatalf("上传第一张照片状态码 = %d，响应 %s", code, body)
	}
	if strings.Contains(string(body), "uploads") || strings.Contains(string(body), dataDir) {
		t.Errorf("照片响应不应暴露物理路径: %s", body)
	}
	var p1 apiItemPhoto
	if err := json.Unmarshal(body, &p1); err != nil {
		t.Fatalf("解析上传响应失败: %v (%s)", err, body)
	}
	if !p1.IsMain || p1.SortOrder != 1 || p1.ItemID != item.ID || p1.UploadedAt == "" ||
		p1.FileURL != fmt.Sprintf("/api/item-photos/%d/file", p1.ID) ||
		p1.ThumbURL != fmt.Sprintf("/api/item-photos/%d/thumb", p1.ID) {
		t.Errorf("第一张照片响应不符: %+v", p1)
	}
	got := itemAPIGet(t, h, item.ID)
	if got.IsDraft || got.PhotoCount != 1 || got.MainPhotoID == nil || *got.MainPhotoID != p1.ID ||
		len(got.Photos) != 1 || got.Photos[0].ID != p1.ID || !got.Photos[0].IsMain {
		t.Errorf("首张照片后物品应转正且主图正确: %+v", got)
	}
	if active := itemAPIList(t, h, "?draft=false"); len(active) != 1 || active[0].ID != item.ID {
		t.Errorf("转正后应出现在正式档案列表: %+v", active)
	}
	if drafts := itemAPIList(t, h, "?draft=true"); len(drafts) != 0 {
		t.Errorf("转正后不应出现在草稿列表: %+v", drafts)
	}
	if n := countFilesInDir(t, uploadDir); n != 2 {
		t.Errorf("上传一张后应只有主图+缩略图 2 个文件，实际 %d", n)
	}

	// 读取主图/缩略图：JPEG、尺寸正确；未配对非本机请求 401。
	fetchPhoto := func(url, remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.RemoteAddr = "127.0.0.1:12345"
		if remote != "" {
			req.RemoteAddr = remote
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	rec := fetchPhoto(p1.FileURL, "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/jpeg") {
		t.Fatalf("读取主图失败: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || format != "jpeg" || cfg.Width != 60 || cfg.Height != 40 {
		t.Errorf("主图应为 jpeg 60x40，实际 %s %dx%d err=%v", format, cfg.Width, cfg.Height, err)
	}
	rec = fetchPhoto(p1.ThumbURL, "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/jpeg") {
		t.Fatalf("读取缩略图失败: %d", rec.Code)
	}
	cfg, format, err = image.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || format != "jpeg" || cfg.Width != 60 || cfg.Height != 40 {
		t.Errorf("缩略图（小图不放大）应为 jpeg 60x40，实际 %s %dx%d err=%v", format, cfg.Width, cfg.Height, err)
	}
	for _, u := range []string{p1.FileURL, p1.ThumbURL} {
		if r := fetchPhoto(u, "192.0.2.10:55555"); r.Code != http.StatusUnauthorized {
			t.Errorf("未配对非本机读取 %s 应 401，实际 %d", u, r.Code)
		}
	}

	// 第二张（PNG 输入）：非主图、排序 2；缩略图按 320 生成。
	code, body = uploadPhotoAPI(t, h, item.ID, "second.png", testImagePNG(t, 640, 480, color.RGBA{220, 90, 40, 255}), "")
	if code != http.StatusCreated {
		t.Fatalf("上传第二张照片失败: %d %s", code, body)
	}
	var p2 apiItemPhoto
	_ = json.Unmarshal(body, &p2)
	if p2.IsMain || p2.SortOrder != 2 {
		t.Errorf("第二张照片不应为主图且排序 2: %+v", p2)
	}
	if n := countFilesInDir(t, uploadDir); n != 4 {
		t.Errorf("上传两张后应有 4 个文件，实际 %d", n)
	}
	rec = fetchPhoto(p2.ThumbURL, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("读取第二张缩略图失败: %d", rec.Code)
	}
	cfg, _, err = image.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || cfg.Width != 320 || cfg.Height != 240 {
		t.Errorf("640x480 的缩略图应为 320x240，实际 %dx%d err=%v", cfg.Width, cfg.Height, err)
	}

	// 设第二张为主图：唯一主图。
	code, body = itemAPIRequest(t, h, http.MethodPut, fmt.Sprintf("%s/photos/%d/main", itemPath, p2.ID), nil)
	if code != http.StatusNoContent || len(body) != 0 {
		t.Fatalf("设为主图状态码 = %d，响应 %s", code, body)
	}
	got = itemAPIGet(t, h, item.ID)
	if got.MainPhotoID == nil || *got.MainPhotoID != p2.ID || len(got.Photos) != 2 {
		t.Fatalf("设主图后主图 ID 不符: %+v", got)
	}
	for _, p := range got.Photos {
		if p.IsMain != (p.ID == p2.ID) {
			t.Errorf("主图标记不唯一或不正确: %+v", got.Photos)
		}
	}

	// 删除主图 p2：自动提升最早的剩余照片 p1，文件同步清理。
	code, body = itemAPIRequest(t, h, http.MethodDelete, fmt.Sprintf("%s/photos/%d", itemPath, p2.ID), nil)
	if code != http.StatusNoContent || len(body) != 0 {
		t.Fatalf("删除 p2 状态码 = %d，响应 %s", code, body)
	}
	got = itemAPIGet(t, h, item.ID)
	if got.IsDraft || got.PhotoCount != 1 || got.MainPhotoID == nil || *got.MainPhotoID != p1.ID ||
		len(got.Photos) != 1 || !got.Photos[0].IsMain {
		t.Errorf("删主图后应提升 p1 并保持正式: %+v", got)
	}
	if n := countFilesInDir(t, uploadDir); n != 2 {
		t.Errorf("删除 p2 后应剩 2 个文件，实际 %d", n)
	}
	if r := fetchPhoto(p2.FileURL, ""); r.Code != http.StatusNotFound {
		t.Errorf("已删除照片的读取应 404，实际 %d", r.Code)
	}
	if code, _ := itemAPIRequest(t, h, http.MethodDelete, fmt.Sprintf("%s/photos/%d", itemPath, p2.ID), nil); code != http.StatusNotFound {
		t.Errorf("重复删除照片应 404，实际 %d", code)
	}

	// 删除最后一张：回落草稿，文件清空。
	code, body = itemAPIRequest(t, h, http.MethodDelete, fmt.Sprintf("%s/photos/%d", itemPath, p1.ID), nil)
	if code != http.StatusNoContent {
		t.Fatalf("删除最后一张照片失败: %d %s", code, body)
	}
	got = itemAPIGet(t, h, item.ID)
	if !got.IsDraft || got.PhotoCount != 0 || got.MainPhotoID != nil || len(got.Photos) != 0 {
		t.Errorf("删到最后一张应回落草稿: %+v", got)
	}
	if n := countFilesInDir(t, uploadDir); n != 0 {
		t.Errorf("删除最后一张后应无残留文件，实际 %d", n)
	}
	if active := itemAPIList(t, h, "?draft=false"); len(active) != 0 {
		t.Errorf("回落草稿后正式列表应为空: %+v", active)
	}
	if drafts := itemAPIList(t, h, "?draft=true"); len(drafts) != 1 || drafts[0].ID != item.ID {
		t.Errorf("回落草稿后草稿列表应包含该物品: %+v", drafts)
	}

	// 新暂存物品用于异常上传：非图片 400、不在本地非配对 401、超 20MB 413、物品不存在 404。
	draftItem, _ := itemAPICreate(t, h, map[string]any{"name": "T_API异常上传", "category_id": assetSeed.ID})
	draftUploadDir := filepath.Join(dataDir, "uploads", "items", fmt.Sprintf("%d", draftItem.ID))
	code, body = uploadPhotoAPI(t, h, draftItem.ID, "fake.jpg", []byte("this is not an image"), "")
	if code != http.StatusBadRequest || locationErrorText(body) == "" {
		t.Errorf("非图片上传应 400 且带错误文案，实际 %d %s", code, body)
	}
	if after := itemAPIGet(t, h, draftItem.ID); !after.IsDraft || after.PhotoCount != 0 {
		t.Errorf("非法上传不应改变物品草稿状态: %+v", after)
	}
	if n := countFilesInDir(t, draftUploadDir); n != 0 {
		t.Errorf("非法上传不应留下文件，实际 %d", n)
	}
	code, _ = uploadPhotoAPI(t, h, draftItem.ID, "photo.jpg", testImageJPEG(t, 20, 20, color.White), "192.0.2.10:55555")
	if code != http.StatusUnauthorized {
		t.Errorf("未配对非本机上传应 401，实际 %d", code)
	}
	oversize := bytes.Repeat([]byte{0xAB}, photos.MaxUploadBytes+1)
	code, body = uploadPhotoAPI(t, h, draftItem.ID, "huge.bin", oversize, "")
	if code != http.StatusRequestEntityTooLarge {
		t.Errorf("超过 20MB 应 413，实际 %d %s", code, body)
	}
	if n := countFilesInDir(t, draftUploadDir); n != 0 {
		t.Errorf("超限上传不应留下文件，实际 %d", n)
	}
	if code, _ := uploadPhotoAPI(t, h, 999999, "photo.jpg", testImageJPEG(t, 20, 20, color.White), ""); code != http.StatusNotFound {
		t.Errorf("给不存在物品上传应 404，实际 %d", code)
	}
	if code, _ := itemAPIRequest(t, h, http.MethodPut, fmt.Sprintf("%s/photos/999999/main", itemPath), nil); code != http.StatusNotFound {
		t.Errorf("对不存在照片设主图应 404，实际 %d", code)
	}
	if code, _ := itemAPIRequest(t, h, http.MethodDelete, fmt.Sprintf("%s/photos/abc", itemPath), nil); code != http.StatusBadRequest {
		t.Errorf("非法 photoId 应 400，实际 %d", code)
	}
}
