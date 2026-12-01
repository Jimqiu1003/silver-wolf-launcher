package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"silver-wolf-launcher/internal/store"
)

// cmdDB 是数据库相关命令：路径、导出、导入、备份、完整性检查。
//
// 这些命令是"人能介入"的通道。ADR-008 把权威数据搬进 SQLite 之后，
// 必须提供不依赖图形界面的查看与抢救手段，否则数据库出问题时用户无路可走。
func cmdDB(args []string) error {
	if len(args) == 0 {
		path, err := store.DefaultPath()
		if err != nil {
			return err
		}
		fmt.Printf("数据库路径  %s\n", path)
		if st, err := os.Stat(path); err == nil {
			fmt.Printf("文件大小    %.2f MB\n", float64(st.Size())/(1024*1024))
			fmt.Printf("最后修改    %s\n", st.ModTime().Format(time.RFC3339))
		} else {
			fmt.Printf("状态        尚未创建（首次启动时创建）\n")
		}
		fmt.Println()
		fmt.Println("子命令：db export <文件> | db import <文件> | db backup [文件] | db check")
		return nil
	}

	switch args[0] {
	case "export":
		if len(args) < 2 {
			return fmt.Errorf("用法: db export <文件路径>")
		}
		repo, err := store.OpenDefault()
		if err != nil {
			return err
		}
		if err := store.WriteExport(repo, args[1]); err != nil {
			return err
		}
		fmt.Printf("已导出到 %s\n", args[1])
		return nil

	case "import":
		if len(args) < 2 {
			return fmt.Errorf("用法: db import <文件路径>")
		}
		data, err := os.ReadFile(args[1])
		if err != nil {
			return fmt.Errorf("读取导入文件失败: %w", err)
		}
		repo, err := store.OpenDefault()
		if err != nil {
			return err
		}
		rep, err := store.ImportJSON(repo, data)
		if err != nil {
			return err
		}
		fmt.Printf("已导入：游戏 %d、安装 %d、组件 %d、设置 %d\n",
			rep.Games, rep.Installs, rep.Components, rep.Settings)
		if len(rep.TrustRequired) > 0 {
			fmt.Println("\n以下路径需要重新授权（路径信任不随导入迁移）：")
			for _, p := range rep.TrustRequired {
				fmt.Printf("  %s\n", p)
			}
		}
		return nil

	case "backup":
		repo, err := store.OpenDefault()
		if err != nil {
			return err
		}
		dest := ""
		if len(args) >= 2 {
			dest = args[1]
		} else {
			dir, err := store.DefaultDir()
			if err != nil {
				return err
			}
			stamp := time.Now().Format("20060102-150405")
			dest = filepath.Join(dir, "backups", "launcher-"+stamp+".db")
		}
		if err := store.Backup(repo, dest); err != nil {
			return err
		}
		fmt.Printf("已备份到 %s\n", dest)
		return nil

	case "check":
		repo, err := store.OpenDefault()
		if err != nil {
			return err
		}
		if err := store.QuickCheck(repo.DB()); err != nil {
			return err
		}
		fmt.Println("quick_check 通过")
		if err := store.IntegrityCheck(repo.DB()); err != nil {
			return err
		}
		fmt.Println("integrity_check 通过")
		v, err := store.SchemaVersion(repo.DB())
		if err != nil {
			return err
		}
		fmt.Printf("schema 版本 %d\n", v)
		return nil

	default:
		return fmt.Errorf("未知 db 子命令: %s", args[0])
	}
}
