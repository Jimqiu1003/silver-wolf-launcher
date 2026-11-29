//go:build windows

package win

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// IsElevated 报告当前进程是否以管理员权限运行。
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// ErrAlreadyElevated 表示重提权没有意义（已经提过）。
var ErrAlreadyElevated = errors.New("已是管理员权限")

// RelaunchElevated 用 runas 动词重新拉起本程序的当前可执行文件，
// 命令行参数原样传递。调用方在成功后应立即退出，把工作交给提权进程。
//
// 为什么需要：国服 StarRail.exe 的清单要求管理员，未提权时 CreateProcess
// 会返回 ERROR_ELEVATION_REQUIRED(740)。与其先起一半东西再失败回滚，
// 不如在动手之前就判断并整体接手。
func RelaunchElevated() error {
	if IsElevated() {
		return ErrAlreadyElevated
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	args := os.Args[1:]
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		quoted = append(quoted, windows.EscapeArg(a))
	}
	cwd, _ := os.Getwd()

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(self)
	params, _ := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	dir, _ := windows.UTF16PtrFromString(cwd)

	return windows.ShellExecute(0, verb, file, params, dir, windows.SW_SHOWNORMAL)
}
