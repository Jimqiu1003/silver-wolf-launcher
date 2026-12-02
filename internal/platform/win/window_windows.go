package win

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 窗口关闭：请求而不是强杀。
//
// 为什么必须这样：Unity 游戏（星穹铁道）只有在**正常退出流程**里才把存档
// 落盘。TerminateProcess 打断的是这一步，留下的是"只写一半"的存档——比不退出
// 更糟。所以这里只发 WM_CLOSE 表达"请退出"，退不退、什么时候退由游戏自己决定，
// 调用方必须等待并处理超时。
//
// 之前的 StopServer 只会回一句"游戏正在运行，请先从游戏内正常退出"，
// 等于把这件事完全推给用户；用户在界面里点"停止服务端"时期望的是
// "把这次私服会话安全收掉"，而不是被要求自己去关游戏。

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
)

// wmClose 是标准关闭消息（WM_CLOSE）。
const wmClose = 0x0010

// CloseMainWindow 给属于 pid 的所有可见顶层窗口发送 WM_CLOSE。
//
// 返回成功投递的窗口数。找不到窗口时返回错误——那通常意味着进程刚退出，
// 或者它没有可见主窗口（后台进程），此时调用方应回退到"等它自己退出"。
func CloseMainWindow(pid uint32) (int, error) {
	if pid == 0 {
		return 0, fmt.Errorf("PID 为 0，无法定位窗口")
	}

	closed := 0
	cb := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var wpid uint32
		if _, _, err := procGetWindowThreadProcessID.Call(
			hwnd, uintptr(unsafe.Pointer(&wpid)),
		); err != nil && wpid == 0 {
			return 1 // 继续枚举
		}
		if wpid != pid {
			return 1
		}
		// 只关可见窗口：隐藏窗口（托盘辅助、消息窗）发 WM_CLOSE 会挂住。
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		if r, _, _ := procPostMessageW.Call(hwnd, wmClose, 0, 0); r != 0 {
			closed++
		}
		return 1 // 继续枚举，一个进程可能有多个顶层窗口
	})

	ret, _, callErr := procEnumWindows.Call(cb, 0)
	if ret == 0 && closed == 0 {
		return 0, fmt.Errorf("枚举窗口失败: %v", callErr)
	}
	if closed == 0 {
		return 0, fmt.Errorf("PID %d 没有可关闭的可见窗口（可能已退出，或是无界面的后台进程）", pid)
	}
	return closed, nil
}
