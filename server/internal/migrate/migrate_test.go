package migrate_test

import (
	"database/sql"
	"testing"

	"github.com/laihongyu-demo/ownings/server/internal/db"
	"github.com/laihongyu-demo/ownings/server/internal/migrate"
)

func newDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestLoad_AllScriptsPaired(t *testing.T) {
	all, err := migrate.Load()
	if err != nil {
		t.Fatalf("加载迁移脚本失败: %v", err)
	}
	if len(all) == 0 {
		t.Fatal("没有找到任何迁移脚本")
	}
	for _, m := range all {
		if m.Version <= 0 {
			t.Errorf("版本号非法: %d", m.Version)
		}
		if m.Checksum == "" {
			t.Errorf("V%04d 缺少 checksum", m.Version)
		}
		if m.DownSQL == "" {
			t.Errorf("V%04d 缺少 down 脚本", m.Version)
		}
	}
}

func TestUp_CreatesSchemaAndRecordsVersions(t *testing.T) {
	d := newDB(t)

	applied, err := migrate.Up(d, migrate.UpOptions{})
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if len(applied) == 0 {
		t.Fatal("期望有版本被应用，实际为 0")
	}

	// M1 设计的核心表应当存在
	for _, table := range []string{"account", "balance_adjust_log", "transaction", "import_file"} {
		var name string
		err := d.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		if err != nil {
			t.Errorf("表 %s 不存在: %v", table, err)
		}
	}

	current, count, pending, err := migrate.Status(d)
	if err != nil {
		t.Fatalf("查询状态失败: %v", err)
	}
	if current != applied[len(applied)-1] {
		t.Errorf("当前版本 = %d，期望 %d", current, applied[len(applied)-1])
	}
	if count != len(applied) {
		t.Errorf("已应用版本数 = %d，期望 %d", count, len(applied))
	}
	if len(pending) != 0 {
		t.Errorf("待应用版本应为空，实际 %v", pending)
	}
}

func TestUp_Idempotent(t *testing.T) {
	d := newDB(t)
	if _, err := migrate.Up(d, migrate.UpOptions{}); err != nil {
		t.Fatalf("首次迁移失败: %v", err)
	}
	again, err := migrate.Up(d, migrate.UpOptions{})
	if err != nil {
		t.Fatalf("重复迁移不应报错: %v", err)
	}
	if len(again) != 0 {
		t.Errorf("重复迁移不应再应用版本，实际 %v", again)
	}
}

func TestDown_RestoresEmptyStructure(t *testing.T) {
	d := newDB(t)
	if _, err := migrate.Up(d, migrate.UpOptions{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	rolled, err := migrate.Down(d, 0)
	if err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	if len(rolled) == 0 {
		t.Fatal("期望有版本被回滚")
	}

	// 业务表应已删除
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='account'`).Scan(&n); err != nil {
		t.Fatalf("查询 sqlite_master 失败: %v", err)
	}
	if n != 0 {
		t.Error("回滚后 account 表仍存在")
	}

	current, count, pending, err := migrate.Status(d)
	if err != nil {
		t.Fatalf("查询状态失败: %v", err)
	}
	if current != 0 || count != 0 {
		t.Errorf("回滚后应为空库，实际 current=%d count=%d", current, count)
	}
	if len(pending) == 0 {
		t.Error("回滚后应存在待应用版本")
	}
}

func TestUpDownRoundTrip(t *testing.T) {
	// 对应 CI 里的 roundtrip 校验：up → down → up 应当稳定
	d := newDB(t)
	first, err := migrate.Up(d, migrate.UpOptions{})
	if err != nil {
		t.Fatalf("首次 up 失败: %v", err)
	}
	if _, err := migrate.Down(d, 0); err != nil {
		t.Fatalf("down 失败: %v", err)
	}
	second, err := migrate.Up(d, migrate.UpOptions{})
	if err != nil {
		t.Fatalf("二次 up 失败: %v", err)
	}
	if len(first) != len(second) {
		t.Errorf("往返后应用版本数不一致: %d vs %d", len(first), len(second))
	}
}

func TestSplitStatements_IgnoresCommentsOnly(t *testing.T) {
	// 通过公开行为间接验证：只有注释的脚本不应报错
	d := newDB(t)
	if _, err := migrate.Up(d, migrate.UpOptions{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}
