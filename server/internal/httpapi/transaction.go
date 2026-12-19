package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// transactionDTO 是交易的对外表示。
type transactionDTO struct {
	ID             int64    `json:"id"`
	AccountID      int64    `json:"account_id"`
	OccurDate      string   `json:"occur_date"`
	Amount         int64    `json:"amount_cents"`
	Direction      string   `json:"direction"`
	TransferPairID *int64   `json:"transfer_pair_id,omitempty"`
	RefundOf       *int64   `json:"refund_of,omitempty"`
	CategoryID     *int64   `json:"category_id,omitempty"`
	Merchant       string   `json:"merchant"`
	RawDescription string   `json:"raw_description"`
	RawCategory    string   `json:"raw_category"`
	DisplayName    string   `json:"display_name"`
	Memo           string   `json:"memo"`
	Source         string   `json:"source"`
	IsRecurring    bool     `json:"is_recurring"`
	IsTransfer     bool     `json:"is_transfer"`
	Tags           []tagDTO `json:"tags,omitempty"`
}

func toTransactionDTO(t store.Transaction) transactionDTO {
	return transactionDTO{
		ID:             t.ID,
		AccountID:      t.AccountID,
		OccurDate:      t.OccurDate.Format(time.RFC3339),
		Amount:         t.Amount,
		Direction:      string(t.Direction),
		TransferPairID: t.TransferPairID,
		RefundOf:       t.RefundOf,
		CategoryID:     t.CategoryID,
		Merchant:       t.Merchant,
		RawDescription: t.RawDescription,
		RawCategory:    t.RawCategory,
		DisplayName:    t.DisplayName,
		Memo:           t.Memo,
		Source:         t.Source,
		IsRecurring:    t.IsRecurring,
		IsTransfer:     t.IsTransfer(),
	}
}

type createTransactionRequest struct {
	AccountID   int64  `json:"account_id"`
	Amount      int64  `json:"amount_cents"`
	Direction   string `json:"direction"`
	OccurDate   string `json:"occur_date"`
	CategoryID  *int64 `json:"category_id"`
	Merchant    string `json:"merchant"`
	Memo        string `json:"memo"`
	IsRecurring bool   `json:"is_recurring"`
}

func (a *API) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req createTransactionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	occurDate, err := parseDate(req.OccurDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := a.Store.CreateTransaction(store.CreateTransactionInput{
		AccountID:   req.AccountID,
		Amount:      req.Amount,
		Direction:   store.Direction(req.Direction),
		OccurDate:   occurDate,
		CategoryID:  req.CategoryID,
		Merchant:    req.Merchant,
		Memo:        req.Memo,
		IsRecurring: req.IsRecurring,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTransactionDTO(*t))
}

func (a *API) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := a.Store.GetTransaction(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransactionDTO(*t))
}

type updateTransactionRequest struct {
	DisplayName   *string `json:"display_name"`
	Memo          *string `json:"memo"`
	CategoryID    *int64  `json:"category_id"`
	ClearCategory bool    `json:"clear_category"`
}

// updateTransaction 编辑交易的用户侧字段（自定义名称、备注、分类）。
// 金额、日期、方向、账户属于账目事实，不通过此接口修改。
func (a *API) updateTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateTransactionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	t, err := a.Store.UpdateTransaction(id, store.UpdateTransactionInput{
		DisplayName:   req.DisplayName,
		Memo:          req.Memo,
		CategoryID:    req.CategoryID,
		ClearCategory: req.ClearCategory,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTransactionDTO(*t))
}

