//go:build windows

package session

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"silver-wolf-launcher/internal/proc"
)

// RunningServer 必须能识破「进程已经死了，但进程表快照还抓到它」的时序。
//
// 这不只是洁癖：界面靠这个值决定是否显示「停止服务端」。当成 running 时，
// 用户点下去只会得到"没有可停止的进程"，按钮等于坏的。
func TestRunningServerNotRunningWhenProcessGone(t *testing.T) {
	// 起一个真进程再杀掉，拿一个"存在过、现在确实没了"的 PID。
	cmd := exec.Command(os.Args[0], "-test.run=TestRunningServerHelperNoop")
	cmd.Env = append(os.Environ(), "SW_SESSION_NOOP=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动临时进程失败: %v", err)
	}
	deadPID := cmd.Process.Pid
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	// 等系统真正回收，否则 proc.Alive 可能还看到僵尸态。
	for i := 0; i < 100 && proc.Alive(deadPID); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if proc.Alive(deadPID) {
		t.Skip("PID 已被系统复用，无法构造已死亡场景")
	}

	pid, exe, running := runningServerIn(
		// 刻意让快照"还看得见"这个 PID，模拟陈旧记录。
		func() ([]proc.Info, error) {
			return []proc.Info{{Name: "March7thHoney", Pid: deadPID}}, nil
		},
		okPath(`D:\x\March7thHoney.exe`),
		proc.Alive,
	)
	if running {
		t.Fatalf("PID %d 已死亡，不能报告 running（pid=%d exe=%q）", deadPID, pid, exe)
	}
	if pid != 0 || exe != "" {
		t.Fatalf("未运行时必须返回空值，实际 pid=%d exe=%q", pid, exe)
	}
}

// 进程活着时正常返回，且带出路径——否则上层无法比对版本目录。
func TestRunningServerRunningWhenAlive(t *testing.T) {
	pid, exe, running := runningServerIn(
		func() ([]proc.Info, error) {
			// 用测试进程自己的 PID：它一定活着。
			return []proc.Info{{Name: "March7thHoney", Pid: os.Getpid()}}, nil
		},
		okPath(`D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.7.0\March7thHoney.exe`),
		proc.Alive,
	)
	if !running {
		t.Fatal("活着的进程应报告 running")
	}
	if pid != os.Getpid() {
		t.Fatalf("PID 不对: %d", pid)
	}
	if exe == "" {
		t.Fatal("必须带出 exe 路径，否则上层无法区分服务端版本目录")
	}
}

// 身份不明（读不到路径）时按「没找到」返回，让上层走「自己去启动」。
func TestRunningServerIdentityUnknownIsNotRunning(t *testing.T) {
	if _, _, running := runningServerIn(
		func() ([]proc.Info, error) { return []proc.Info{{Name: "March7thHoney", Pid: os.Getpid()}}, nil },
		func(int) (string, error) { return "", os.ErrPermission },
		proc.Alive,
	); running {
		t.Fatal("身份不明时不能报告 running")
	}
}

// 替身：让上面启动的子进程什么也不做就退出。
func TestRunningServerHelperNoop(t *testing.T) {
	if os.Getenv("SW_SESSION_NOOP") != "1" {
		t.Skip("仅作为已死亡 PID 的替身进程")
	}
}
