package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// ---------- 位置管理（M2-03，需求 7.5.5） ----------

type locationDTO struct {
	ID                 int64  `json:"id"`
	ParentID           *int64 `json:"parent_id"`
	Name               string `json:"name"`
	Note               string `json:"note"`
	LocationCode       string `json:"location_code"`
	StocktakeCycleDays *int64 `json:"stocktake_cycle_days"`
	CreatedAt          string `json:"created_at"`
}

func toLocationDTO(l store.Location) locationDTO {
	return locationDTO{
		ID:                 l.ID,
		ParentID:           l.ParentID,
		Name:               l.Name,
		Note:               l.Note,
		LocationCode:       l.LocationCode,
		StocktakeCycleDays: l.StocktakeCycleDays,
		CreatedAt:          l.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (a *API) listLocations(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListLocations()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]locationDTO, 0, len(list))
	for _, l := range list {
		out = append(out, toLocationDTO(l))
	}
	writeJSON(w, http.StatusOK, map[string]any{"locations": out})
}

type createLocationRequest struct {
	ParentID           *int64 `json:"parent_id"`
	Name               string `json:"name"`
	Note               string `json:"note"`
	LocationCode       string `json:"location_code"`
	StocktakeCycleDays *int64 `json:"stocktake_cycle_days"`
}

func (a *API) createLocation(w http.ResponseWriter, r *http.Request) {
	var req createLocationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	l, err := a.Store.CreateLocation(store.CreateLocationInput{
		ParentID:           req.ParentID,
		Name:               req.Name,
		Note:               req.Note,
		LocationCode:       req.LocationCode,
		StocktakeCycleDays: req.StocktakeCycleDays,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toLocationDTO(*l))
}

type updateLocationRequest struct {
	ParentID           optionalNullableInt64 `json:"parent_id"`
	Name               *string               `json:"name"`
	Note               *string               `json:"note"`
	LocationCode       *string               `json:"location_code"`
	StocktakeCycleDays optionalNullableInt64 `json:"stocktake_cycle_days"`
}

func (a *API) updateLocation(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateLocationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	in := store.UpdateLocationInput{
		Name:         req.Name,
		Note:         req.Note,
		LocationCode: req.LocationCode,
	}
	if req.ParentID.Set {
		if req.ParentID.Value == nil {
			in.ClearParent = true
		} else {
			in.ParentID = req.ParentID.Value
		}
	}
	if req.StocktakeCycleDays.Set {
		if req.StocktakeCycleDays.Value == nil {
			in.ClearStocktakeCycleDays = true
		} else {
			in.StocktakeCycleDays = req.StocktakeCycleDays.Value
		}
	}
	l, err := a.Store.UpdateLocation(id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toLocationDTO(*l))
}

func (a *API) deleteLocation(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteLocation(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
