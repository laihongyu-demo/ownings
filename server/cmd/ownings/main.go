// Command ownings 是财物一体化量化管理系统的服务端入口。
//
// 用法：
//
//	ownings serve                 启动 HTTP 服务（默认 127.0.0.1:8080）
//	ownings migrate status        查看迁移状态
//	ownings migrate up            应用全部待迁移版本
//	ownings migrate down [n]      回滚最近 n 个版本（n 省略则全部）
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/db"
	"github.com/laihongyu-demo/ownings/server/internal/httpapi"
	"github.com/laihongyu-demo/ownings/server/internal/migrate"
	"github.com/laihongyu-demo/ownings/server/internal/store"
	"github.com/laihongyu-demo/ownings/web"
)

func main() {
	log.SetFlags(log.LstdFlags)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "serve":
		if err := cmdServe(os.Args[2:]); err != nil {
			log.Fatalf("启动失败: %v", err)
		}
	case "migrate":
		if err := cmdMigrate(os.Args[2:]); err != nil {
			log.Fatalf("迁移失败: %v", err)
		}
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `ownings —— 财物一体化量化管理系统

用法:
  ownings serve [--addr 127.0.0.1:8080] [--data data]
  ownings migrate status
  ownings migrate up
  ownings migrate down [n]
  ownings help
`)
}

// dataDir 返回数据目录的绝对路径，并保证存在（需求 C1：相对路径）。
func dataDir(flagValue string) (string, error) {
	abs, err := filepath.Abs(flagValue)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", fmt.Errorf("创建数据目录失败: %w", err)
	}
	return abs, nil
}

func cmdMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	data := fs.String("data", "data", "数据目录")
	_ = fs.Parse(args)

	sub := fs.Arg(0)
	if sub == "" {
		return fmt.Errorf("缺少子命令，可选 status / up / down")
	}

	dir, err := dataDir(*data)
	if err != nil {
		return err
	}
	dbPath := filepath.Join(dir, "ownings.db")

	database, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	switch sub {
	case "status":
		current, n, pending, err := migrate.Status(database)
		if err != nil {
			return err
		}
		fmt.Printf("数据库     : %s\n", dbPath)
		fmt.Printf("当前版本   : %s\n", versionLabel(current))
		fmt.Printf("已应用版本 : %d 个\n", n)
		if len(pending) == 0 {
			fmt.Println("待应用版本 : 无")
		} else {
			fmt.Printf("待应用版本 : %v\n", pending)
		}
		return nil

	case "up":
		applied, err := migrate.Up(database, migrate.UpOptions{DBPath: dbPath})
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			fmt.Println("已是最新版本，无需迁移")
		} else {
			fmt.Printf("已应用版本: %v\n", applied)
		}
		return nil

	case "down":
		steps := 0
		if rest := fs.Arg(1); rest != "" {
			if _, err := fmt.Sscanf(rest, "%d", &steps); err != nil {
				return fmt.Errorf("down 的参数应为整数: %w", err)
			}
		}
		fmt.Println("警告：回滚会丢弃数据。正式回退请改用备份文件恢复。")
		rolled, err := migrate.Down(database, steps)
		if err != nil {
			return err
		}
		fmt.Printf("已回滚版本: %v\n", rolled)
		return nil

	default:
		return fmt.Errorf("未知子命令 %q，可选 status / up / down", sub)
	}
}

func versionLabel(v int) string {
	if v == 0 {
		return "空库（未迁移）"
	}
	return fmt.Sprintf("V%04d", v)
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "监听地址，局域网访问用 0.0.0.0:8080")
	data := fs.String("data", "data", "数据目录")
	_ = fs.Parse(args)

	dir, err := dataDir(*data)
	if err != nil {
		return err
	}
	dbPath := filepath.Join(dir, "ownings.db")

	database, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	// 正式启动自动迁移：用户只管双击，不需要懂命令行。
	if _, err := migrate.Up(database, migrate.UpOptions{DBPath: dbPath}); err != nil {
		return fmt.Errorf("自动迁移失败（数据未改动，备份位于 %s）: %w",
			filepath.Join(dir, "backup"), err)
	}

	api := httpapi.New(store.New(database))
	api.Web = web.Handler()
	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("数据目录: %s", dir)
	log.Printf("监听 %s", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
