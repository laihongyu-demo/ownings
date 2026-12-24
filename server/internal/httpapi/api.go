// Package httpapi 提供 JSON API。路由职责单一：解析入参 → 调用 store → 输出 JSON。
// 业务规则一律放在 store，本包不做业务判断。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/laihongyu-demo/ownings/server/internal/pairing"
	"github.com/laihongyu-demo/ownings/server/internal/photos"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// API 持有依赖。
type API struct {
	Store *store.Store
	// Web 是前端静态资源的处理器；为 nil 时只提供 API。
	Web http.Handler
	// Pairing 管理局域网配对的短时配对码。
	Pairing *pairing.Manager
	// Photos 管理数据目录下的物品照片文件（M2-02）。
	Photos *photos.Manager
}

// New 构造 API；dataDir 是应用数据目录，照片存放在其 uploads/ 子目录。
func New(s *store.Store, dataDir string) *API {
	return &API{Store: s, Pairing: pairing.NewManager(), Photos: photos.NewManager(dataDir)}
}

// Routes 注册路由。
func (a *API) Routes() http.Handler {
	r := chi.NewRouter()
	// L1 鉴权：本机放行，局域网需已配对设备（需求 7.17.1）。
	r.Use(a.requireDevice)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/api/auth/state", a.authState)
	r.Route("/api/pairing", func(r chi.Router) {
		r.Post("/session", a.createPairingSession)
		r.Post("/claim", a.claimPairing)
	})
	r.Route("/api/devices", func(r chi.Router) {
		r.Get("/", a.listDevices)
		r.Delete("/", a.revokeAllDevices)
		r.Delete("/{id}", a.revokeDevice)
	})
	r.Route("/api/account-groups", func(r chi.Router) {
		r.Get("/", a.listAccountGroups)
		r.Post("/", a.createAccountGroup)
		r.Patch("/{id}", a.updateAccountGroup)
		r.Delete("/{id}", a.deleteAccountGroup)
		r.Get("/{id}/rules", a.listAccountMapRules)
		r.Post("/{id}/rules", a.createAccountMapRule)
	})
	r.Delete("/api/account-map-rules/{id}", a.deleteAccountMapRule)
	r.Route("/api/accounts", func(r chi.Router) {
		r.Get("/", a.listAccounts)
		r.Post("/", a.createAccount)
		r.Patch("/{id}", a.updateAccount)
		r.Get("/{id}/balance", a.accountBalance)
		r.Post("/{id}/deactivate", a.deactivate)
		r.Post("/{id}/activate", a.activate)
		r.Patch("/{id}/opening", a.updateOpening)
		r.Post("/{id}/reconcile", a.reconcile)
		r.Get("/{id}/snapshots", a.listSnapshots)
		r.Post("/{id}/snapshots", a.addSnapshot)
	})
	r.Get("/api/reconciliations", a.listReconciliations)
	r.Post("/api/reconciliations/{id}/adjust", a.adjustReconcile)
	r.Route("/api/transactions", func(r chi.Router) {
		r.Get("/", a.listTransactions)
		r.Post("/", a.createTransaction)
		r.Post("/batch/delete", a.batchDeleteTransactions)
		r.Post("/batch/category", a.batchSetCategory)
		r.Post("/batch/tags", a.batchSetTags)
		r.Get("/{id}", a.getTransaction)
		r.Patch("/{id}", a.updateTransaction)
		r.Post("/{id}/refund", a.createRefund)
		r.Delete("/{id}", a.deleteTransaction)
	})
	r.Post("/api/transfers", a.createTransfer)
	r.Route("/api/trash", func(r chi.Router) {
		r.Get("/", a.listTrash)
		r.Put("/retention", a.updateRetention)
		r.Post("/batch/restore", a.batchRestoreTransactions)
		r.Post("/{id}/restore", a.restoreTransaction)
		r.Delete("/{id}", a.purgeTransaction)
	})
	r.Route("/api/templates", func(r chi.Router) {
		r.Get("/", a.listTemplates)
		r.Post("/", a.createTemplate)
		r.Delete("/{id}", a.deleteTemplate)
	})
	r.Route("/api/tags", func(r chi.Router) {
		r.Get("/", a.listTags)
		r.Post("/", a.createTag)
		r.Delete("/{id}", a.deleteTag)
	})
	r.Route("/api/reminders", func(r chi.Router) {
		r.Get("/", a.listReminders)
		r.Post("/{id}/status", a.setReminderStatus)
	})
	r.Get("/api/config/repayment-remind-days", a.getRepaymentConfig)
	r.Put("/api/config/repayment-remind-days", a.setRepaymentConfig)
	r.Put("/api/transactions/{id}/tags", a.setTransactionTags)
	r.Route("/api/import", func(r chi.Router) {
		r.Post("/preview", a.importPreview)
		r.Post("/commit", a.importCommit)
		r.Get("/files", a.listImportFiles)
		r.Post("/files/{id}/revoke", a.revokeImport)
	})
	r.Route("/api/dedup", func(r chi.Router) {
		r.Post("/scan", a.dedupScan)
		r.Post("/mark", a.dedupMark)
		r.Delete("/mark/{id}", a.dedupUnmark)
	})
	r.Route("/api/categories", func(r chi.Router) {
		r.Get("/", a.listCategories)
		r.Post("/", a.createCategory)
		r.Delete("/{id}", a.deleteCategory)
	})
	r.Route("/api/item-categories", func(r chi.Router) {
		r.Get("/", a.listItemCategories)
		r.Post("/", a.createItemCategory)
		r.Patch("/{id}", a.updateItemCategory)
		r.Delete("/{id}", a.deleteItemCategory)
	})
	r.Route("/api/locations", func(r chi.Router) {
		r.Get("/", a.listLocations)
		r.Post("/", a.createLocation)
		r.Patch("/{id}", a.updateLocation)
		r.Delete("/{id}", a.deleteLocation)
	})
	r.Route("/api/items", func(r chi.Router) {
		r.Get("/", a.listItems)
		r.Post("/", a.createItem)
		r.Get("/{id}", a.getItem)
		r.Patch("/{id}", a.updateItem)
		r.Post("/{id}/photos", a.uploadItemPhoto)
		r.Put("/{id}/photos/{photoId}/main", a.setMainItemPhoto)
		r.Delete("/{id}/photos/{photoId}", a.deleteItemPhoto)
	})
	r.Get("/api/item-photos/{id}/file", a.getItemPhotoFile)
	r.Get("/api/item-photos/{id}/thumb", a.getItemPhotoThumb)
	r.Route("/api/rules", func(r chi.Router) {
		r.Get("/", a.listRules)
		r.Post("/", a.createRule)
		r.Delete("/{id}", a.deleteRule)
	})
	r.Post("/api/classify/apply", a.classifyApply)
	r.Patch("/api/transactions/{id}/category", a.setTransactionCategory)
	r.Get("/api/stats", a.statsSummary)

	// 静态资源兜底：必须放在所有 API 路由之后。
	if a.Web != nil {
		r.Handle("/*", a.Web)
	}
	return r
}

