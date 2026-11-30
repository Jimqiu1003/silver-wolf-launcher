package hsr

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"silver-wolf-launcher/internal/platform/win"
)

// TCPOpen 判断本机某个 TCP 端口是否有进程在监听。
func TCPOpen(port int, timeout time.Duration) bool {
	return TCPOpenHost("127.0.0.1", port, timeout)
}

// TCPOpenHost 同上，但可以指定主机——绑定地址被规整过之后要与之一致，
// 否则会出现「校验通过、探测永远超时」。
func TCPOpenHost(host string, port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// TCPListening 判断端口是否被监听，**不发起连接**。
//
// 与 TCPOpen 的区别：TCPOpen 会真的连一次，用于「等服务端就绪」——那时需要
// 确认 accept 路径也通。状态展示每两秒查一次，用表查询即可，既不必等超时，
// 也不会在服务端日志里刷出一串无意义连接。
func TCPListening(port int) bool {
	return win.IsTCPListening(port)
}

// TCPOwner 返回监听该 TCP 端口的进程 PID。第二个返回值表示是否有人在监听。
func TCPOwner(port int) (uint32, bool) { return win.TCPOwner(port) }

// UDPOwner 返回监听该 UDP 端口的进程 PID。
func UDPOwner(port int) (uint32, bool) { return win.UDPOwner(port) }

// UDPListening 判断本机某个 UDP 端口是否被监听。
//
// 标准库无法探测「别人端口的监听状态」，走内核的 UDP 端点表。
// 不能用 netstat：它每次调用都会创建控制台进程，而界面每两秒刷新一次状态。
func UDPListening(port int) bool {
	return win.IsUDPListening(port)
}

// WaitTCP 轮询等待 TCP 端口就绪，超时返回错误。
func WaitTCP(ctx context.Context, port int, timeout time.Duration) error {
	return wait(ctx, timeout, func() bool { return TCPOpen(port, 400*time.Millisecond) },
		fmt.Sprintf("TCP %d", port))
}

// WaitUDP 轮询等待 UDP 端口就绪，超时返回错误。
func WaitUDP(ctx context.Context, port int, timeout time.Duration) error {
	return wait(ctx, timeout, func() bool { return UDPListening(port) },
		fmt.Sprintf("UDP %d", port))
}

// WaitPorts 用**同一个 deadline** 依次等 TCP 与 UDP 就绪。
//
// 以前是两次独立调用、各给一份 timeout：最坏情况要等 2×timeout，
// 而且第一个已经超时后第二个还会再等满一轮。端口是同时起来的，
// 共用一个截止时间才反映「服务端到底有没有起来」这件事。
func WaitPorts(ctx context.Context, httpPort, gamePort int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	if err := waitUntil(ctx, deadline,
		func() bool { return TCPOpen(httpPort, 400*time.Millisecond) },
		fmt.Sprintf("TCP %d", httpPort)); err != nil {
		return err
	}
	return waitUntil(ctx, deadline,
		func() bool { return UDPListening(gamePort) },
		fmt.Sprintf("UDP %d", gamePort))
}

func wait(ctx context.Context, timeout time.Duration, ready func() bool, label string) error {
	return waitUntil(ctx, time.Now().Add(timeout), ready, label)
}

func waitUntil(ctx context.Context, deadline time.Time, ready func() bool, label string) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		if ready() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待 %s 就绪超时（截止 %s）", label, deadline.Format("15:04:05"))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
