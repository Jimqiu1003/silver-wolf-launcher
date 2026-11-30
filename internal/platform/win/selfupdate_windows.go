//go:build windows

// Package win —— 自我替换。
//
// Windows 不允许覆盖正在运行的可执行文件，所以替换必须由**另一个进程**完成。
// 做法：从暂存目录启动新版本的 exe，带上 --apply-update，由它等老进程退出后
// 把文件换掉再拉起。暂存的 exe 不是「正在被运行的那个」，因此可以随意复制。
package win

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// WaitProcessExit 等待指定 PID 退出，最多等 timeout。
//
// 拿不到进程句柄时（进程已经没了）直接返回，不算错误：
// 目标就是「它不在运行了」。
func WaitProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)

	_, _ = windows.WaitForSingleObject(h, uint32(timeout/time.Millisecond))
}

// SwapIn 把 newExe 替换到 target 位置，旧文件保留为 target+".old"。
//
// 任何一步失败都不会让 target 消失：先改名再复制，复制失败还能改回来。
func SwapIn(target, newExe string) error {
	if _, err := os.Stat(newExe); err != nil {
		return fmt.Errorf("暂存的新程序不存在: %w", err)
	}

	old := target + ".old"
	_ = os.Remove(old) // 上一轮的残留

	// 老文件可能还被子进程短暂持有，重试几次
	var renameErr error
	for i := 0; i < 20; i++ {
		renameErr = os.Rename(target, old)
		if renameErr == nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if renameErr != nil {
		return fmt.Errorf("无法把旧程序移开（可能仍在运行）: %w", renameErr)
	}

	if err := copyFile(newExe, target); err != nil {
		// 换不上去就把旧的放回来，别留下一个没有 exe 的目录
		_ = os.Rename(old, target)
		return fmt.Errorf("写入新程序失败，已恢复旧程序: %w", err)
	}
	return nil
}

// Rollback 用 target+".old" 把 target 换回去。
func Rollback(target string) error {
	old := target + ".old"
	if _, err := os.Stat(old); err != nil {
		return fmt.Errorf("没有可回退的旧版本（%s 不存在）", old)
	}
	// 当前版本留一份 .bad，便于事后看是哪一版的问题
	_ = os.Remove(target + ".bad")
	_ = os.Rename(target, target+".bad")

	if err := copyFile(old, target); err != nil {
		_ = os.Rename(target+".bad", target)
		return fmt.Errorf("回退失败，已恢复: %w", err)
	}
	return nil
}

// LaunchDetached 启动一个可执行文件并立刻返回，不等待、不带控制台窗口。
//
// 与 inject_windows.go 里的 Launch 区分：那个负责挂起启动 + 注入，
// 这个只用于「把新版本拉起来」这种一次性动作。
func LaunchDetached(exePath string, args ...string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	// DETACHED_PROCESS：新进程不继承控制台，GUI 场景下不会闪黑框
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

const detachedProcess = 0x00000008

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

// ExePath 返回当前进程的可执行文件完整路径。
func ExePath() (string, error) {
	return os.Executable()
}

// DirOfExe 返回当前可执行文件所在目录。
func DirOfExe() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}
