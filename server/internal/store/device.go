package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ConfigDeviceTokenDays 是配对设备令牌的有效期（需求 7.17.2：默认 90 天可配）。
const ConfigDeviceTokenDays = "device_token_days"

// PairedDevice 是一台已配对设备（需求 8.6）。
type PairedDevice struct {
	ID         int64
	DeviceName string
	PairedAt   time.Time
	LastSeenAt *time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

// Active 判断该设备当前是否可用。
func (d PairedDevice) Active(now time.Time) bool {
	return d.RevokedAt == nil && now.Before(d.ExpiresAt)
}

// DeviceTokenDays 返回令牌有效期天数（默认 90）。
func (s *Store) DeviceTokenDays() (int, error) {
	raw, err := s.GetConfig(ConfigDeviceTokenDays, "90")
	if err != nil {
		return 90, err
	}
	days := 90
	if _, err := fmt.Sscanf(raw, "%d", &days); err != nil || days <= 0 {
		return 90, nil
	}
	return days, nil
}

// CreatePairedDevice 登记一台新配对设备，只存令牌哈希（需求 7.17.2）。
func (s *Store) CreatePairedDevice(name, tokenHash string, expiresAt time.Time) (*PairedDevice, error) {
	now := time.Now().UTC()
	res, err := s.db.Exec(
		`INSERT INTO paired_device (owner_id, device_name, token_hash, paired_at, expires_at)
		 VALUES (1, ?, ?, ?, ?)`,
		name, tokenHash, now.Format(timeLayout), expiresAt.UTC().Format(timeLayout))
	if err != nil {
		return nil, fmt.Errorf("登记设备失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetPairedDevice(id)
}

// GetPairedDevice 按 ID 取设备。
func (s *Store) GetPairedDevice(id int64) (*PairedDevice, error) {
	row := s.db.QueryRow(
		`SELECT id, device_name, paired_at, last_seen_at, expires_at, revoked_at
		   FROM paired_device WHERE id = ?`, id)
	d, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

// FindActiveDeviceByHash 按令牌哈希查找仍然有效的设备。
func (s *Store) FindActiveDeviceByHash(hash string) (*PairedDevice, error) {
	row := s.db.QueryRow(
		`SELECT id, device_name, paired_at, last_seen_at, expires_at, revoked_at
		   FROM paired_device WHERE token_hash = ?`, hash)
	d, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !d.Active(time.Now().UTC()) {
		return nil, ErrNotFound
	}
	return d, nil
}

// ListPairedDevices 返回全部设备（含已吊销），最新在前。
func (s *Store) ListPairedDevices() ([]PairedDevice, error) {
	rows, err := s.db.Query(
		`SELECT id, device_name, paired_at, last_seen_at, expires_at, revoked_at
		   FROM paired_device ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []PairedDevice
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// TouchDevice 更新最近活跃时间。
func (s *Store) TouchDevice(id int64) error {
	_, err := s.db.Exec(
		`UPDATE paired_device SET last_seen_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeLayout), id)
	return err
}

// RevokeDevice 吊销单台设备（需求 7.17.2）。
func (s *Store) RevokeDevice(id int64) error {
	res, err := s.db.Exec(
		`UPDATE paired_device SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		time.Now().UTC().Format(timeLayout), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: 设备 %d 不存在或已吊销", ErrNotFound, id)
	}
	return nil
}

// RevokeAllDevices 吊销全部设备（需求 7.17.2：「全部吊销」）。
func (s *Store) RevokeAllDevices() (int, error) {
	res, err := s.db.Exec(
		`UPDATE paired_device SET revoked_at = ? WHERE revoked_at IS NULL`,
		time.Now().UTC().Format(timeLayout))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func scanDevice(r rowScanner) (*PairedDevice, error) {
	var (
		d         PairedDevice
		pairedAt  string
		expiresAt string
		lastSeen  sql.NullString
		revokedAt sql.NullString
	)
	if err := r.Scan(&d.ID, &d.DeviceName, &pairedAt, &lastSeen, &expiresAt, &revokedAt); err != nil {
		return nil, err
	}
	d.PairedAt, _ = time.Parse(timeLayout, pairedAt)
	d.ExpiresAt, _ = time.Parse(timeLayout, expiresAt)
	if lastSeen.Valid {
		if v, err := time.Parse(timeLayout, lastSeen.String); err == nil {
			d.LastSeenAt = &v
		}
	}
	if revokedAt.Valid {
		if v, err := time.Parse(timeLayout, revokedAt.String); err == nil {
			d.RevokedAt = &v
		}
	}
	return &d, nil
}
