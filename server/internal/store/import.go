package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/adapter"
)

// ImportFile 是一次账单导入的批次记录（需求 8.2 import_file）。
type ImportFile struct {
	ID         int64
	AdapterID  string
	FileHash   string
	ImportedAt time.Time
	RowCount   int
	DateFrom   time.Time
	DateTo     time.Time
	RevokedAt  *time.Time
}

// Imported 是导入结果统计。
type Imported struct {
	ImportFileID int64
	Inserted     int
	Duplicated   int // 命中唯一索引、被跳过的重复交易
	Revived      int // 之前被撤销、本次重新启用的交易
	Revoked      int
}

// FindImportByHash 按文件哈希查找已导入批次。
// 命中即表示「同一份文件已经导过」——需求 7.1.3 的整文件防重导。
func (s *Store) FindImportByHash(hash string) (*ImportFile, error) {
	row := s.db.QueryRow(
		`SELECT id, adapter_id, file_hash, imported_at, row_count, date_from, date_to, revoked_at
		   FROM import_file WHERE file_hash = ?`, hash)
	f, err := scanImportFile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return f, err
}

// FindActiveImportByHash 查找**未撤销**的同哈希批次。
// 只有它才应该拦住重导；已撤销的批次必须允许重来，否则「撤销」没有意义。
func (s *Store) FindActiveImportByHash(hash string) (*ImportFile, error) {
	row := s.db.QueryRow(
		`SELECT id, adapter_id, file_hash, imported_at, row_count, date_from, date_to, revoked_at
		   FROM import_file WHERE file_hash = ? AND revoked_at IS NULL
		  ORDER BY id DESC LIMIT 1`, hash)
	f, err := scanImportFile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return f, err
}

