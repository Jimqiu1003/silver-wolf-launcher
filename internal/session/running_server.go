//go:build windows

package session

import (
	"errors"
	"fmt"
	"os"
	"silver-wolf-launcher/internal/proc"
)

// RunningServer 返回正在运行的服务端进程及其可执行文件完整路径。
//
// 只返回进程名无法区分 March7thHoney-4.6 与 -4.7.0，而「静默复用错版本的服务端」
// 正是 R2 要杜绝的事故。因此这里一定要把 exe 路径带出来，由调用方比对目录。
//
// 三种返回：
//   - ok=false            没有在跑
//   - ok=true, exe=""     在跑但读不到路径（权限不足），调用方必须拒绝而不是放行
//   - ok=true, exe=path   身份确定
func RunningServer() (pid int, exe string, ok bool) {
	return runningServerIn(
		func() ([]proc.Info, error) { return proc.FindByName("March7thHoney") },
		proc.ImagePath,
		proc.Alive,
	)
}

// RunningServerFrom 复用同一轮状态刷新已经读取的进程表。操作前仍重新检查。
func RunningServerFrom(snapshot []proc.Info) (int, string, bool) {
	return runningServerIn(func() ([]proc.Info, error) {
		var servers []proc.Info
		for _, p := range snapshot {
			if p.Name == "march7thhoney" {
				servers = append(servers, p)
			}
		}
		return servers, nil
	}, proc.ImagePath, proc.Alive)
}

// runningServerIn 是 RunningServer 的可注入版本。
//
// 这里必须再确认一次 alive：进程表快照只能证明「快照那一刻它还在」，
// 抓到正要退出的进程很常见（用户自己关掉服务端就是这种时序）。若把陈旧的
// 结果当成 running，界面会亮着一个注定失败的「停止服务端」按钮，
// 用户点下去只会得到错误。
func runningServerIn(
	listFn func() ([]proc.Info, error),
	imagePath func(int) (string, error),
	alive func(int) bool,
) (int, string, bool) {
	p, _, err := findServerIn(listFn, imagePath)
	if err != nil || p == nil {
		// 身份不明时按「没找到」返回，让上层走「自己去启动」的路径。
		// 上层若需要区分，用 FindServer。
		return 0, "", false
	}
	if !alive(p.Pid) {
		return 0, "", false
	}
	return p.Pid, p.Path, true
}

// ServerProc 是一个已确认身份的服务端进程。
type ServerProc struct {
	Pid  int
	Path string
}

// ErrAmbiguousServer 表示本机有多个同名服务端进程，无法确定该信任哪一个。
var ErrAmbiguousServer = errors.New("本机有多个同名服务端进程，无法确定使用哪一个")

// FindServer 定位正在运行的服务端。
//
// 三条规则（R6-08）：
//   - 没有 → (nil, false, nil)
//   - 恰好一个且能读到完整路径 → (proc, true, nil)
//   - 多个、或某个进程读不到路径 → 返回错误，调用方必须拒绝危险操作
//
// 「多个同名进程」不是罕见情形：用户可能同时开着 4.6 与 4.7.0 两个版本。
// 随便挑第一个去信任，等于把版本闸门交给进程枚举顺序。
func FindServer() (*ServerProc, bool, error) {
	return findServerIn(
		func() ([]proc.Info, error) { return proc.FindByName("March7thHoney") },
		proc.ImagePath,
	)
}

// findServerIn 是 FindServer 的可注入版本，便于用假数据覆盖三条规则。
func findServerIn(listFn func() ([]proc.Info, error), imagePath func(int) (string, error)) (*ServerProc, bool, error) {
	list, err := listFn()
	if err != nil {
		return nil, false, fmt.Errorf("枚举服务端进程失败: %w", err)
	}
	if len(list) == 0 {
		return nil, false, nil
	}
	if len(list) > 1 {
		return nil, true, fmt.Errorf("%w（发现 %d 个）", ErrAmbiguousServer, len(list))
	}

	p := list[0]
	path, err := imagePath(p.Pid)
	if err != nil {
		return nil, true, fmt.Errorf("无法读取服务端 PID %d 的完整路径: %w", p.Pid, err)
	}
	if path == "" {
		return nil, true, fmt.Errorf("服务端 PID %d 的路径为空", p.Pid)
	}
	return &ServerProc{Pid: p.Pid, Path: path}, true, nil
}

// Active 返回当前活跃会话：状态文件存在**且**其中记录的进程还活着。
//
// 界面与 CLI 必须用同一套判断。只信文件不行——会话进程被强杀会留下陈旧状态，
// 那会把两边都锁死在「有会话」。陈旧状态在这里顺手清掉。
func Active() (Status, bool) {
	st, state, _ := Probe()
	return st, state == StateActive
}

// State 是三态的会话结论。
//
// 为什么要三态而不是 bool：读取失败不能等同于「没有会话」。
// 把错误折叠成 false 会让「状态文件读不出来」变成「可以安全替换程序」，
// 这正是 R6-07 要求分开 idle / active / unknown 的原因。
type State string

const (
	StateIdle    State = "idle"
	StateActive  State = "active"
	StateUnknown State = "unknown"
)

// Probe 判断当前会话状态，保留错误信息。
func Probe() (Status, State, error) {
	st, ok, err := ReadStatus()
	if err != nil {
		// 状态文件存在但读不出来（损坏、权限、IO 错误）→ 未知
		if os.IsNotExist(err) {
			return Status{}, StateIdle, nil
		}
		return Status{}, StateUnknown, err
	}
	if !ok {
		return Status{}, StateIdle, nil
	}
	if st.PID <= 0 {
		return st, StateUnknown, fmt.Errorf("会话状态里的 PID 非法：%d", st.PID)
	}
	// 注意：**不能**把「PID 等于自己」当成空闲。
	// CLI 的 start 是同进程运行会话的，那时会话 PID 就是自己。
	// GUI 写的占位状态带的是子进程 PID，不会落到这个分支。
	if !proc.Alive(st.PID) {
		// 进程已不在：陈旧状态，可以清掉
		_ = ClearStatus()
		return st, StateIdle, nil
	}
	return st, StateActive, nil
}
