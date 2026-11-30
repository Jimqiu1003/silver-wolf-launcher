//go:build windows

package win

import (
	"net"
	"os"
	"testing"
)

// 自己绑一个 UDP 端口再查，是最可靠的判定：不依赖机器上恰好有什么服务。
func TestIsUDPListening(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := conn.LocalAddr().(*net.UDPAddr).Port

	if !IsUDPListening(port) {
		conn.Close()
		t.Fatalf("已绑定的 UDP 端口 %d 应判定为监听中", port)
	}

	conn.Close()

	// 关闭后应判定为未监听。UDP 端点表可能有一瞬间的滞后，给一次重试。
	if IsUDPListening(port) {
		if IsUDPListening(port) {
			t.Fatalf("已关闭的 UDP 端口 %d 仍被判定为监听中", port)
		}
	}
}

func TestIsUDPListeningInvalid(t *testing.T) {
	for _, p := range []int{0, -1, 70000} {
		if IsUDPListening(p) {
			t.Errorf("非法端口 %d 不应判定为监听中", p)
		}
	}
}

// 关键回归：这个函数绝不能 spawn 进程（netstat）。
// 界面每两秒调用一次，走外部命令就是每两秒弹一个控制台窗口。
func TestUDPProbeSpawnsNothing(t *testing.T) {
	before := consoleHelpers(t)
	for i := 0; i < 50; i++ {
		IsUDPListening(23301)
	}
	if after := consoleHelpers(t); after > before {
		t.Fatalf("探测期间出现了新的控制台类进程: %d -> %d", before, after)
	}
}

// 自己绑一个 TCP 监听再查，和 UDP 那条对称。
func TestIsTCPListening(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	if !IsTCPListening(port) {
		ln.Close()
		t.Fatalf("已监听的 TCP 端口 %d 应判定为监听中", port)
	}
	ln.Close()

	if IsTCPListening(port) {
		if IsTCPListening(port) {
			t.Fatalf("已关闭的 TCP 端口 %d 仍被判定为监听中", port)
		}
	}
}

func TestIsTCPListeningInvalid(t *testing.T) {
	for _, p := range []int{0, -1, 70000} {
		if IsTCPListening(p) {
			t.Errorf("非法端口 %d 不应判定为监听中", p)
		}
	}
}

// 查表与拨号的成本差异，是「每两秒刷新一次」能否接受的关键。
// 端口关闭时拨号要等到超时，查表是常数时间。
func BenchmarkIsTCPListeningClosed(b *testing.B) {
	for i := 0; i < b.N; i++ {
		IsTCPListening(1) // 端口 1 不会有监听
	}
}

// 归属判断是本轮的核心：自己绑定的端口，持有者必须是自己的 PID。
func TestTCPOwnerIsSelf(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	pid, ok := TCPOwner(port)
	if !ok {
		t.Fatalf("端口 %d 应有持有者", port)
	}
	if int(pid) != os.Getpid() {
		t.Fatalf("持有者 = %d, 期望 %d", pid, os.Getpid())
	}
}

func TestUDPOwnerIsSelf(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).Port

	pid, ok := UDPOwner(port)
	if !ok {
		t.Fatalf("端口 %d 应有持有者", port)
	}
	if int(pid) != os.Getpid() {
		t.Fatalf("持有者 = %d, 期望 %d", pid, os.Getpid())
	}
}

func TestOwnerInvalidPort(t *testing.T) {
	for _, p := range []int{0, -1, 70000} {
		if _, ok := TCPOwner(p); ok {
			t.Errorf("TCP 非法端口 %d 不应有持有者", p)
		}
		if _, ok := UDPOwner(p); ok {
			t.Errorf("UDP 非法端口 %d 不应有持有者", p)
		}
	}
}
