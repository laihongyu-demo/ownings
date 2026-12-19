package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

type reminderDTO struct {
	ID          int64  `json:"id"`
	Type        string `json:"type"`
	RefID       int64  `json:"ref_id"`
	TriggerDate string `json:"trigger_date"`
	Status      string `json:"status"`
	// RefName 是关联对象的展示名（还款提醒即账户名），方便前端直接显示
	RefName string `json:"ref_name,omitempty"`
}

// listReminders 返回提醒列表。查看前先扫描一次还款提醒，避免依赖定时任务。
func (a *API) listReminders(w http.ResponseWriter, r *http.Request) {
	if _, err := a.Store.GenerateRepaymentReminders(time.Now()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list, err := a.Store.ListReminders(r.URL.Query().Get("status"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 账户名映射：当前只有 repayment 类型需要
	accounts, err := a.Store.ListAccounts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := make(map[int64]string, len(accounts))
	for _, acc := range accounts {
		names[acc.ID] = acc.Name
	}

	out := make([]reminderDTO, 0, len(list))
	for _, rem := range list {
		dto := reminderDTO{
			ID: rem.ID, Type: rem.Type, RefID: rem.RefID,
			TriggerDate: rem.TriggerDate.Format("2006-01-02"),
			Status:      rem.Status,
		}
		if rem.Type == "repayment" {
			dto.RefName = names[rem.RefID]
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminders": out})
}

type reminderStatusRequest struct {
	Status string `json:"status"`
}

func (a *API) setReminderStatus(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req reminderStatusRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := a.Store.SetReminderStatus(id, req.Status); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// getRepaymentConfig 返回还款提醒提前天数。
func (a *API) getRepaymentConfig(w http.ResponseWriter, _ *http.Request) {
	days, err := a.Store.RepaymentRemindDays()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days})
}

func (a *API) setRepaymentConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days int `json:"days"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := a.Store.SetRepaymentRemindDays(req.Days); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": req.Days})
}
