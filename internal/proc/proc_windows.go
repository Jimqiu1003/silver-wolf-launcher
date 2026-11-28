// Package proc 提供 Windows 进程查询与信号辅助。
package proc

import (
	"encoding/csv"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

// Info 是一个正在运行的进程。
type Info struct {
	Name string
	Pid  int
}

// FindByName 返回所有映像名（不含 .exe）匹配的进程。
// 用 tasklist 的 CSV 输出，避免本地化表头解析问题。
func FindByName(names ...string) ([]Info, error) {
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[strings.ToLower(n)] = true
	}

	out, err := exec.Command("tasklist", "/FO", "CSV", "/NH").Output()
	if err != nil {
		return nil, fmt.Errorf("调用 tasklist 失败: %w", err)
	}

	reader := csv.NewReader(strings.NewReader(string(out)))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("解析 tasklist 输出失败: %w", err)
	}

	var found []Info
	for _, rec := range records {
		if len(rec) < 2 {
			continue
		}
		name := strings.TrimSuffix(strings.ToLower(rec[0]), ".exe")
		if !want[name] {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(rec[1]))
		if err != nil {
			continue
		}
		found = append(found, Info{Name: name, Pid: pid})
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
