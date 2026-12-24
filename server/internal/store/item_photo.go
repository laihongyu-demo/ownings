package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ItemPhoto 是物品照片的元数据（需求 8.3 item_photo）。
//
// FilePath 是相对数据目录的路径（C1），例如 uploads/items/1/<随机名>.jpg；
// 缩略图路径按命名约定派生，不落库。物理文件的处理由 photos 包 / HTTP 层负责。
type ItemPhoto struct {
	ID         int64
	ItemID     int64
	FilePath   string
	IsMain     bool
	SortOrder  int64
	UploadedAt time.Time
}

const itemPhotoColumns = `id, item_id, file_path, is_main, sort_order, uploaded_at`

// GetItemPhoto 按 ID 取照片元数据。
func (s *Store) GetItemPhoto(id int64) (*ItemPhoto, error) {
	row := s.db.QueryRow(`SELECT `+itemPhotoColumns+` FROM item_photo WHERE id = ?`, id)
	p, err := scanItemPhoto(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取物品照片失败: %w", err)
	}
	return p, nil
}

// ListItemPhotos 返回某物品的照片，按 sort_order、id 升序。
func (s *Store) ListItemPhotos(itemID int64) ([]ItemPhoto, error) {
	rows, err := s.db.Query(
		`SELECT `+itemPhotoColumns+` FROM item_photo WHERE item_id = ? ORDER BY sort_order, id`, itemID)
	if err != nil {
		return nil, fmt.Errorf("查询物品照片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]ItemPhoto, 0)
	for rows.Next() {
		p, err := scanItemPhoto(rows)
		if err != nil {
			return nil, fmt.Errorf("读取物品照片失败: %w", err)
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历物品照片失败: %w", err)
	}
	return out, nil
}

// AddItemPhoto 为物品登记一张已保存的照片，返回带分配后的主图 / 排序信息的记录。
//
// 第一张照片自动成为主图；后续照片 is_main=0、sort_order 递增。
// 物品没有任何照片时即为草稿（派生状态），上传首张后自动转正。
func (s *Store) AddItemPhoto(itemID int64, filePath string) (*ItemPhoto, error) {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return nil, fmt.Errorf("%w: 照片文件路径不能为空", ErrInvalid)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开始登记照片事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM item WHERE id = ?`, itemID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("检查物品失败: %w", err)
	}
	if exists == 0 {
		return nil, ErrNotFound
	}

	var (
		count    int
		maxOrder int64
	)
	if err := tx.QueryRow(
		`SELECT COUNT(*), COALESCE(MAX(sort_order), 0) FROM item_photo WHERE item_id = ?`, itemID,
	).Scan(&count, &maxOrder); err != nil {
		return nil, fmt.Errorf("计算照片排序失败: %w", err)
	}
	isMain := 0
	if count == 0 {
		isMain = 1
	}
	now := time.Now().UTC()
	res, err := tx.Exec(
		`INSERT INTO item_photo (owner_id, item_id, file_path, is_main, sort_order, uploaded_at)
		 VALUES (1, ?, ?, ?, ?, ?)`,
		itemID, filePath, isMain, maxOrder+1, now.Format(timeLayout),
	)
	if err != nil {
		return nil, fmt.Errorf("登记物品照片失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("读取新建照片 ID 失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交登记照片事务失败: %w", err)
	}
	return s.GetItemPhoto(id)
}

// SetMainItemPhoto 把指定物品的指定照片设为主图，并取消该物品其他照片的主图标记。
func (s *Store) SetMainItemPhoto(itemID, photoID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("开始设置主图事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var owned int
	if err := tx.QueryRow(
		`SELECT COUNT(*) FROM item_photo WHERE id = ? AND item_id = ?`, photoID, itemID,
	).Scan(&owned); err != nil {
		return fmt.Errorf("检查物品照片失败: %w", err)
	}
	if owned == 0 {
		return ErrNotFound
	}
	// 先全部清零，再设置目标照片：避免触发 item_photo 的「至多一张主图」唯一索引。
	if _, err := tx.Exec(`UPDATE item_photo SET is_main = 0 WHERE item_id = ? AND is_main = 1`, itemID); err != nil {
		return fmt.Errorf("清除旧主图失败: %w", err)
	}
	if _, err := tx.Exec(`UPDATE item_photo SET is_main = 1 WHERE id = ? AND item_id = ?`, photoID, itemID); err != nil {
		return fmt.Errorf("设置主图失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交主图事务失败: %w", err)
	}
	return nil
}

// DeleteItemPhoto 删除一张照片的元数据，返回被删除的记录（供调用方清理物理文件）。
//
// 若删除的是主图，则在同一事务内把排序最前的剩余照片提升为主图；
// 删除最后一张后物品自然回到草稿状态（无照片）。
func (s *Store) DeleteItemPhoto(itemID, photoID int64) (*ItemPhoto, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开始删除照片事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRow(
		`SELECT `+itemPhotoColumns+` FROM item_photo WHERE id = ? AND item_id = ?`, photoID, itemID)
	photo, err := scanItemPhoto(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取待删除照片失败: %w", err)
	}
	res, err := tx.Exec(`DELETE FROM item_photo WHERE id = ? AND item_id = ?`, photoID, itemID)
	if err != nil {
		return nil, fmt.Errorf("删除物品照片失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("读取照片删除结果失败: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	if photo.IsMain {
		var nextID int64
		err := tx.QueryRow(
			`SELECT id FROM item_photo WHERE item_id = ? ORDER BY sort_order, id LIMIT 1`, itemID,
		).Scan(&nextID)
		if err == nil {
			if _, err := tx.Exec(
				`UPDATE item_photo SET is_main = 1 WHERE id = ? AND item_id = ?`, nextID, itemID,
			); err != nil {
				return nil, fmt.Errorf("提升新主图失败: %w", err)
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("查找新主图失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交删除照片事务失败: %w", err)
	}
	return photo, nil
}

func scanItemPhoto(r rowScanner) (*ItemPhoto, error) {
	var (
		p          ItemPhoto
		isMain     int
		uploadedAt string
	)
	if err := r.Scan(&p.ID, &p.ItemID, &p.FilePath, &isMain, &p.SortOrder, &uploadedAt); err != nil {
		return nil, err
	}
	p.IsMain = isMain == 1
	t, err := time.Parse(timeLayout, uploadedAt)
	if err != nil {
		return nil, fmt.Errorf("解析照片上传时间 %q 失败: %w", uploadedAt, err)
	}
	p.UploadedAt = t
	return &p, nil
}
