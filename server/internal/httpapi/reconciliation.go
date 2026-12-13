package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

type reconciliationDTO struct {
	ID              int64  `json:"id"`
	AccountID       int64  `json:"account_id"`
	CheckedAt       string `json:"checked_at"`
	AsOfDate        string `json:"as_of_date"`
	ExternalBalance int64  `json:"external_balance_cents"`
	SystemBalance   int64  `json:"system_balance_cents"`
	Difference      int64  `json:"difference_cents"`
	Status          string `json:"status"`
	ResolvedAt      string `json:"resolved_at,omitempty"`
	Note            string `json:"note,omitempty"`
}

func toReconciliationDTO(r store.Reconciliation) reconciliationDTO {
	dto := reconciliationDTO{
		ID:              r.ID,
		AccountID:       r.AccountID,
		CheckedAt:       r.CheckedAt.Format(time.RFC3339),
		AsOfDate:        r.AsOfDate.Format("2006-01-02"),
		ExternalBalance: r.ExternalBalance,
		SystemBalance:   r.SystemBalance,
		Difference:      r.Difference,
		Status:          string(r.Status),
		Note:            r.Note,
	}
	if r.ResolvedAt != nil {
		dto.ResolvedAt = r.ResolvedAt.Format(time.RFC3339)
	}
	return dto
}

type reconcileRequest struct {
	ExternalBalance int64  `json:"external_balance_cents"`
	AsOfDate        string `json:"as_of_date"`
	Note            string `json:"note"`
}

// reconcile 执行一次对账；差额非 0 时返回近期流水辅助排查。
func (a *API) reconcile(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req reconcileRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	asOf, err := parseDate(req.AsOfDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// 纯日期按当天最后一秒算，避免把「今天」的交易漏在区间外。
	if len(req.AsOfDate) == 10 {
		asOf = asOf.Add(24*time.Hour - time.Second)
	}

	result, err := a.Store.Reconcile(store.ReconcileInput{
		AccountID:       id,
		ExternalBalance: req.ExternalBalance,
		AsOfDate:        asOf,
		Note:            req.Note,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}

	payload := map[string]any{
		"reconciliation": toReconciliationDTO(*result.Record),
		"matched":        result.Record.Status == store.ReconMatched,
	}
	if len(result.RecentTx) > 0 {
		recent := make([]transactionDTO, 0, len(result.RecentTx))
		for _, tx := range result.RecentTx {
			recent = append(recent, toTransactionDTO(tx))
		}
		payload["recent_transactions"] = recent
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *API) listReconciliations(w http.ResponseWriter, r *http.Request) {
	var accountID *int64
	if raw := r.URL.Query().Get("account_id"); raw != "" {
		id, err := parseID(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "account_id 非法")
			return
		}
		accountID = &id
	}
	list, err := a.Store.ListReconciliations(accountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]reconciliationDTO, 0, len(list))
	for _, x := range list {
		out = append(out, toReconciliationDTO(x))
	}
	writeJSON(w, http.StatusOK, map[string]any{"reconciliations": out})
}

type reconcileAdjustRequest struct {
	Reason string `json:"reason"`
}

// adjustReconcile 用调整期初的方式消除差额，并写 balance_adjust_log 留痕。
func (a *API) adjustReconcile(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req reconcileAdjustRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
			return
		}
	}
	acc, err := a.Store.AdjustToReconcile(id, req.Reason)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	bal, err := a.Store.CurrentBalance(acc.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(*acc, bal))
}
