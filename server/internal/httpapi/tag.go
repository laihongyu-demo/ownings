package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

type tagDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toTagDTO(t store.Tag) tagDTO { return tagDTO{ID: t.ID, Name: t.Name} }

// listTags 返回全部标签。
func (a *API) listTags(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListTags()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]tagDTO, 0, len(list))
	for _, t := range list {
		out = append(out, toTagDTO(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": out})
}

type createTagRequest struct {
	Name string `json:"name"`
}

func (a *API) createTag(w http.ResponseWriter, r *http.Request) {
	var req createTagRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	t, err := a.Store.CreateTag(req.Name)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTagDTO(*t))
}

func (a *API) deleteTag(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteTag(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type setTagsRequest struct {
	TagIDs []int64 `json:"tag_ids"`
}

// setTransactionTags 用给定集合替换某笔交易的标签。
func (a *API) setTransactionTags(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req setTagsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := a.Store.SetTransactionTags(id, req.TagIDs); err != nil {
		writeStoreError(w, err)
		return
	}
	tx, err := a.Store.GetTransaction(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	tagsMap, err := a.Store.TagsForTransactions([]int64{id})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"transaction": toTransactionDTO(*tx),
		"tags":        toTagDTOs(tagsMap[id]),
	})
}

func toTagDTOs(in []store.Tag) []tagDTO {
	out := make([]tagDTO, 0, len(in))
	for _, t := range in {
		out = append(out, toTagDTO(t))
	}
	return out
}
