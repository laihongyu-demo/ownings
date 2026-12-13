package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// defaultDedupWindow 是跨源去重的默认时间容差（需求 9.2：±60 秒）。
const defaultDedupWindow = 60 * time.Second

type dedupCandidateDTO struct {
	KeepID       int64  `json:"keep_id"`
	DupID        int64  `json:"dup_id"`
	Strength     string `json:"strength"`
	SecondsApart int    `json:"seconds_apart"`
	Amount       int64  `json:"amount_cents"`
	Direction    string `json:"direction"`
	KeepMerchant string `json:"keep_merchant"`
	DupMerchant  string `json:"dup_merchant"`
	KeepAccount  int64  `json:"keep_account_id"`
	DupAccount   int64  `json:"dup_account_id"`
	Reason       string `json:"reason"`
}

func toDedupDTO(c store.DedupCandidate) dedupCandidateDTO {
	return dedupCandidateDTO{
		KeepID:       c.KeepID,
		DupID:        c.DupID,
		Strength:     string(c.Strength),
		SecondsApart: c.SecondsApart,
		Amount:       c.Amount,
		Direction:    string(c.Direction),
		KeepMerchant: c.KeepMerchant,
		DupMerchant:  c.DupMerchant,
		KeepAccount:  c.KeepAccount,
		DupAccount:   c.DupAccount,
		Reason:       c.Reason,
	}
}

// dedupScan 扫描跨源重复：强/中档直接打标，弱档返回给人工确认。
func (a *API) dedupScan(w http.ResponseWriter, r *http.Request) {
	window := defaultDedupWindow
	if raw := r.URL.Query().Get("window_seconds"); raw != "" {
		n, err := strconv.Atoi(raw)
		// 上限放到 7 天：银行流水（尤其 PDF）常常只有日期没有时间，
		// 用 ±60 秒永远命中不了，必须允许按「同日」甚至「隔天」比对。
		if err != nil || n <= 0 || n > 604800 {
			writeError(w, http.StatusBadRequest, "window_seconds 必须是 1~604800（7 天）的整数")
			return
		}
		window = time.Duration(n) * time.Second
	}

	marked, pending, err := a.Store.ScanDuplicates(window)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	markedDTO := make([]dedupCandidateDTO, 0, len(marked))
	for _, c := range marked {
		markedDTO = append(markedDTO, toDedupDTO(c))
	}
	pendingDTO := make([]dedupCandidateDTO, 0, len(pending))
	for _, c := range pending {
		pendingDTO = append(pendingDTO, toDedupDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"window_seconds": int(window.Seconds()),
		"auto_marked":    markedDTO,
		"pending":        pendingDTO,
	})
}

type dedupMarkRequest struct {
	KeepID int64 `json:"keep_id"`
	DupID  int64 `json:"dup_id"`
}

func (a *API) dedupMark(w http.ResponseWriter, r *http.Request) {
	var req dedupMarkRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := a.Store.ApplyDedup(req.KeepID, req.DupID); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keep_id": req.KeepID, "dup_id": req.DupID, "marked": true})
}

func (a *API) dedupUnmark(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.UndoDedup(id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dup_id": id, "marked": false})
}
