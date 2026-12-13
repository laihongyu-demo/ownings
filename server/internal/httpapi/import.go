package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/adapter"
)

// maxUploadBytes 是单个账单文件的上限（需求 10 章：附件单文件默认 ≤20MB）。
const maxUploadBytes = 20 << 20

type importPreviewDTO struct {
	AdapterID string `json:"adapter_id"`
	Platform  string `json:"platform"`
	FileHash  string `json:"file_hash"`
	Stats     struct {
		TotalRows   int    `json:"total_rows"`
		Parsed      int    `json:"parsed"`
		Skipped     int    `json:"skipped"`
		Footer      int    `json:"footer"`
		Closed      int    `json:"closed"`
		UnknownSt   int    `json:"unknown_status"`
		BadTime     int    `json:"bad_time"`
		BadAmount   int    `json:"bad_amount"`
		SkipReasons string `json:"skip_reasons"`
		DateFrom    string `json:"date_from,omitempty"`
		DateTo      string `json:"date_to,omitempty"`
	} `json:"stats"`
	Sample []importRecordDTO `json:"sample"`
	Unsaid []importSkipDTO   `json:"skipped_rows"`
	// AlreadyImported 非空表示该文件此前已导入过。
	AlreadyImported string   `json:"already_imported,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}

type importRecordDTO struct {
	OccurDate      string `json:"occur_date"`
	Amount         int64  `json:"amount_cents"`
	Direction      string `json:"direction"`
	Merchant       string `json:"merchant"`
	RawDescription string `json:"raw_description"`
	Status         string `json:"status"`
}

type importSkipDTO struct {
	Line    int    `json:"line"`
	Reason  string `json:"reason"`
	Preview string `json:"preview"`
}

// importPreview 解析上传文件并返回预览，不写库。
func (a *API) importPreview(w http.ResponseWriter, r *http.Request) {
	data, filename, err := readUpload(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ad, ok := adapter.Detect(data)
	if !ok {
		writeError(w, http.StatusBadRequest,
			"无法识别的账单格式："+filename+"。目前支持支付宝 CSV 与微信支付 XLSX")
		return
	}

	parsed, err := ad.Parse(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "解析失败: "+err.Error())
		return
	}

	dto := importPreviewDTO{
		AdapterID: parsed.AdapterID,
		Platform:  parsed.Platform,
		FileHash:  hashBytes(data),
		Warnings:  parsed.Warnings,
	}
	dto.Stats.TotalRows = parsed.Stats.TotalRows
	dto.Stats.Parsed = parsed.Stats.Parsed
	dto.Stats.Skipped = parsed.Stats.Skipped
	dto.Stats.Footer = parsed.Stats.Footer
	dto.Stats.Closed = parsed.Stats.Closed
	dto.Stats.UnknownSt = parsed.Stats.UnknownSt
	dto.Stats.BadTime = parsed.Stats.BadTime
	dto.Stats.BadAmount = parsed.Stats.BadAmount
	dto.Stats.SkipReasons = parsed.Stats.SkipReasons()
	if !parsed.Stats.DateFrom.IsZero() {
		dto.Stats.DateFrom = parsed.Stats.DateFrom.Format("2006-01-02")
		dto.Stats.DateTo = parsed.Stats.DateTo.Format("2006-01-02")
	}

	const sampleSize = 20
	for i, rec := range parsed.Records {
		if i >= sampleSize {
			break
		}
		dto.Sample = append(dto.Sample, importRecordDTO{
			OccurDate:      rec.OccurDate.Format(time.RFC3339),
			Amount:         rec.AmountCents,
			Direction:      rec.Direction,
			Merchant:       rec.Merchant,
			RawDescription: rec.RawDescription,
			Status:         rec.Status,
		})
	}
	for _, s := range parsed.Skipped {
		dto.Unsaid = append(dto.Unsaid, importSkipDTO{Line: s.Line, Reason: s.Reason, Preview: s.Preview})
	}

	// 整文件防重导：提前告知，避免用户走完预览再被拒。
	if f, err := a.Store.FindImportByHash(dto.FileHash); err == nil {
		dto.AlreadyImported = fmt.Sprintf("该文件已于 %s 导入过（批次 #%d）",
			f.ImportedAt.Format("2006-01-02 15:04"), f.ID)
	}

	writeJSON(w, http.StatusOK, dto)
}

// importCommit 重新解析并写库。
//
// 刻意不做「预览结果缓存在服务端」：提交时重新上传同一文件并按哈希校验，
// 服务端保持无状态，避免临时文件与过期缓存带来的一致性问题。
func (a *API) importCommit(w http.ResponseWriter, r *http.Request) {
	data, _, err := readUpload(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	accountID, err := strconv.ParseInt(r.URL.Query().Get("account_id"), 10, 64)
	if err != nil || accountID <= 0 {
		writeError(w, http.StatusBadRequest, "account_id 必填且必须是正整数")
		return
	}

	ad, ok := adapter.Detect(data)
	if !ok {
		writeError(w, http.StatusBadRequest, "无法识别的账单格式")
		return
	}
	parsed, err := ad.Parse(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "解析失败: "+err.Error())
		return
	}

	result, err := a.Store.CommitImport(parsed.AdapterID, hashBytes(data), accountID, parsed.Records)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"import_file_id": result.ImportFileID,
		"inserted":       result.Inserted,
		"revived":        result.Revived,
		"duplicated":     result.Duplicated,
		"skipped":        parsed.Stats.Skipped,
	})
}

type importFileDTO struct {
	ID         int64  `json:"id"`
	AdapterID  string `json:"adapter_id"`
	FileHash   string `json:"file_hash"`
	ImportedAt string `json:"imported_at"`
	RowCount   int    `json:"row_count"`
	DateFrom   string `json:"date_from,omitempty"`
	DateTo     string `json:"date_to,omitempty"`
	RevokedAt  string `json:"revoked_at,omitempty"`
}

func (a *API) listImportFiles(w http.ResponseWriter, _ *http.Request) {
	files, err := a.Store.ListImportFiles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]importFileDTO, 0, len(files))
	for _, f := range files {
		dto := importFileDTO{
			ID:         f.ID,
			AdapterID:  f.AdapterID,
			FileHash:   f.FileHash,
			ImportedAt: f.ImportedAt.Format(time.RFC3339),
			RowCount:   f.RowCount,
		}
		if !f.DateFrom.IsZero() {
			dto.DateFrom = f.DateFrom.Format("2006-01-02")
			dto.DateTo = f.DateTo.Format("2006-01-02")
		}
		if f.RevokedAt != nil {
			dto.RevokedAt = f.RevokedAt.Format(time.RFC3339)
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (a *API) revokeImport(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := a.Store.RevokeImport(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"import_file_id": result.ImportFileID,
		"revoked":        result.Revoked,
	})
}

// readUpload 从 multipart 表单里取出 file 字段。
func readUpload(r *http.Request) ([]byte, string, error) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return nil, "", fmt.Errorf("解析上传表单失败（单文件上限 %d MB）: %w", maxUploadBytes>>20, err)
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, "", errors.New("缺少 file 字段")
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取上传文件失败: %w", err)
	}
	if len(data) > maxUploadBytes {
		return nil, "", fmt.Errorf("文件超过 %d MB 上限", maxUploadBytes>>20)
	}
	return data, header.Filename, nil
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
