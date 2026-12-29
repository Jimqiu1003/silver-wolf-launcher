package hsr

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
)

// StopMode 说明进程**实际**是怎么被停掉的。
//
// 必须如实反映实际走通的那一级：三者的代价差一个数量级，而调用方要把
// 「用了哪种方式 + 有什么代价」原样讲给用户听。把强杀报成优雅退出，
// 等于让用户以为存档没事。
type StopMode string

const (
	// StopModeGraceful 服务端收到 CTRL_BREAK，走了自己的退出流程。
	StopModeGraceful StopMode = "graceful"
	// StopModeWindow 服务端主窗口收到 WM_CLOSE，走正常关闭流程。
	StopModeWindow StopMode = "window"
	// StopModeForced TerminateProcess 强杀，跳过服务端的保存与清理。
	StopModeForced StopMode = "forced"
)

// ForcedDataLossWindow 是强杀的代价上限。
//
// March7thHoney 每 5 分钟自动保存一次数据库（服务端日志里周期性的
// 「[Database] 已保存数据库」），所以强杀最多丢掉最近一个保存周期内的进度。
// 这个数字必须出现在给用户看的文字里：只说「已强制结束」是在隐瞒代价。
const ForcedDataLossWindow = 5 * time.Minute

// String 让 StopMode 能直接进日志与占位文案。
func (m StopMode) String() string { return string(m) }

// Describe 返回可以直接展示给用户的一句话：用了哪一级，以及对应的代价。
//
// 界面与 CLI 都从这里取文案，避免两边对「强制结束」的代价各说一套。
func (m StopMode) Describe() string {
	switch m {
	case StopModeGraceful:
		return "已优雅停止：服务端收到 CTRL_BREAK，走完了自己的退出流程"
	case StopModeWindow:
		return "已请求服务端窗口关闭（WM_CLOSE），服务端按正常流程退出"
	case StopModeForced:
		return fmt.Sprintf(
			"已强制结束服务端：March7thHoney 每 %d 分钟自动保存一次数据库，最近的进度（最多 %d 分钟）可能丢失",
			int(ForcedDataLossWindow.Minutes()), int(ForcedDataLossWindow.Minutes()))
	}
	return "服务端已停止（未识别的停止方式：" + string(m) + "）"
}

// StopGraceful 停止服务端进程，按代价从小到大依次降级，返回实际用到的那一级。
//
// 三级降级：
//  1. CTRL_BREAK —— 最干净。服务端自己收尾、落库、走 ProcessExit。
//  2. WM_CLOSE   —— 只对「有可见顶层窗口」的目标有效，仍是请求而非强杀。
//  3. TerminateProcess —— 最后手段。代价写进返回值：最多丢最近 5 分钟的进度。
//
// 为什么不再只发一次 CTRL_BREAK 就报错：SilverWolf.exe 是 -H=windowsgui 构建，
// 自己没有控制台，而 GenerateConsoleCtrlEvent 只对调用者所在控制台上的进程组
// 有效，所以旧实现必然拿到「The handle is invalid」，停止动作根本没有发生。
//
// pid 非法或进程已不在时立刻返回错误：既不 panic，也不假装成功。
func StopGraceful(pid int, timeout time.Duration) (StopMode, error) {
	return stop(pid, timeout, true)
}

// StopNonDestructive 只请求正常退出。用于服务端自检，不允许强制终止。
func StopNonDestructive(pid int, timeout time.Duration) (StopMode, error) {
	return stop(pid, timeout, false)
}

func stop(pid int, timeout time.Duration, allowForce bool) (StopMode, error) {
	if pid <= 0 {
		return "", fmt.Errorf("PID 非法：%d", pid)
	}
	if timeout < 0 {
		timeout = 0
	}
	if !proc.Alive(pid) {
		return "", fmt.Errorf("PID %d 不存在或已经退出，没有可停止的进程", pid)
	}

	// 附着到目标控制台后，发出去的 CTRL_BREAK 有可能连我们自己一起打到（见
	// sendCtrlBreak 注释）。所以这里不做任何"保护自己"的花招，而是从根上就不
	// 广播：只对目标自己的进程组发。SetConsoleCtrlHandler 与 signal.Notify
	// 两条路都实测拦不住 Go runtime 的默认退出，不能指望它们兜底。
	deadline := time.Now().Add(timeout)
	remaining := func() time.Duration {
		if d := time.Until(deadline); d > 0 {
			return d
		}
		return 0
	}

	// 第 1 级：CTRL_BREAK。发不出去、或目标不响应，都不是终点。
	ctrlBreakErr := sendCtrlBreak(pid)
	if ctrlBreakErr == nil && waitExit(pid, settle(remaining())) {
		return StopModeGraceful, nil
	}

	// 第 2 级：WM_CLOSE。只请求，不退就继续降级。
	if _, err := win.CloseMainWindow(uint32(pid)); err == nil && waitExit(pid, settle(remaining())) {
		return StopModeWindow, nil
	}

	if !allowForce {
		if !proc.Alive(pid) {
			return StopModeWindow, nil
		}
		return "", fmt.Errorf("PID %d 未正常退出，已保留进程，请在服务端页检查", pid)
	}
	// 第 3 级：强杀。到这里已经没有更轻的手段了。
	if err := terminate(pid); err != nil {
		return "", fmt.Errorf("停止服务端 PID %d 失败：%w（CTRL_BREAK 也未成功：%v）", pid, err, ctrlBreakErr)
	}
	if waitExit(pid, remaining()) {
		return StopModeForced, nil
	}
	return StopModeForced, fmt.Errorf("已向 PID %d 发送强制结束信号，但 %s 内仍未退出", pid, timeout)
}

