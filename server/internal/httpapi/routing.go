package httpapi

import (
	"encoding/json"
	"net/http"
)

type mapRuleDTO struct {
	ID              int64  `json:"id"`
	GroupID         int64  `json:"group_id"`
	Keyword         string `json:"keyword"`
	TargetAccountID int64  `json:"target_account_id"`
	Priority        int    `json:"priority"`
}

// listAccountMapRules 列出某分组的导入分流规则。
func (a *API) listAccountMapRules(w http.ResponseWriter, r *http.Request) {
	groupID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := a.Store.ListAccountMapRules(groupID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]mapRuleDTO, 0, len(list))
	for _, rule := range list {
		out = append(out, mapRuleDTO{
			ID: rule.ID, GroupID: rule.GroupID, Keyword: rule.Keyword,
			TargetAccountID: rule.TargetAccountID, Priority: rule.Priority,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": out})
}

type createMapRuleRequest struct {
	Keyword         string `json:"keyword"`
	TargetAccountID int64  `json:"target_account_id"`
	Priority        int    `json:"priority"`
}

func (a *API) createAccountMapRule(w http.ResponseWriter, r *http.Request) {
	groupID, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req createMapRuleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	rule, err := a.Store.CreateAccountMapRule(groupID, req.TargetAccountID, req.Keyword, req.Priority)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mapRuleDTO{
		ID: rule.ID, GroupID: rule.GroupID, Keyword: rule.Keyword,
		TargetAccountID: rule.TargetAccountID, Priority: rule.Priority,
	})
}

func (a *API) deleteAccountMapRule(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteAccountMapRule(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// routeSummary 是一份账单按组分流后的统计（预览页展示）。
type routeSummary struct {
	AccountID   int64  `json:"account_id"`
	AccountName string `json:"account_name"`
	Count       int    `json:"count"`
}