// accountDTO 是账户的对外表示。
// 金额一律用「分」的整数字段，并以 _cents 结尾，避免与元混淆。
type accountDTO struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Currency       string `json:"currency"`
	OpeningBalance int64  `json:"opening_balance_cents"`
	OpeningDate    string `json:"opening_date"`
	Description    string `json:"description"`
	GroupID        *int64 `json:"group_id,omitempty"`
	BillingDay     *int   `json:"billing_day,omitempty"`
	DueDay         *int   `json:"due_day,omitempty"`
	BalanceMode    string `json:"balance_mode"`
	IsActive       bool   `json:"is_active"`
	Balance        int64  `json:"balance_cents"`
}

func (a *API) listAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := a.Store.ListAccounts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now().UTC()
	out := make([]accountDTO, 0, len(accounts))
	for _, acc := range accounts {
		bal, err := a.Store.BalanceAsOf(acc.ID, now)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, toDTO(acc, bal))
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": out})
}

type createAccountRequest struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	OpeningBalance int64  `json:"opening_balance_cents"`
	OpeningDate    string `json:"opening_date"`
	Description    string `json:"description"`
	GroupID        *int64 `json:"group_id"`
	BillingDay     *int   `json:"billing_day"`
	DueDay         *int   `json:"due_day"`
	BalanceMode    string `json:"balance_mode"`
}

