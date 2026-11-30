// Package proc 提供 Windows 进程查询与信号辅助。
package proc

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Info 是一个正在运行的进程。
type Info struct {
	Name string
	Pid  int
}

// FindByName 返回所有映像名（不含 .exe）匹配的进程。
//
// 用 CreateToolhelp32Snapshot 而不是 tasklist：
// 界面每两秒刷新一次状态，而 tasklist 每次调用都会创建一个控制台进程——
// 在 GUI 里就表现为每两秒弹一个黑框。工具帮助快照是纯内存调用，无进程、无窗口。
func FindByName(names ...string) ([]Info, error) {
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[strings.ToLower(strings.TrimSuffix(n, ".exe"))] = true
	}
	if len(want) == 0 {
		return nil, nil
	}

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	var found []Info
	// 必须先 First，只调 Next 会漏掉快照里的第一条。
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		name = strings.TrimSuffix(name, ".exe")
		if name != "" && want[name] {
			found = append(found, Info{Name: name, Pid: int(entry.ProcessID)})
		}
	}
	return found, nil
}

// Alive 判断进程是否仍在运行。
func Alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)

	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}

// ImagePath 返回进程映像的完整路径。
//
// 用于确认「正在跑的那个进程到底是哪一个文件」——只看进程名无法区分
// March7thHoney-4.6 和 March7thHoney-4.7.0，而静默复用错版本正是要避免的事故。
//
// 权限：PROCESS_QUERY_LIMITED_INFORMATION 对同用户进程通常可用；
// 目标是更高完整性级别的进程时可能被拒，调用方必须处理错误而不是当作空路径。
func ImagePath(pid int) (string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:size]), nil
}