// ListImportFiles 返回导入批次列表，最新在前。
func (s *Store) ListImportFiles() ([]ImportFile, error) {
	rows, err := s.db.Query(
		`SELECT id, adapter_id, file_hash, imported_at, row_count, date_from, date_to, revoked_at
		   FROM import_file ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []ImportFile
	for rows.Next() {
		f, err := scanImportFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

// CommitImport 把解析好的记录写入交易表，并登记导入批次。
//
// 幂等性靠 transaction.external_id 的唯一索引（ADR-0007）：
// 同一平台重复导入时，重复行被 INSERT OR IGNORE 丢弃并计入 Duplicated。
func (s *Store) CommitImport(adapterID, fileHash string, accountID int64, records []adapter.Record) (*Imported, error) {
	ids := make([]int64, len(records))
	for i := range ids {
		ids[i] = accountID
	}
	return s.CommitImportRouted(adapterID, fileHash, ids, records)
}

// CommitImportRouted 与 CommitImport 相同，但每条记录可落到不同账户（账户组分流）。
// accountIDs 与 records 一一对应。
func (s *Store) CommitImportRouted(adapterID, fileHash string, accountIDs []int64, records []adapter.Record) (*Imported, error) {
	if len(records) == 0 {
		return nil, fmt.Errorf("%w: 没有可导入的记录", ErrInvalid)
	}
	if len(accountIDs) != len(records) {
		return nil, fmt.Errorf("%w: 账户数与记录数不一致", ErrInvalid)
	}
	checked := map[int64]bool{}
	for _, id := range accountIDs {
		if checked[id] {
			continue
		}
		checked[id] = true
		if err := s.requireActiveAccount(id); err != nil {
			return nil, err
		}
	}

	// 整文件防重导：同一哈希已导入过就直接拒绝（需求 7.1.3）。
	// 但**已撤销**的批次不算——撤销的目的就是允许重来。
	if existing, err := s.FindActiveImportByHash(fileHash); err == nil {
		return nil, fmt.Errorf("%w: 该文件已于 %s 导入过（批次 #%d）",
			ErrInvalid, existing.ImportedAt.Format("2006-01-02 15:04"), existing.ID)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	res, err := tx.Exec(
		`INSERT INTO import_file (owner_id, adapter_id, file_hash, imported_at, row_count, date_from, date_to)
		 VALUES (1, ?, ?, ?, ?, ?, ?)`,
		adapterID, fileHash, now.Format(timeLayout), len(records),
		records[0].OccurDate.UTC().Format(timeLayout),
		records[len(records)-1].OccurDate.UTC().Format(timeLayout),
	)
	if err != nil {
		return nil, fmt.Errorf("登记导入批次失败: %w", err)
	}
	fileID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	inserted, duplicated, revived := 0, 0, 0
	insertStmt, err := tx.Prepare(
		`INSERT OR IGNORE INTO "transaction"
		   (owner_id, account_id, occur_date, amount, direction, merchant, raw_description,
		    raw_category, memo, source, source_file_id, external_id, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, 'import', ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = insertStmt.Close() }()

	for i, r := range records {
		accountID := accountIDs[i]
		// 交易号已存在？被撤销过的直接「复活」，否则算重复跳过。
		// 复活时用本次解析结果刷新平台字段，这样补列（如 V0007 的 raw_category）
		// 可以通过「撤销 + 重导」回填到历史数据上。
		var (
			existingID int64
			deletedAt  sql.NullString
		)
		err := tx.QueryRow(
			`SELECT id, deleted_at FROM "transaction" WHERE external_id = ?`, r.ExternalID,
		).Scan(&existingID, &deletedAt)
		if err == nil {
			if !deletedAt.Valid {
				duplicated++
				continue
			}
			if _, err := tx.Exec(
				`UPDATE "transaction"
				    SET deleted_at = NULL, account_id = ?, occur_date = ?, amount = ?, direction = ?,
				        merchant = ?, raw_description = ?, raw_category = ?, memo = ?, source_file_id = ?
				  WHERE id = ?`,
				accountID, r.OccurDate.UTC().Format(timeLayout), r.AmountCents, r.Direction,
				r.Merchant, r.RawDescription, r.RawCategory, r.Memo, fileID, existingID,
			); err != nil {
				return nil, fmt.Errorf("恢复已撤销的交易失败（%s）: %w", r.ExternalID, err)
			}
			revived++
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		out, err := insertStmt.Exec(
			accountID, r.OccurDate.UTC().Format(timeLayout), r.AmountCents, r.Direction,
			r.Merchant, r.RawDescription, r.RawCategory, r.Memo, fileID, r.ExternalID, now.Format(timeLayout),
		)
		if err != nil {
			return nil, fmt.Errorf("写入交易失败（%s）: %w", r.ExternalID, err)
		}
		n, err := out.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n == 0 {
			duplicated++
		} else {
			inserted++
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Imported{ImportFileID: fileID, Inserted: inserted, Duplicated: duplicated, Revived: revived}, nil
}

// RevokeImport 撤销一个导入批次（需求 7.1.3「支持按批次范围撤销」）。
//
// 采用软删除（deleted_at），与需求 7.20 的回收站保持一致：
// 撤销不是用户主动删账，数据应可恢复。
func (s *Store) RevokeImport(importFileID int64) (*Imported, error) {
	now := time.Now().UTC().Format(timeLayout)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var revokedAt sql.NullString
	if err := tx.QueryRow(`SELECT revoked_at FROM import_file WHERE id = ?`, importFileID).Scan(&revokedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if revokedAt.Valid {
		return nil, fmt.Errorf("%w: 该批次已撤销", ErrInvalid)
	}

	res, err := tx.Exec(
		`UPDATE "transaction" SET deleted_at = ? WHERE source_file_id = ? AND deleted_at IS NULL`,
		now, importFileID)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(`UPDATE import_file SET revoked_at = ? WHERE id = ?`, now, importFileID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Imported{ImportFileID: importFileID, Revoked: int(affected)}, nil
}

type importScanner interface {
	Scan(dest ...any) error
}

func scanImportFile(r importScanner) (*ImportFile, error) {
	var (
		f         ImportFile
		imported  string
		dateFrom  sql.NullString
		dateTo    sql.NullString
		revokedAt sql.NullString
	)
	if err := r.Scan(&f.ID, &f.AdapterID, &f.FileHash, &imported, &f.RowCount,
		&dateFrom, &dateTo, &revokedAt); err != nil {
		return nil, err
	}
	f.ImportedAt, _ = time.Parse(timeLayout, imported)
	if dateFrom.Valid {
		f.DateFrom, _ = time.Parse(timeLayout, dateFrom.String)
	}
	if dateTo.Valid {
		f.DateTo, _ = time.Parse(timeLayout, dateTo.String)
	}
	if revokedAt.Valid {
		if v, err := time.Parse(timeLayout, revokedAt.String); err == nil {
			f.RevokedAt = &v
		}
	}
	return &f, nil
}