const ctrlBreakEvent = 1

var (
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole            = kernel32.NewProc("AttachConsole")
	procFreeConsole              = kernel32.NewProc("FreeConsole")
	procGenerateConsoleCtrlEvent = kernel32.NewProc("GenerateConsoleCtrlEvent")
	procGetConsoleProcessList    = kernel32.NewProc("GetConsoleProcessList")
)

// sendCtrlBreak 请求目标进程自己正常退出。
//
// 两个坑，都是实测出来的（2026-12-01，Windows 11，windowsgui 父进程）：
//
//  1. GenerateConsoleCtrlEvent 只对**调用者当前控制台**上的进程组有效，所以要先
//     AttachConsole 到目标自己的控制台。SilverWolf.exe 是 GUI 子系统、自己没有
//     控制台，这正是旧实现必然拿到 "The handle is invalid"、停止动作完全没发生的
//     原因。AttachConsole 还有就绪竞态：CreateProcess 刚返回时目标的控制台可能
//     还没建立，必须短重试，否则立刻停止会误判成"没有控制台"。
//
//  2. 第二个参数是**进程组 ID**，不是进程 ID，而且**绝不能传 0**。传 0 表示
//     "当前控制台上的所有进程组"，会连同刚附着上去的启动器自己一起打断；而 Go
//     runtime 收到 CTRL_BREAK 的默认处理是直接退出进程，SetConsoleCtrlHandler
//     与 signal.Notify(os.Interrupt) 两种保护实测都拦不住——启动器会当场消失，
//     比停不掉更糟。服务端由 Start 用 CREATE_NEW_PROCESS_GROUP 启动，它就是自己
//     进程组的组长，组 ID 等于它的 PID，所以传 pid 既精确又不会误伤自己。
func sendCtrlBreak(pid int) error {
	if attachConsole(pid) {
		defer procFreeConsole.Call()
	}

	r, _, callErr := procGenerateConsoleCtrlEvent.Call(uintptr(ctrlBreakEvent), uintptr(pid))
	if r == 0 {
		return fmt.Errorf("PID %d 发送 CTRL_BREAK 失败（可能没有控制台或不在同一控制台）: %w", pid, callErr)
	}
	return nil
}

// attachConsole 附着到目标进程的控制台，等待一小段时间处理就绪竞态。
//
// 返回 false 时可能有两种原因，都往下走降级：
//   - 本进程已经挂在某个控制台上（CLI 模式）：AttachConsole 会一律被拒，
//     但这种情况根本不需要附着——目标与本进程共享同一个控制台，
//     直接按进程组 ID 发即可；
//   - 目标没有控制台（GUI 程序或已 detach）：无处可附着。
func attachConsole(pid int) bool {
	if consoleProcessCount() > 0 {
		return false
	}
	for i := 0; i < 10; i++ {
		if r, _, _ := procAttachConsole.Call(uintptr(pid)); r != 0 {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// consoleProcessCount 返回本进程所在控制台上的进程数，0 表示没有控制台。
func consoleProcessCount() int {
	var pids [8]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), 8)
	return int(n)
}

// terminate 强杀进程。
//
// 打开失败最常见的原因是对更高完整性级别的进程没有权限（需要管理员），
// 错误原样带上，不要折叠成「未知错误」。
func terminate(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("打开进程失败（拒绝访问通常意味着需要管理员权限）: %w", err)
	}
	defer windows.CloseHandle(h)

	if err := windows.TerminateProcess(h, 1); err != nil {
		return fmt.Errorf("终止进程失败: %w", err)
	}
	return nil
}

// settleCap 是第 1、2 级各自最多等的时长。
//
// 为什么要有上限：CTRL_BREAK 与 WM_CLOSE 都是"请求"，正常几秒内就有结果；
// 不设上限的话，一个根本收不到信号的进程会把整个预算耗在第 1 级，
// 用户点完按钮干等 20 秒才看到"已强制结束"。3 秒既够服务端走完退出流程，
// 又保证降级够快。
const settleCap = 3 * time.Second

// settle 计算当前这一级愿意等待的时长：不超总预算，也不超 settleCap。
func settle(remaining time.Duration) time.Duration {
	if remaining < settleCap {
		return remaining
	}
	return settleCap
}

// waitExit 轮询等待 pid 退出，最多等 timeout。
//
// 用轮询而不是 WaitForSingleObject：调用方拿到的可能不是自己的子进程句柄
// （服务端常常是上一个实例启动的），而我们要回答的问题只是「它还在不在」。
func waitExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !proc.Alive(pid) {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}
