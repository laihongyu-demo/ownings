package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/laihongyu-demo/ownings/server/internal/photos"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// ---------- 物品档案（M2-02，需求 7.5.2 / 7.5.3） ----------

type itemDTO struct {
	ID                    int64    `json:"id"`
	Name                  string   `json:"name"`
	Alias                 string   `json:"alias"`
	NameSource            string   `json:"name_source"`
	CategoryID            int64    `json:"category_id"`
	ItemType              string   `json:"item_type"`
	Status                string   `json:"status"`
	Brand                 string   `json:"brand"`
	Model                 string   `json:"model"`
	Spec                  string   `json:"spec"`
	Barcode               string   `json:"barcode"`
	BarcodeType           string   `json:"barcode_type"`
	PurchaseDate          string   `json:"purchase_date"`
	PurchasePriceCents    *int64   `json:"purchase_price_cents"`
	Source                string   `json:"source"`
	LocationID            *int64   `json:"location_id"`
	ExpectedPeriodDays    *int64   `json:"expected_period_days"`
	StartUseDate          string   `json:"start_use_date"`
	ExpiryTracking        bool     `json:"expiry_tracking"`
	ExpireDate            string   `json:"expire_date"`
	ResidualRatioOverride *float64 `json:"residual_ratio_override"`
	CreatedAt             string   `json:"created_at"`
	UpdatedAt             string   `json:"updated_at"`
	IsDraft               bool     `json:"is_draft"`
	PhotoCount            int      `json:"photo_count"`
	MainPhotoID           *int64   `json:"main_photo_id"`
}

type itemDetailDTO struct {
	itemDTO
	Photos []itemPhotoDTO `json:"photos"`
}

type itemPhotoDTO struct {
	ID         int64  `json:"id"`
	ItemID     int64  `json:"item_id"`
	IsMain     bool   `json:"is_main"`
	SortOrder  int64  `json:"sort_order"`
	UploadedAt string `json:"uploaded_at"`
	FileURL    string `json:"file_url"`
	ThumbURL   string `json:"thumb_url"`
}

func toItemDTO(it store.Item) itemDTO {
	return itemDTO{
		ID:                    it.ID,
		Name:                  it.Name,
		Alias:                 it.Alias,
		NameSource:            it.NameSource,
		CategoryID:            it.CategoryID,
		ItemType:              it.ItemType,
		Status:                it.Status,
		Brand:                 it.Brand,
		Model:                 it.Model,
		Spec:                  it.Spec,
		Barcode:               it.Barcode,
		BarcodeType:           it.BarcodeType,
		PurchaseDate:          it.PurchaseDate,
		PurchasePriceCents:    it.PurchasePrice,
		Source:                it.Source,
		LocationID:            it.LocationID,
		ExpectedPeriodDays:    it.ExpectedPeriodDays,
		StartUseDate:          it.StartUseDate,
		ExpiryTracking:        it.ExpiryTracking,
		ExpireDate:            it.ExpireDate,
		ResidualRatioOverride: it.ResidualRatioOverride,
		CreatedAt:             it.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:             it.UpdatedAt.UTC().Format(time.RFC3339),
		IsDraft:               it.IsDraft,
		PhotoCount:            it.PhotoCount,
		MainPhotoID:           it.MainPhotoID,
	}
}

func toItemPhotoDTO(p store.ItemPhoto) itemPhotoDTO {
	return itemPhotoDTO{
		ID:         p.ID,
		ItemID:     p.ItemID,
		IsMain:     p.IsMain,
		SortOrder:  p.SortOrder,
		UploadedAt: p.UploadedAt.UTC().Format(time.RFC3339),
		FileURL:    "/api/item-photos/" + strconv.FormatInt(p.ID, 10) + "/file",
		ThumbURL:   "/api/item-photos/" + strconv.FormatInt(p.ID, 10) + "/thumb",
	}
}

