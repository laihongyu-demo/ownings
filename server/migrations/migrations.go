// Package migrations 内嵌数据库迁移脚本，随二进制一起分发。
//
// 用 embed 而不是读磁盘目录，是为了满足「单 exe 自带全部迁移」——
// 用户升级时只需要替换 exe，不需要同步拷贝一堆 .sql 文件。
package migrations

import "embed"

// FS 持有全部迁移脚本。文件名规范见 docs/design/m1/03-数据库迁移设计初稿.md 第 3 节：
//
//	V0001__init_m1.up.sql
//	V0001__init_m1.down.sql
//
//go:embed *.sql
var FS embed.FS
