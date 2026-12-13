// Package db 负责打开 SQLite 连接并统一设置 PRAGMA。
package db

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

// Open 打开数据库并应用统一 PRAGMA。
//
// path 传 ":memory:" 时得到内存库（测试用）。
func Open(path string) (*sql.DB, error) {
	dsn := path
	if !strings.HasPrefix(path, "file:") {
		dsn = "file:" + path
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	// foreign_keys 必须显式打开：SQLite 默认不强制外键。
	dsn += sep + "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"

	if path != ":memory:" {
		// 内存库不支持 WAL，文件库才设置。
		dsn += "&_pragma=journal_mode(WAL)"
	}

	database, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	database.SetMaxOpenConns(1) // SQLite 单写者，多连接只会带来锁竞争
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	return database, nil
}