func (a *API) listTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := store.TransactionFilter{
		Limit:  parsePositive(q.Get("limit"), 50),
		Offset: parsePositive(q.Get("offset"), 0),
	}
	if raw := q.Get("account_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "account_id 非法")
			return
		}
		filter.AccountID = &id
	}
	if raw := q.Get("from"); raw != "" {
		t, err := parseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "from 参数非法: "+err.Error())
			return
		}
		filter.From = &t
	}
	if raw := q.Get("to"); raw != "" {
		t, err := parseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "to 参数非法: "+err.Error())
			return
		}
		filter.To = &t
	}
	if raw := q.Get("tag_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "tag_id 非法")
			return
		}
		filter.TagID = &id
	}
	if s := q.Get("q"); s != "" {
		filter.Q = s
	}

	list, err := a.Store.ListTransactions(filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 批量取标签，避免列表页 N+1 查询
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		ids = append(ids, t.ID)
	}
	tagsMap, err := a.Store.TagsForTransactions(ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]transactionDTO, 0, len(list))
	for _, t := range list {
		dto := toTransactionDTO(t)
		dto.Tags = toTagDTOs(tagsMap[t.ID])
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": out})
}

type transferRequest struct {
	FromAccountID int64  `json:"from_account_id"`
	ToAccountID   int64  `json:"to_account_id"`
	Amount        int64  `json:"amount_cents"`
	OccurDate     string `json:"occur_date"`
	Memo          string `json:"memo"`
}

type refundRequest struct {
	Amount    int64  `json:"amount_cents"`
	OccurDate string `json:"occur_date"`
	Memo      string `json:"memo"`
}

// createRefund 给一笔支出登记退款（需求 7.1.2）。
func (a *API) createRefund(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req refundRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	occurDate := time.Now()
	if req.OccurDate != "" {
		t, err := parseDate(req.OccurDate)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		occurDate = t
	}
	tx, err := a.Store.CreateRefund(store.RefundInput{
		OriginalID: id,
		Amount:     req.Amount,
		OccurDate:  occurDate,
		Memo:       req.Memo,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTransactionDTO(*tx))
}

func (a *API) createTransfer(w http.ResponseWriter, r *http.Request) {
	var req transferRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	occurDate, err := parseDate(req.OccurDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	from, to, err := a.Store.CreateTransfer(store.TransferInput{
		FromAccountID: req.FromAccountID,
		ToAccountID:   req.ToAccountID,
		Amount:        req.Amount,
		OccurDate:     occurDate,
		Memo:          req.Memo,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"from": toTransactionDTO(*from),
		"to":   toTransactionDTO(*to),
	})
}

// ---------- 模板 ----------

type templateDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Amount    int64  `json:"amount_cents"`
	Direction string `json:"direction"`
	AccountID *int64 `json:"account_id,omitempty"`
	Merchant  string `json:"merchant"`
	Memo      string `json:"memo"`
}

func toTemplateDTO(t store.Template) templateDTO {
	return templateDTO{
		ID:        t.ID,
		Name:      t.Name,
		Amount:    t.Amount,
		Direction: string(t.Direction),
		AccountID: t.AccountID,
		Merchant:  t.Merchant,
		Memo:      t.Memo,
	}
}

type createTemplateRequest struct {
	Name      string `json:"name"`
	Amount    int64  `json:"amount_cents"`
	Direction string `json:"direction"`
	AccountID *int64 `json:"account_id"`
	Merchant  string `json:"merchant"`
	Memo      string `json:"memo"`
}

func (a *API) createTemplate(w http.ResponseWriter, r *http.Request) {
	var req createTemplateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	t, err := a.Store.CreateTemplate(store.CreateTemplateInput{
		Name:      req.Name,
		Amount:    req.Amount,
		Direction: store.Direction(req.Direction),
		AccountID: req.AccountID,
		Merchant:  req.Merchant,
		Memo:      req.Memo,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTemplateDTO(*t))
}

func (a *API) listTemplates(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListTemplates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]templateDTO, 0, len(list))
	for _, t := range list {
		out = append(out, toTemplateDTO(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out})
}

func (a *API) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.DeleteTemplate(id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parsePositive(raw string, def int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return def
	}
	return n
}