func (a *API) createAccount(w http.ResponseWriter, r *http.Request) {
	var req createAccountRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	openingDate, err := parseDate(req.OpeningDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// 0 视为「未设置账期」
	if req.BillingDay != nil && *req.BillingDay == 0 {
		req.BillingDay = nil
	}
	if req.DueDay != nil && *req.DueDay == 0 {
		req.DueDay = nil
	}
	acc, err := a.Store.CreateAccount(store.CreateAccountInput{
		Name:           req.Name,
		Type:           store.AccountType(req.Type),
		OpeningBalance: req.OpeningBalance,
		OpeningDate:    openingDate,
		Description:    req.Description,
		GroupID:        req.GroupID,
		BillingDay:     req.BillingDay,
		DueDay:         req.DueDay,
		BalanceMode:    req.BalanceMode,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toDTO(*acc, acc.OpeningBalance))
}

func (a *API) accountBalance(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	asOf := time.Now().UTC()
	if raw := r.URL.Query().Get("asOf"); raw != "" {
		asOf, err = parseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "asOf 参数非法: "+err.Error())
			return
		}
	}
	bal, err := a.Store.BalanceAsOf(id, asOf)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id":    id,
		"as_of":         asOf.Format(time.RFC3339),
		"balance_cents": bal,
	})
}

func (a *API) deactivate(w http.ResponseWriter, r *http.Request) {
	a.setActive(w, r, false)
}

func (a *API) activate(w http.ResponseWriter, r *http.Request) {
	a.setActive(w, r, true)
}

func (a *API) setActive(w http.ResponseWriter, r *http.Request, active bool) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.SetActive(id, active); err != nil {
		writeStoreError(w, err)
		return
	}
	acc, err := a.Store.GetAccount(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	bal, err := a.Store.CurrentBalance(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(*acc, bal))
}

type updateOpeningRequest struct {
	NewBalance int64  `json:"new_balance_cents"`
	Reason     string `json:"reason"`
}

func (a *API) updateOpening(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateOpeningRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	acc, err := a.Store.UpdateOpeningBalance(store.UpdateOpeningInput{
		AccountID:  id,
		NewBalance: req.NewBalance,
		Reason:     req.Reason,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	bal, err := a.Store.CurrentBalance(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(*acc, bal))
}

func toDTO(a store.Account, balance int64) accountDTO {
	return accountDTO{
		ID:             a.ID,
		Name:           a.Name,
		Type:           string(a.Type),
		Currency:       a.Currency,
		OpeningBalance: a.OpeningBalance,
		OpeningDate:    a.OpeningDate.Format("2006-01-02"),
		Description:    a.Description,
		GroupID:        a.GroupID,
		BillingDay:     a.BillingDay,
		DueDay:         a.DueDay,
		BalanceMode:    a.BalanceMode,
		IsActive:       a.IsActive,
		Balance:        balance,
	}
}

type updateAccountRequest struct {
	Name        *string `json:"name"`
	Type        *string `json:"type"`
	Description *string `json:"description"`
	GroupID     *int64  `json:"group_id"`
	ClearGroup  bool    `json:"clear_group"`
	BillingDay  *int    `json:"billing_day"`
	DueDay      *int    `json:"due_day"`
	BalanceMode *string `json:"balance_mode"`
}

// updateAccount 编辑账户名称、类型与描述。
func (a *API) updateAccount(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req updateAccountRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}

	in := store.UpdateAccountInput{
		Name: req.Name, Description: req.Description,
		GroupID: req.GroupID, ClearGroup: req.ClearGroup,
		BillingDay: req.BillingDay, DueDay: req.DueDay,
		BalanceMode: req.BalanceMode,
	}
	if req.Type != nil {
		t := store.AccountType(*req.Type)
		in.Type = &t
	}
	acc, err := a.Store.UpdateAccount(id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	bal, err := a.Store.CurrentBalance(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(*acc, bal))
}

// parseDate 接受 "2006-01-02" 或 RFC3339。
//
// 纯日期必须按**本地时区**解释：用户说「12-01」指的是本地 12 月 1 日，
// 若按 UTC 零点解析，在东八区就变成了本地 08:00，当天 0–8 点的交易会被漏在区间外。
// 返回的 time 保留本地时区，由存储层在查询时统一转 UTC。
func parseDate(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, errors.New("日期不能为空")
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, errors.New("日期格式应为 YYYY-MM-DD 或 RFC3339")
	}
	return t.UTC(), nil
}

func idParam(r *http.Request) (int64, error) {
	raw := chi.URLParam(r, "id")
	return parseID(raw)
}

// parseID 解析路径或查询参数里的正整数 ID。
func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("id 非法")
	}
	return id, nil
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
