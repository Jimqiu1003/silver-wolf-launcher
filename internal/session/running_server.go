//go:build windows

package session

import (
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
	st, ok, err := ReadStatus()
	if err != nil || !ok {
		return Status{}, false
	}
	if st.PID <= 0 || !proc.Alive(st.PID) {
		_ = ClearStatus()
		return Status{}, false
	}
	return st, true
}
