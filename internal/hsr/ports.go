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
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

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

func wait(ctx context.Context, timeout time.Duration, ready func() bool, label string) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		if ready() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待 %s 就绪超时（%s）", label, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
