package main

// 自更新的替换分支。
//
// 本进程由旧版本拉起，运行在**暂存目录**里，所以它可以随意复制自己，
// 而目标位置的那份 exe 此时还没退出。流程：
//
//	等父进程退出（超时即中止） → 事务化替换 → 拉起新版本 → 退出
//
// 这里是唯一执行危险文件操作的地方，因此所有失败都必须显式处理并写日志：
// 这个分支通常是 GUI 子系统，没有控制台，写不到日志就等于什么也没说。

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"silver-wolf-launcher/internal/platform/win"
)

func runApplyUpdate(args []string) {
	finish := updateLog("apply")
	defer finish()

	if len(args) < 3 {
		log.Fatal("用法: --apply-update <newExe> <targetExe> <parentPID>")
	}
	newExe, target, pidStr := args[0], args[1], args[2]
	pid, _ := strconv.Atoi(pidStr)

	// 超时必须中止：旧版丢弃了这个结果，之后照常替换一个仍被占用的文件
	if err := win.WaitProcessExit(pid, 60*time.Second); err != nil {
		log.Fatalf("替换中止: %v", err)
	}

	from := versionFromRecord(target)
	if err := win.ApplySwap(target, newExe, from, filepath.Base(filepath.Dir(newExe))); err != nil {
		log.Fatalf("替换失败: %v", err)
	}
	fmt.Printf("已替换 %s\n", target)

	if err := win.LaunchDetached(target); err != nil {
		// 换好了却起不来：记录仍在 pending-health，下次启动会据此判断
		log.Fatalf("新版本已就位但启动失败: %v", err)
	}
}

func runRollback(args []string) {
	finish := updateLog("rollback")
	defer finish()

	if len(args) < 2 {
		log.Fatal("用法: --rollback <targetExe> <parentPID>")
	}
	target, pidStr := args[0], args[1]
	pid, _ := strconv.Atoi(pidStr)

	if err := win.WaitProcessExit(pid, 60*time.Second); err != nil {
		log.Fatalf("回退中止: %v", err)
	}

	if err := win.RollbackTo(target); err != nil {
		log.Fatalf("回退失败: %v", err)
	}
	fmt.Printf("已回退 %s\n", target)

	if err := win.LaunchDetached(target); err != nil {
		log.Fatalf("回退后启动失败: %v", err)
	}
}

// versionFromRecord 从更新记录里取「当前版本」，用于记录在案。
func versionFromRecord(target string) string {
	tx, ok, err := win.ReadTx(filepath.Dir(target))
	if err != nil || !ok {
		return ""
	}
	return tx.FromVersion
}

// updateLog 把日志同时写到文件。
//
// 替换分支通常是 GUI 子系统（没有控制台），出错时如果只写 stderr，
// 用户什么也看不到——而这里恰恰是最需要看到原因的地方。
func updateLog(kind string) func() {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, "SilverWolfLauncher", kind+".log")
	_ = os.MkdirAll(filepath.Dir(path), 0o700)

	f, ferr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if ferr == nil {
		log.SetOutput(f)
	}
	return func() {
		if f != nil {
			_ = f.Sync()
			_ = f.Close()
		}
	}
}
