package hsr

import (
	"context"
	"testing"
	"time"
)

// ADR-006 要求四个地址全部是 loopback。配成 LAN IP 时客户端会被指到那个地址，
// 本地代理不在路径上，链路设计失效——必须报错而不是放行。
func TestValidateLoopback(t *testing.T) {
	ok := Runtime{
		HTTPAddress: "127.0.0.1", PublicAddress: "127.0.0.1",
		GameAddress: "127.0.0.1", GamePublicAddress: "127.0.0.1",
	}
	if err := ok.ValidateLoopback(); err != nil {
		t.Fatalf("全 loopback 不应报错: %v", err)
	}

	localhost := ok
	localhost.PublicAddress = "localhost"
	if err := localhost.ValidateLoopback(); err != nil {
		t.Fatalf("localhost 应视为 loopback: %v", err)
	}

	// ::1 曾经被接受，但程序的就绪探测只拨 IPv4 回环，
	// 配成 ::1 会「校验通过、永远超时」。现在明确拒绝（R6-09）。
	v6 := ok
	v6.GamePublicAddress = "::1"
	if err := v6.ValidateLoopback(); err == nil {
		t.Fatal("::1 应被拒绝：程序只支持 IPv4 回环")
	}

	cases := []struct {
		name string
		rt   Runtime
	}{
		{"HTTP Public 是 LAN IP", func() Runtime { r := ok; r.PublicAddress = "192.168.1.10"; return r }()},
		{"Game Bind 是空", func() Runtime { r := ok; r.GameAddress = ""; return r }()},
		{"Game Public 是 0.0.0.0", func() Runtime { r := ok; r.GamePublicAddress = "0.0.0.0"; return r }()},
		{"HTTP Bind 是域名", func() Runtime { r := ok; r.HTTPAddress = "example.com"; return r }()},
	}
	for _, c := range cases {
		if err := c.rt.ValidateLoopback(); err == nil {
			t.Errorf("%s: 应报错", c.name)
		}
	}
}

// TCP 与 UDP 共用一个 deadline：第一个端口超时后，第二个不能再等满一轮。
func TestWaitPortsSharesDeadline(t *testing.T) {
	ctx := context.Background()
	// 1 和 9 都不会有服务监听
	start := time.Now()
	err := WaitPorts(ctx, 1, 9, 1200*time.Millisecond)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("两个端口都没监听，应超时报错")
	}
	// 旧实现是两次独立超时，最坏约 2×1.2s+2s 的 tick 开销；
	// 共用 deadline 时应当在 ~2s 内返回。
	if elapsed > 3500*time.Millisecond {
		t.Fatalf("耗时 %s，说明没有共用 deadline", elapsed)
	}
}

func TestWaitPortsContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := WaitPorts(ctx, 1, 9, 10*time.Second); err == nil {
		t.Fatal("已取消的 context 应立即返回错误")
	}
}

// 地址规整是唯一入口：校验与探测必须用同一套判定。
func TestNormalizeListenAddr(t *testing.T) {
	accept := map[string]string{
		"":            "127.0.0.1",
		"localhost":   "127.0.0.1",
		"LOCALHOST":   "127.0.0.1",
		"127.0.0.1":   "127.0.0.1",
		"127.0.0.53":  "127.0.0.53",
		" 127.0.0.1 ": "127.0.0.1",
	}
	for in, want := range accept {
		got, err := NormalizeListenAddr(in)
		if err != nil {
			t.Errorf("%q 应被接受: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("%q 应规整为 %q，实际 %q", in, want, got)
		}
	}

	reject := []string{"::1", "0.0.0.0", "192.168.1.10", "example.com", "10.0.0.1", "fe80::1"}
	for _, in := range reject {
		if _, err := NormalizeListenAddr(in); err == nil {
			t.Errorf("%q 应被拒绝", in)
		}
	}
}
