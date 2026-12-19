package httpapi

import (
	"encoding/json"
	"net/http"
)

type batchRequest struct {
	IDs        []int64 `json:"ids"`
	CategoryID *int64  `json:"category_id"`
	Clear      bool    `json:"clear_category"`
	TagIDs     []int64 `json:"tag_ids"`
	Mode       string  `json:"mode"`
}

func decodeBatch(w http.ResponseWriter, r *http.Request) (*batchRequest, bool) {
	var req batchRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return nil, false
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids 不能为空")
		return nil, false
	}
	if len(req.IDs) > 500 {
		writeError(w, http.StatusBadRequest, "一次最多操作 500 笔")
		return nil, false
	}
	return &req, true
}

// batchDeleteTransactions 批量移入回收站（可再恢复 = 撤销）。
func (a *API) batchDeleteTransactions(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBatch(w, r)
	if !ok {
		return
	}
	ids, err := a.Store.SoftDeleteTransactions(req.IDs)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids, "count": len(ids)})
}

// batchRestoreTransactions 批量从回收站恢复。
func (a *API) batchRestoreTransactions(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBatch(w, r)
	if !ok {
		return
	}
	ids, err := a.Store.RestoreTransactions(req.IDs)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids, "count": len(ids)})
}

// batchSetCategory 批量改分类（或清空）。
func (a *API) batchSetCategory(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBatch(w, r)
	if !ok {
		return
	}
	if req.Clear {
		req.CategoryID = nil
	} else if req.CategoryID == nil {
		writeError(w, http.StatusBadRequest, "需要 category_id 或 clear_category")
		return
	}
	n, err := a.Store.SetTransactionsCategory(req.IDs, req.CategoryID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": n})
}

// batchSetTags 批量增删标签。
func (a *API) batchSetTags(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBatch(w, r)
	if !ok {
		return
	}
	if len(req.TagIDs) == 0 {
		writeError(w, http.StatusBadRequest, "tag_ids 不能为空")
		return
	}
	n, err := a.Store.UpdateTransactionsTags(req.IDs, req.TagIDs, req.Mode)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": n})
}
