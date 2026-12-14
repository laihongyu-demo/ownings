package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

type accountGroupDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	SortOrder int64  `json:"sort_order"`
}

func toAccountGroupDTO(g store.AccountGroup) accountGroupDTO {
	return accountGroupDTO{ID: g.ID, Name: g.Name, Kind: g.Kind, SortOrder: g.SortOrder}
}

func (a *API) listAccountGroups(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListAccountGroups()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]accountGroupDTO, 0, len(list))
	for _, g := range list {
		out = append(out, toAccountGroupDTO(g))
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": out})
}

type createAccountGroupRequest struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (a *API) createAccountGroup(w http.ResponseWriter, r *http.Request) {
	var req createAccountGroupRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	g, err := a.Store.CreateAccountGroup(req.Name, req.Kind)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAccountGroupDTO(*g))
}

type updateAccountGroupRequest struct {
	Name *string `json:"name"`
	Kind *string `json:"kind"`
}

func (a *API) updateAccountGroup(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateAccountGroupRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	g, err := a.Store.UpdateAccountGroup(id, req.Name, req.Kind)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccountGroupDTO(*g))
}

func (a *API) deleteAccountGroup(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteAccountGroup(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
