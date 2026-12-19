// Package migrate 实现最小可用的数据库迁移器。
//
// 设计见 docs/design/m1/03-数据库迁移设计初稿.md。要点：
//   - 迁移脚本由 server/migrations 包 embed 进二进制
//   - 每个版本在**单个事务**内执行，失败即整体回滚，不留半成品
//   - 应用前校验已发布版本的 checksum，防止脚本被改导致新旧库结构分叉
//   - 有文件库路径时，应用前强制备份；备份失败则拒绝迁移
package migrate

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/laihongyu-demo/ownings/server/migrations"
)

// Migration 是一个版本的迁移脚本对。
type Migration struct {
	Version  int
	Name     string
	UpSQL    string
	DownSQL  string
	Checksum string // UpSQL 的 SHA256
}

var fileNamePattern = regexp.MustCompile(`^V(\d{4})__(.+)\.(up|down)\.sql$`)

// Load 读取并校验全部迁移脚本。缺少 up 或 down 都视为脚本错误。
func Load() ([]Migration, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("读取迁移目录失败: %w", err)
	}

	type partial struct {
		name string
		up   string
		down string
	}
	byVersion := map[int]*partial{}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := fileNamePattern.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		version, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("迁移文件名版本号非法: %s", e.Name())
		}
		body, err := migrations.FS.ReadFile(e.Name())
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", e.Name(), err)
		}
		p := byVersion[version]
		if p == nil {
			p = &partial{name: m[2]}
			byVersion[version] = p
		}
		if p.name != m[2] {
			return nil, fmt.Errorf("版本 %04d 的 up/down 名称不一致: %q vs %q", version, p.name, m[2])
		}
		if m[3] == "up" {
			p.up = string(body)
		} else {
			p.down = string(body)
		}
	}

	out := make([]Migration, 0, len(byVersion))
	for version, p := range byVersion {
		if strings.TrimSpace(p.up) == "" {
			return nil, fmt.Errorf("版本 %04d 缺少 up 脚本", version)
		}
		if strings.TrimSpace(p.down) == "" {
			return nil, fmt.Errorf("版本 %04d 缺少 down 脚本", version)
		}
		sum := sha256.Sum256([]byte(p.up))
		out = append(out, Migration{
			Version:  version,
			Name:     p.name,
			UpSQL:    p.up,
			DownSQL:  p.down,
			Checksum: hex.EncodeToString(sum[:]),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

const createSchemaTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    applied_at TEXT NOT NULL,
    checksum   TEXT NOT NULL
)`

// UpOptions 控制一次前进迁移的行为。
type UpOptions struct {
	// DBPath 是数据库文件路径；非空且不是内存库时，迁移前会备份。
	DBPath string
	// BackupDir 是备份目录，默认取数据库同级的 backup/ 目录。
	BackupDir string
	// Now 供测试注入时间。
	Now func() time.Time
}

// Up 应用所有尚未应用的版本，返回本次应用的版本号。
func Up(db *sql.DB, opts UpOptions) ([]int, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if err := ensureSchemaTable(db); err != nil {
		return nil, err
	}

	all, err := Load()
	if err != nil {
		return nil, err
	}

	applied, err := appliedVersions(db)
	if err != nil {
		return nil, err
	}

	// checksum 校验：已应用的版本，脚本内容必须与当初一致。
	for _, m := range all {
		rec, ok := applied[m.Version]
		if !ok {
			continue
		}
		if rec.checksum != m.Checksum {
			return nil, fmt.Errorf(
				"迁移 V%04d 的脚本内容与已应用版本不一致（库内 %s，当前 %s）："+
					"已发布的迁移不得修改，若确需变更请新增一个版本",
				m.Version, rec.checksum[:12], m.Checksum[:12])
		}
	}

	var pending []Migration
	for _, m := range all {
		if _, ok := applied[m.Version]; !ok {
			pending = append(pending, m)
		}
	}
	if len(pending) == 0 {
		return nil, nil
	}

	// 只要有待应用版本，就先备份。备份失败则不迁移。
	if opts.DBPath != "" && opts.DBPath != ":memory:" {
		if err := backupDatabase(opts.DBPath, opts.BackupDir, pending[0].Version, opts.Now()); err != nil {
			return nil, fmt.Errorf("迁移前备份失败，已中止迁移: %w", err)
		}
	}

	var done []int
	for _, m := range pending {
		if err := applyOne(db, m, opts.Now()); err != nil {
			return done, fmt.Errorf("应用迁移 V%04d__%s 失败: %w", m.Version, m.Name, err)
		}
		done = append(done, m.Version)
	}
	return done, nil
}

// applyOne 在单个事务内执行一个版本，并登记到 schema_migrations。
func applyOne(db *sql.DB, m Migration, now time.Time) error {
	// 有些迁移需要重建表（SQLite 不支持修改 CHECK 约束，只能建新表、拷贝、删旧表）。
	// 外键开启时 DROP TABLE 会触发约束失败或级联删除，SQLite 官方建议重建期间关闭外键。
	// 必须在事务外设置：事务内 PRAGMA foreign_keys 是空操作。
	// 本项目的连接池固定单连接（db.Open 中 SetMaxOpenConns(1)），因此设置对本事务有效。
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer func() { _, _ = db.Exec(`PRAGMA foreign_keys = ON`) }()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, stmt := range splitStatements(m.UpSQL) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("语句执行失败: %w\n--- 语句 ---\n%s", err, truncate(stmt, 300))
		}
	}

	if _, err := tx.Exec(
		`INSERT INTO schema_migrations (version, name, applied_at, checksum) VALUES (?, ?, ?, ?)`,
		m.Version, m.Name, now.UTC().Format(time.RFC3339), m.Checksum,
	); err != nil {
		return fmt.Errorf("登记迁移版本失败: %w", err)
	}
	// 重建表后做一次完整性检查，不通过就回滚整个版本
	if err := checkForeignKeys(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// checkForeignKeys 在事务内检查外键完整性（PRAGMA foreign_key_check 与 PRAGMA foreign_keys 开关无关）。
func checkForeignKeys(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("外键完整性检查失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		return fmt.Errorf("迁移后存在外键完整性违例，已回滚")
	}
	return rows.Err()
}

// Down 回滚最近 steps 个版本（steps<=0 表示全部）。
//
// 注意：回滚会丢数据。面向用户的正式回退方式是恢复备份文件，不是执行本函数。
func Down(db *sql.DB, steps int) ([]int, error) {
	if err := ensureSchemaTable(db); err != nil {
		return nil, err
	}
	all, err := Load()
	if err != nil {
		return nil, err
	}
	applied, err := appliedVersions(db)
	if err != nil {
		return nil, err
	}

	appliedList := make([]Migration, 0, len(applied))
	for _, m := range all {
		if _, ok := applied[m.Version]; ok {
			appliedList = append(appliedList, m)
		}
	}
	// 逆序回滚
	sort.Slice(appliedList, func(i, j int) bool { return appliedList[i].Version > appliedList[j].Version })

	if steps > 0 && steps < len(appliedList) {
		appliedList = appliedList[:steps]
	}

	var done []int
	for _, m := range appliedList {
		// 与 applyOne 同理：回滚重建表的迁移需要临时关闭外键
		if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
			return done, err
		}
		tx, err := db.Begin()
		if err != nil {
			return done, err
		}
		for _, stmt := range splitStatements(m.DownSQL) {
			if _, err := tx.Exec(stmt); err != nil {
				_ = tx.Rollback()
				return done, fmt.Errorf("回滚 V%04d 失败: %w", m.Version, err)
			}
		}
		if _, err := tx.Exec(`DELETE FROM schema_migrations WHERE version = ?`, m.Version); err != nil {
			_ = tx.Rollback()
			return done, err
		}
		if err := checkForeignKeys(tx); err != nil {
			_ = tx.Rollback()
			_, _ = db.Exec(`PRAGMA foreign_keys = ON`)
			return done, fmt.Errorf("回滚 V%04d 后外键完整性检查失败: %w", m.Version, err)
		}
		if err := tx.Commit(); err != nil {
			_, _ = db.Exec(`PRAGMA foreign_keys = ON`)
			return done, err
		}
		_, _ = db.Exec(`PRAGMA foreign_keys = ON`)
		done = append(done, m.Version)
	}
	return done, nil
}

// Status 返回当前版本与待应用版本。
func Status(db *sql.DB) (current int, appliedCount int, pending []int, err error) {
	if err := ensureSchemaTable(db); err != nil {
		return 0, 0, nil, err
	}
	all, err := Load()
	if err != nil {
		return 0, 0, nil, err
	}
	applied, err := appliedVersions(db)
	if err != nil {
		return 0, 0, nil, err
	}
	for v := range applied {
		if v > current {
			current = v
		}
	}
	for _, m := range all {
		if _, ok := applied[m.Version]; !ok {
			pending = append(pending, m.Version)
		}
	}
	return current, len(applied), pending, nil
}

type appliedRec struct {
	version  int
	name     string
	checksum string
}

func appliedVersions(db *sql.DB) (map[int]appliedRec, error) {
	rows, err := db.Query(`SELECT version, name, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("读取 schema_migrations 失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := map[int]appliedRec{}
	for rows.Next() {
		var r appliedRec
		if err := rows.Scan(&r.version, &r.name, &r.checksum); err != nil {
			return nil, err
		}
		out[r.version] = r
	}
	return out, rows.Err()
}

func ensureSchemaTable(db *sql.DB) error {
	if _, err := db.Exec(createSchemaTable); err != nil {
		return fmt.Errorf("创建 schema_migrations 失败: %w", err)
	}
	return nil
}

// splitStatements 按分号切分 SQL 脚本，跳过空语句与纯注释片段。
//
// 限制：脚本中不得在字符串字面量里出现分号。迁移脚本应避免这种写法，
// 确有需要时改写成 Go 迁移函数。
func splitStatements(script string) []string {
	var out []string
	for _, part := range strings.Split(script, ";") {
		if !hasSQL(part) {
			continue
		}
		out = append(out, strings.TrimSpace(part))
	}
	return out
}

// hasSQL 判断片段里是否有真正的语句（而非仅注释/空白）。
func hasSQL(part string) bool {
	for _, line := range strings.Split(part, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		return true
	}
	return false
}

func backupDatabase(dbPath, backupDir string, preVersion int, now time.Time) error {
	if backupDir == "" {
		backupDir = filepath.Join(filepath.Dir(dbPath), "backup")
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return fmt.Errorf("创建备份目录失败: %w", err)
	}
	stamp := now.UTC().Format("20060102-150405")
	name := fmt.Sprintf("%s-preV%04d.db", stamp, preVersion)
	dst := filepath.Join(backupDir, name)

	src, err := os.Open(dbPath)
	if err != nil {
		return fmt.Errorf("打开数据库文件失败: %w", err)
	}
	defer func() { _ = src.Close() }()

	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("创建备份文件失败: %w", err)
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, src); err != nil {
		return fmt.Errorf("写入备份文件失败: %w", err)
	}
	return out.Sync()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ErrNoMigrations 在 embed 中一个脚本都没有时返回。
var ErrNoMigrations = errors.New("没有可用的迁移脚本")
