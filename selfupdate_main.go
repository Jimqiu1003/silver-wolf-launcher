package main

// 自更新的替换分支。
//
// 本进程是由旧版本拉起的「新版本」，所以它可以随意复制自己，
// 而目标位置的那份 exe 此时还没退出。流程：
//
//	等父进程退出 → 旧文件改名 .old → 新文件复制到位 → 拉起新版本 → 退出
//
// 单独一个文件是因为这段代码只在更新时运行，和界面没关系。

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
	fail := updateLog("apply")
	defer fail()

	if len(args) < 3 {
		log.Fatal("用法: --apply-update <newExe> <targetExe> <parentPID>")
	}
	newExe, target, pidStr := args[0], args[1], args[2]
	pid, _ := strconv.Atoi(pidStr)

	// 父进程退出后文件才可替换；最多等 60 秒
	win.WaitProcessExit(pid, 60*time.Second)

	if err := win.SwapIn(target, newExe); err != nil {
		log.Fatalf("替换失败: %v", err)
	}
	fmt.Printf("已替换为 %s\n", newExe)

	if err := win.LaunchDetached(target); err != nil {
		// 换成功了但拉不起来，这比不换更糟，明确记下来
		log.Fatalf("新版本已就位但启动失败: %v", err)
	}
}

func runRollback(args []string) {
	fail := updateLog("rollback")
	defer fail()

	if len(args) < 2 {
		log.Fatal("用法: --rollback <targetExe> <parentPID>")
	}
	target, pidStr := args[0], args[1]
	pid, _ := strconv.Atoi(pidStr)

	win.WaitProcessExit(pid, 60*time.Second)

	if err := win.Rollback(target); err != nil {
		log.Fatalf("回退失败: %v", err)
	}
	fmt.Printf("已回退 %s\n", target)

	if err := win.LaunchDetached(target); err != nil {
		log.Fatalf("回退后启动失败: %v", err)
	}
}

// updateLog 把日志同时写到文件和 stderr。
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