func (a *API) listItems(w http.ResponseWriter, r *http.Request) {
	var draft *bool
	if raw := r.URL.Query().Get("draft"); raw != "" {
		switch raw {
		case "true", "1":
			v := true
			draft = &v
		case "false", "0":
			v := false
			draft = &v
		default:
			writeError(w, http.StatusBadRequest, "draft 参数只能是 true 或 false")
			return
		}
	}
	list, err := a.Store.ListItems(draft)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]itemDTO, 0, len(list))
	for _, it := range list {
		out = append(out, toItemDTO(it))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

type createItemRequest struct {
	Name                  string   `json:"name"`
	Alias                 string   `json:"alias"`
	NameSource            string   `json:"name_source"`
	CategoryID            int64    `json:"category_id"`
	ItemType              string   `json:"item_type"`
	Status                string   `json:"status"`
	Brand                 string   `json:"brand"`
	Model                 string   `json:"model"`
	Spec                  string   `json:"spec"`
	Barcode               string   `json:"barcode"`
	BarcodeType           string   `json:"barcode_type"`
	PurchaseDate          string   `json:"purchase_date"`
	PurchasePriceCents    *int64   `json:"purchase_price_cents"`
	Source                string   `json:"source"`
	LocationID            *int64   `json:"location_id"`
	ExpectedPeriodDays    *int64   `json:"expected_period_days"`
	StartUseDate          string   `json:"start_use_date"`
	ExpiryTracking        *bool    `json:"expiry_tracking"`
	ExpireDate            string   `json:"expire_date"`
	ResidualRatioOverride *float64 `json:"residual_ratio_override"`
}

func (a *API) createItem(w http.ResponseWriter, r *http.Request) {
	var req createItemRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	it, err := a.Store.CreateItem(store.CreateItemInput{
		Name:                  req.Name,
		Alias:                 req.Alias,
		NameSource:            req.NameSource,
		CategoryID:            req.CategoryID,
		ItemType:              req.ItemType,
		Status:                req.Status,
		Brand:                 req.Brand,
		Model:                 req.Model,
		Spec:                  req.Spec,
		Barcode:               req.Barcode,
		BarcodeType:           req.BarcodeType,
		PurchaseDate:          req.PurchaseDate,
		PurchasePrice:         req.PurchasePriceCents,
		Source:                req.Source,
		LocationID:            req.LocationID,
		ExpectedPeriodDays:    req.ExpectedPeriodDays,
		StartUseDate:          req.StartUseDate,
		ExpiryTracking:        req.ExpiryTracking,
		ExpireDate:            req.ExpireDate,
		ResidualRatioOverride: req.ResidualRatioOverride,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toItemDTO(*it))
}

func (a *API) getItem(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	it, err := a.Store.GetItem(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	photosList, err := a.Store.ListItemPhotos(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := itemDetailDTO{itemDTO: toItemDTO(*it), Photos: make([]itemPhotoDTO, 0, len(photosList))}
	for _, p := range photosList {
		detail.Photos = append(detail.Photos, toItemPhotoDTO(p))
	}
	writeJSON(w, http.StatusOK, detail)
}

type updateItemRequest struct {
	Name                  *string                 `json:"name"`
	Alias                 *string                 `json:"alias"`
	NameSource            *string                 `json:"name_source"`
	CategoryID            *int64                  `json:"category_id"`
	ItemType              *string                 `json:"item_type"`
	Status                *string                 `json:"status"`
	Brand                 *string                 `json:"brand"`
	Model                 *string                 `json:"model"`
	Spec                  *string                 `json:"spec"`
	Barcode               *string                 `json:"barcode"`
	BarcodeType           *string                 `json:"barcode_type"`
	PurchaseDate          *string                 `json:"purchase_date"`
	PurchasePriceCents    optionalNullableInt64   `json:"purchase_price_cents"`
	Source                *string                 `json:"source"`
	LocationID            optionalNullableInt64   `json:"location_id"`
	ExpectedPeriodDays    optionalNullableInt64   `json:"expected_period_days"`
	StartUseDate          *string                 `json:"start_use_date"`
	ExpiryTracking        *bool                   `json:"expiry_tracking"`
	ExpireDate            *string                 `json:"expire_date"`
	ResidualRatioOverride optionalNullableFloat64 `json:"residual_ratio_override"`
}

func (a *API) updateItem(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateItemRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	in := store.UpdateItemInput{
		Name:           req.Name,
		Alias:          req.Alias,
		NameSource:     req.NameSource,
		CategoryID:     req.CategoryID,
		ItemType:       req.ItemType,
		Status:         req.Status,
		Brand:          req.Brand,
		Model:          req.Model,
		Spec:           req.Spec,
		Barcode:        req.Barcode,
		BarcodeType:    req.BarcodeType,
		PurchaseDate:   req.PurchaseDate,
		Source:         req.Source,
		StartUseDate:   req.StartUseDate,
		ExpiryTracking: req.ExpiryTracking,
		ExpireDate:     req.ExpireDate,
	}
	if req.PurchasePriceCents.Set {
		if req.PurchasePriceCents.Value == nil {
			in.ClearPurchasePrice = true
		} else {
			in.PurchasePrice = req.PurchasePriceCents.Value
		}
	}
	if req.LocationID.Set {
		if req.LocationID.Value == nil {
			in.ClearLocation = true
		} else {
			in.LocationID = req.LocationID.Value
		}
	}
	if req.ExpectedPeriodDays.Set {
		if req.ExpectedPeriodDays.Value == nil {
			in.ClearExpectedPeriodDays = true
		} else {
			in.ExpectedPeriodDays = req.ExpectedPeriodDays.Value
		}
	}
	if req.ResidualRatioOverride.Set {
		if req.ResidualRatioOverride.Value == nil {
			in.ClearResidualRatioOverride = true
		} else {
			in.ResidualRatioOverride = req.ResidualRatioOverride.Value
		}
	}
	it, err := a.Store.UpdateItem(id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toItemDTO(*it))
}

func (a *API) uploadItemPhoto(w http.ResponseWriter, r *http.Request) {
	itemID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := a.Store.GetItem(itemID); err != nil {
		writeStoreError(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, photos.MaxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "照片超过 20MB 上限")
			return
		}
		writeError(w, http.StatusBadRequest, "上传格式应为 multipart/form-data: "+err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少照片文件（表单字段名应为 file）")
		return
	}
	defer func() { _ = file.Close() }()
	if header.Size > photos.MaxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "照片超过 20MB 上限")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, photos.MaxUploadBytes+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "照片超过 20MB 上限")
			return
		}
		writeError(w, http.StatusBadRequest, "读取上传文件失败: "+err.Error())
		return
	}
	if len(data) > photos.MaxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "照片超过 20MB 上限")
		return
	}
	relPath, err := a.Photos.SaveItemPhoto(itemID, data)
	if err != nil {
		if errors.Is(err, photos.ErrInvalidImage) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	photo, err := a.Store.AddItemPhoto(itemID, relPath)
	if err != nil {
		_ = a.Photos.RemovePhoto(relPath)
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toItemPhotoDTO(*photo))
}

