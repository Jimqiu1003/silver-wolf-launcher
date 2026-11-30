//go:build windows

package session

import (
	"fmt"

	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/proc"
)

// 端口归属检查。
//
// 为什么需要：「端口有人监听」不等于「是我们的服务端在监听」。
// 只看「在监听」的话，WaitPorts 会认为服务端已就绪，代理把流量转过去，
// 然后全线 TLS 失败 / 502——真正的原因是那个端口上坐着另一个进程。

// checkPortOwnership 在启动前确认：已经有人在监听的端口，必须属于我们认定的服务端。
func checkPortOwnership(httpPort, gamePort int) error {
	serverPID := 0
	if pid, _, running := RunningServer(); running {
		serverPID = pid
	}
	return portOwnerCheck(httpPort, gamePort, serverPID, false)
}

// verifyPortOwnership 在服务端启动后确认端口确实归它所有。
//
// 覆盖「启动前检查通过，但端口在这之后被别的进程抢走」这种竞态。
func verifyPortOwnership(httpPort, gamePort, serverPID int) error {
	return portOwnerCheck(httpPort, gamePort, serverPID, true)
}

func portOwnerCheck(httpPort, gamePort, serverPID int, mustBeOurs bool) error {
	probes := []struct {
		proto string
		port  int
		owner func(int) (uint32, bool)
	}{
		{"TCP", httpPort, hsr.TCPOwner},
		{"UDP", gamePort, hsr.UDPOwner},
	}

	for _, p := range probes {
		pid, listening := p.owner(p.port)
		if !listening {
			if mustBeOurs {
				return fmt.Errorf("%s 端口 %d 上没有监听者，服务端可能没有真正起来", p.proto, p.port)
			}
			// 没人监听：稍后由本会话自己启动服务端，不在这里判断
			continue
		}
		if serverPID != 0 && int(pid) == serverPID {
			continue
		}

		// 陌生进程占着端口。把它的 exe 路径一并报出来——只给 PID 用户还得自己去查。
		desc := fmt.Sprintf("PID %d", pid)
		if exe, err := proc.ImagePath(int(pid)); err == nil && exe != "" {
			desc = fmt.Sprintf("PID %d（%s）", pid, exe)
		}
		expected := "（当前没有正在运行的服务端）"
		if serverPID != 0 {
			expected = fmt.Sprintf("（我们认定的服务端是 PID %d）", serverPID)
		}
		return fmt.Errorf(
			"%s 端口 %d 被 %s 占用，不是我们的服务端%s。\n"+
				"  先确认并停止该进程，或改用其他端口",
			p.proto, p.port, desc, expected)
	}
	return nil
}
