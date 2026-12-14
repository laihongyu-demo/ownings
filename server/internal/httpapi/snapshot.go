package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

type snapshotDTO struct {
	ID           int64  `json:"id"`
	SnapshotDate string `json:"snapshot_date"`
	Balance      int64  `json:"balance_cents"`
	Note         string `json:"note"`
	Gain         int64  `json:"gain_cents"`
}

func (a *API) listSnapshots(w http.ResponseWriter, r *http.Request) {
	accountID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	acc, err := a.Store.GetAccount(accountID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	list, err := a.Store.ListSnapshots(accountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 逐段计算收益：本次结余 − 上次结余 − 期间净流入
	out := make([]snapshotDTO, 0, len(list))
	prevBalance := acc.OpeningBalance
	prevDate := dayStartOf(acc.OpeningDate)
	for _, sn := range list {
		net, err := a.Store.NetFlowBetween(accountID, prevDate, sn.SnapshotDate)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, snapshotDTO{
			ID: sn.ID, SnapshotDate: sn.SnapshotDate.Format("2006-01-02"),
			Balance: sn.Balance, Note: sn.Note,
			Gain: sn.Balance - prevBalance - net,
		})
		prevBalance = sn.Balance
		prevDate = sn.SnapshotDate
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"balance_mode": acc.BalanceMode,
		"snapshots":    out,
	})
}

type addSnapshotRequest struct {
	Date         string `json:"date"`
	BalanceCents int64  `json:"balance_cents"`
	Note         string `json:"note"`
}

func (a *API) addSnapshot(w http.ResponseWriter, r *http.Request) {
	accountID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req addSnapshotRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	date := time.Now()
	if req.Date != "" {
		date, err = parseDate(req.Date)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	res, err := a.Store.AddSnapshot(accountID, date, req.BalanceCents, req.Note)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"snapshot": snapshotDTO{
			ID: res.Snapshot.ID, SnapshotDate: res.Snapshot.SnapshotDate.Format("2006-01-02"),
			Balance: res.Snapshot.Balance, Note: res.Snapshot.Note, Gain: res.Gain,
		},
	})
}

func dayStartOf(t time.Time) time.Time {
	t = t.In(time.Local)
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}
