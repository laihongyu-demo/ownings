package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// ---------- 分类 ----------

type categoryDTO struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id,omitempty"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

func toCategoryDTO(c store.Category) categoryDTO {
	return categoryDTO{ID: c.ID, ParentID: c.ParentID, Name: c.Name, Kind: c.Kind}
}

func (a *API) listCategories(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListCategories()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]categoryDTO, 0, len(list))
	for _, c := range list {
		out = append(out, toCategoryDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": out})
}

type createCategoryRequest struct {
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
	Kind     string `json:"kind"`
}

func (a *API) createCategory(w http.ResponseWriter, r *http.Request) {
	var req createCategoryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	c, err := a.Store.CreateCategory(req.Name, req.ParentID, req.Kind)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCategoryDTO(*c))
}

func (a *API) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteCategory(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- 分类规则 ----------

type ruleDTO struct {
	ID         int64  `json:"id"`
	MatchType  string `json:"match_type"`
	MatchValue string `json:"match_value"`
	CategoryID int64  `json:"category_id"`
	Priority   int64  `json:"priority"`
	Enabled    bool   `json:"enabled"`
}

func toRuleDTO(r store.Rule) ruleDTO {
	return ruleDTO{
		ID: r.ID, MatchType: string(r.MatchType), MatchValue: r.MatchValue,
		CategoryID: r.CategoryID, Priority: r.Priority, Enabled: r.Enabled,
	}
}

func (a *API) listRules(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]ruleDTO, 0, len(list))
	for _, r := range list {
		out = append(out, toRuleDTO(r))
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": out})
}

type createRuleRequest struct {
	MatchType  string `json:"match_type"`
	MatchValue string `json:"match_value"`
	CategoryID int64  `json:"category_id"`
	Priority   int64  `json:"priority"`
}

func (a *API) createRule(w http.ResponseWriter, r *http.Request) {
	var req createRuleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	rule, err := a.Store.CreateRule(store.CreateRuleInput{
		MatchType:  store.RuleMatchType(req.MatchType),
		MatchValue: req.MatchValue,
		CategoryID: req.CategoryID,
		Priority:   req.Priority,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toRuleDTO(*rule))
}

func (a *API) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteRule(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// classifyApply 对未分类交易批量套用规则（需求 7.1.5「未命中 → 批量归类」的第一步）。
func (a *API) classifyApply(w http.ResponseWriter, _ *http.Request) {
	n, err := a.Store.ApplyRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"classified": n})
}

type setCategoryRequest struct {
	CategoryID      int64  `json:"category_id"`
	RememberKeyword string `json:"remember_keyword"`
}

// setTransactionCategory 手工归类，可选「记住规则」形成学习闭环。
func (a *API) setTransactionCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req setCategoryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := a.Store.SetTransactionCategory(id, req.CategoryID, req.RememberKeyword); err != nil {
		writeStoreError(w, err)
		return
	}
	tx, err := a.Store.GetTransaction(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransactionDTO(*tx))
}

// ---------- 统计 ----------

func (a *API) statsSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 1, 0).Add(-time.Second)

	if raw := q.Get("from"); raw != "" {
		t, err := parseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "from 参数非法: "+err.Error())
			return
		}
		from = t
	}
	if raw := q.Get("to"); raw != "" {
		t, err := parseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "to 参数非法: "+err.Error())
			return
		}
		// 纯日期时包含当天：parseDate 返回的是本地零点，加满一天即可覆盖到 23:59:59。
		if len(raw) == 10 {
			t = t.Add(24*time.Hour - time.Second)
		}
		to = t
	}
	if to.Before(from) {
		writeError(w, http.StatusBadRequest, "to 不能早于 from")
		return
	}

	var accountID *int64
	if raw := q.Get("account_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "account_id 非法")
			return
		}
		accountID = &id
	}

	summary, err := a.Store.StatsSummary(from, to, accountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type catDTO struct {
		CategoryID *int64 `json:"category_id,omitempty"`
		Name       string `json:"name"`
		ParentID   *int64 `json:"parent_id,omitempty"`
		RootID     *int64 `json:"root_id,omitempty"`
		Income     int64  `json:"income_cents"`
		Expense    int64  `json:"expense_cents"`
		Gross      int64  `json:"gross_expense_cents"`
	}
	type monthDTO struct {
		Month   string `json:"month"`
		Income  int64  `json:"income_cents"`
		Expense int64  `json:"expense_cents"`
		Gross   int64  `json:"gross_expense_cents"`
	}

	cats := make([]catDTO, 0, len(summary.ByCategory))
	for _, c := range summary.ByCategory {
		cats = append(cats, catDTO{
			CategoryID: c.CategoryID, Name: c.Name, ParentID: c.ParentID, RootID: c.RootID,
			Income: c.Income, Expense: c.Expense, Gross: c.Gross,
		})
	}
	months := make([]monthDTO, 0, len(summary.ByMonth))
	for _, m := range summary.ByMonth {
		months = append(months, monthDTO{Month: m.Month, Income: m.Income, Expense: m.Expense, Gross: m.Gross})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"from":                from.Format("2006-01-02"),
		"to":                  to.Format("2006-01-02"),
		"income_cents":        summary.Income,
		"expense_cents":       summary.Expense,
		"gross_expense_cents": summary.GrossExpense,
		"net_cents":           summary.Income - summary.Expense,
		"by_category":         cats,
		"by_month":            months,
	})
}
