//go:build windows

package win

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// ErrUpdateBusy 表示另一个更新事务正在进行。
var ErrUpdateBusy = errors.New("已有更新正在进行")

// UpdateLock 是跨进程的更新事务独占锁。
//
// 与 session.Lock 用同样的手法（CreateFile 共享模式 0），理由也一样：
// 进程崩溃时内核自动释放，不会留下需要人工清理的僵尸锁。
//
// 为什么更新需要单独的锁：会话锁保护的是「同时只能跑一场游戏」，
// 而这里保护的是「同时只能有一个进程在替换 exe」。两者含义不同，
// 不能共用同一把——下载/替换不需要占着会话锁。
type UpdateLock struct {
	f   *os.File
	rel bool
}

// AcquireUpdateLock 在 dir 下取更新事务锁。失败返回 ErrUpdateBusy。
func AcquireUpdateLock(dir string) (*UpdateLock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".update.lock")

	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	h, err := windows.CreateFile(
		p,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // 共享模式 0：第二个打开者必然失败
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return nil, ErrUpdateBusy
		}
		return nil, fmt.Errorf("获取更新锁失败: %w", err)
	}

	return &UpdateLock{f: os.NewFile(uintptr(h), path)}, nil
}

// Release 释放锁。可重复调用。
func (l *UpdateLock) Release() {
	if l == nil || l.f == nil || l.rel {
		return
	}
	l.rel = true
	_ = l.f.Close()
}

// InstallFileBusy 报告目标程序是否仍被占用（无法以独占方式打开）。
//
// 用于在替换前确认没有别的进程还持有它。替换自己的 exe 时本进程也在用，
// 所以调用方应当在「即将退出」的语境下使用，或用以判断子进程是否已退出。
func InstallFileBusy(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true // 路径都不对，保守认为占用
	}
	h, err := windows.CreateFile(
		p,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return true
		}
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return false // 文件不在，谈不上被占用
		}
		// 其他错误（权限等）不确定，保守当作占用
		return true
	}
	_ = windows.CloseHandle(h)
	return false
}
