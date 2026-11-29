//go:build windows

package win

import (
	"net"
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
