package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

type trashedDTO struct {
	Transaction transactionDTO `json:"transaction"`
	ExpiresAt   string         `json:"expires_at"`
	Expired     bool           `json:"expired"`
}

// deleteTransaction 软删除一笔交易（移入回收站，需求 7.20）。
func (a *API) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ids, err := a.Store.SoftDeleteTransaction(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted_ids": ids,
		"note":        transferNote(len(ids)),
	})
}

// transferNote 提示转账是成对处理的。
func transferNote(n int) string {
	if n > 1 {
		return "该交易属于转账，已连同对手方一并移入回收站"
	}
	return ""
}

// listTrash 返回回收站内容与保留策略。
func (a *API) listTrash(w http.ResponseWriter, _ *http.Request) {
	// 每次查看时顺带清理过期记录，避免需要额外的定时任务。
	purged, err := a.Store.PurgeTrash()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	days, err := a.Store.TrashRetentionDays()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list, err := a.Store.ListTrash()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]trashedDTO, 0, len(list))
	for _, t := range list {
		out = append(out, trashedDTO{
			Transaction: toTransactionDTO(t.Transaction),
			ExpiresAt:   t.ExpiresAt.Format(time.RFC3339),
			Expired:     t.Expired,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"retention_days": days,
		"purged":         purged,
		"items":          out,
	})
}

// restoreTransaction 从回收站恢复。
func (a *API) restoreTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ids, err := a.Store.RestoreTransaction(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"restored_ids": ids,
		"note":         transferNote(len(ids)),
	})
}

// purgeTransaction 彻底删除一条回收站记录。
func (a *API) purgeTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.PurgeExpiredTransaction(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type retentionRequest struct {
	Days int `json:"days"`
}

// updateRetention 修改回收站保留天数（需求 8.7 可配）。
func (a *API) updateRetention(w http.ResponseWriter, r *http.Request) {
	var req retentionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := a.Store.SetTrashRetentionDays(req.Days); err != nil {
		writeStoreError(w, err)
		return
	}
	days, err := a.Store.TrashRetentionDays()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"retention_days": days})
}
