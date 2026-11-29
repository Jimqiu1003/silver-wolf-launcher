//go:build windows

package win

import (
	"os"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 读真实 exe 的版本资源。用系统自带的 notepad.exe：它一定存在且带版本信息。
func TestFileProductVersion(t *testing.T) {
	path := `C:\Windows\System32\notepad.exe`
	if _, err := os.Stat(path); err != nil {
		t.Skip("系统没有 notepad.exe")
	}

	v := FileProductVersion(path)
	if v == "" {
		t.Fatal("notepad.exe 应能读出 ProductVersion")
	}
	// 版本号至少形如 10.0.22621.1234
	if !strings.Contains(v, ".") {
		t.Fatalf("版本号格式可疑: %q", v)
	}
}

func TestFileProductVersionMissing(t *testing.T) {
	if v := FileProductVersion(`C:\definitely\missing\file.exe`); v != "" {
		t.Fatalf("不存在的文件应返回空串, got %q", v)
	}
}

// 关键回归：这个函数绝不能 spawn 进程。
// 它被界面每两秒调用一次，一旦内部走 exec，就是每两秒弹一个控制台窗口。
func TestFileProductVersionSpawnsNothing(t *testing.T) {
	before := consoleHelpers(t)

	for i := 0; i < 50; i++ {
		FileProductVersion(`C:\Windows\System32\notepad.exe`)
	}

	after := consoleHelpers(t)
	if after > before {
		t.Fatalf("调用期间出现了新的 conhost/tasklist/powershell 进程: %d -> %d", before, after)
	}
}

// consoleHelpers 数一遍会带出控制台窗口的那类进程。
func consoleHelpers(t *testing.T) int {
	t.Helper()
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Skip("无法枚举进程:", err)
	}
	defer windows.CloseHandle(snap)

	noisy := map[string]bool{"conhost": true, "tasklist": true, "powershell": true, "wmic": true}
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	count := 0
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := strings.ToLower(strings.TrimSuffix(windows.UTF16ToString(entry.ExeFile[:]), ".exe"))
		if noisy[name] {
			count++
		}
	}
	return count
}
