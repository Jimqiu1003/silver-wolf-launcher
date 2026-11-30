//go:build windows

package session

import (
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
	list, err := proc.FindByName("March7thHoney")
	if err != nil || len(list) == 0 {
		return 0, "", false
	}
	p := list[0]
	path, err := proc.ImagePath(p.Pid)
	if err != nil {
		return p.Pid, "", true
	}
	return p.Pid, path, true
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