func (a *API) setMainItemPhoto(w http.ResponseWriter, r *http.Request) {
	itemID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photoID, err := parseID(chi.URLParam(r, "photoId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "photoId 非法")
		return
	}
	if err := a.Store.SetMainItemPhoto(itemID, photoID); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteItemPhoto(w http.ResponseWriter, r *http.Request) {
	itemID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photoID, err := parseID(chi.URLParam(r, "photoId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "photoId 非法")
		return
	}
	deleted, err := a.Store.DeleteItemPhoto(itemID, photoID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if err := a.Photos.RemovePhoto(deleted.FilePath); err != nil {
		// 元数据已删除成功；孤儿文件留给后续清理，不回滚也不谎报删除失败。
		log.Printf("清理照片文件失败（%s）: %v", deleted.FilePath, err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) getItemPhotoFile(w http.ResponseWriter, r *http.Request) {
	a.serveItemPhoto(w, r, false)
}

func (a *API) getItemPhotoThumb(w http.ResponseWriter, r *http.Request) {
	a.serveItemPhoto(w, r, true)
}

func (a *API) serveItemPhoto(w http.ResponseWriter, r *http.Request, thumb bool) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photo, err := a.Store.GetItemPhoto(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var fullPath string
	if thumb {
		fullPath, err = a.Photos.ThumbnailFilePath(photo.FilePath)
	} else {
		fullPath, err = a.Photos.FilePath(photo.FilePath)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "照片路径非法")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, fullPath)
}
