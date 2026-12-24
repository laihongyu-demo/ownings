package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// ---------- 物品类目与模板（M2-01，需求 7.5.1） ----------
//
// 路由用 /api/item-categories，与既有交易分类 /api/categories 明确分开（ADR-0008）。

type itemCategoryDTO struct {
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

func toItemCategoryDTO(c store.ItemCategory) itemCategoryDTO {
	return itemCategoryDTO{
		ID:                    c.ID,
		ParentID:              c.ParentID,
		Name:                  c.Name,
		DefaultItemType:       c.DefaultItemType,
		DefaultPeriodDays:     c.DefaultPeriodDays,
		DefaultExpireWarnDays: c.DefaultExpireWarnDays,
		ResidualRatio:         c.ResidualRatio,
		DefaultExpiryTracking: c.DefaultExpiryTracking,
		SuggestCreateItem:     c.SuggestCreateItem,
		CreatedAt:             c.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (a *API) listItemCategories(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListItemCategories()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]itemCategoryDTO, 0, len(list))
	for _, c := range list {
		out = append(out, toItemCategoryDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": out})
}

type createItemCategoryRequest struct {
	ParentID              *int64   `json:"parent_id"`
	Name                  string   `json:"name"`
	DefaultItemType       string   `json:"default_item_type"`
	DefaultPeriodDays     *int64   `json:"default_period_days"`
	DefaultExpireWarnDays *int64   `json:"default_expire_warn_days"`
	ResidualRatio         *float64 `json:"residual_ratio"`
	DefaultExpiryTracking bool     `json:"default_expiry_tracking"`
	SuggestCreateItem     bool     `json:"suggest_create_item"`
}

func (a *API) createItemCategory(w http.ResponseWriter, r *http.Request) {
	var req createItemCategoryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	c, err := a.Store.CreateItemCategory(store.CreateItemCategoryInput{
		ParentID:              req.ParentID,
		Name:                  req.Name,
		DefaultItemType:       req.DefaultItemType,
		DefaultPeriodDays:     req.DefaultPeriodDays,
		DefaultExpireWarnDays: req.DefaultExpireWarnDays,
		ResidualRatio:         req.ResidualRatio,
		DefaultExpiryTracking: req.DefaultExpiryTracking,
		SuggestCreateItem:     req.SuggestCreateItem,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toItemCategoryDTO(*c))
}

// optionalNullableInt64 / optionalNullableFloat64 区分 PATCH 的三种状态：
// 字段缺省（Set=false，不修改）、显式 null（Set=true 且 Value=nil，清空）、有值（修改）。
type optionalNullableInt64 struct {
	Set   bool
	Value *int64
}

func (o *optionalNullableInt64) UnmarshalJSON(data []byte) error {
	o.Set = true
	return json.Unmarshal(data, &o.Value)
}

type optionalNullableFloat64 struct {
	Set   bool
	Value *float64
}

func (o *optionalNullableFloat64) UnmarshalJSON(data []byte) error {
	o.Set = true
	return json.Unmarshal(data, &o.Value)
}

type updateItemCategoryRequest struct {
	ParentID              optionalNullableInt64   `json:"parent_id"`
	Name                  *string                 `json:"name"`
	DefaultItemType       *string                 `json:"default_item_type"`
	DefaultPeriodDays     optionalNullableInt64   `json:"default_period_days"`
	DefaultExpireWarnDays optionalNullableInt64   `json:"default_expire_warn_days"`
	ResidualRatio         optionalNullableFloat64 `json:"residual_ratio"`
	DefaultExpiryTracking *bool                   `json:"default_expiry_tracking"`
	SuggestCreateItem     *bool                   `json:"suggest_create_item"`
}

func (a *API) updateItemCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateItemCategoryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	in := store.UpdateItemCategoryInput{
		Name:                  req.Name,
		DefaultItemType:       req.DefaultItemType,
		DefaultExpiryTracking: req.DefaultExpiryTracking,
		SuggestCreateItem:     req.SuggestCreateItem,
	}
	if req.ParentID.Set {
		if req.ParentID.Value == nil {
			in.ClearParent = true
		} else {
			in.ParentID = req.ParentID.Value
		}
	}
	if req.DefaultPeriodDays.Set {
		if req.DefaultPeriodDays.Value == nil {
			in.ClearDefaultPeriodDays = true
		} else {
			in.DefaultPeriodDays = req.DefaultPeriodDays.Value
		}
	}
	if req.DefaultExpireWarnDays.Set {
		if req.DefaultExpireWarnDays.Value == nil {
			in.ClearDefaultExpireWarnDays = true
		} else {
			in.DefaultExpireWarnDays = req.DefaultExpireWarnDays.Value
		}
	}
	if req.ResidualRatio.Set {
		if req.ResidualRatio.Value == nil {
			in.ClearResidualRatio = true
		} else {
			in.ResidualRatio = req.ResidualRatio.Value
		}
	}
	c, err := a.Store.UpdateItemCategory(id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toItemCategoryDTO(*c))
}

func (a *API) deleteItemCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteItemCategory(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
