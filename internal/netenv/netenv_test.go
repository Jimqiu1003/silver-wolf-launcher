package netenv

import (
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestAnalyzeDetectsClashMetaTunnel(t *testing.T) {
	// 2026-11-29 本机实测形态：Meta 隧道 Up，地址 198.18.0.1/30。
	ifaces := []iface{
		{Name: "WLAN", Up: true, Addrs: []net.IP{net.IPv4(192, 168, 43, 5)}},
		{Name: "Meta", Up: true, Addrs: []net.IP{net.IPv4(198, 18, 0, 1)}},
		{Name: "以太网", Up: false},
	}

	r := analyze(ifaces, false, "127.0.0.1:7897")

	if !r.TunnelUp() {
		t.Fatal("应识别出 Meta 隧道")
	}
	if got := r.Tunnels[0]; got != "Meta" {
		t.Fatalf("隧道名 = %q, want Meta", got)
	}
	// 系统代理未启用时，不应把残留的 ProxyServer 当作生效值。
	if r.ProxyAddr != "" {
		t.Fatalf("代理未启用时不应保留地址，得到 %q", r.ProxyAddr)
	}
	if !strings.Contains(r.Notes()[0], "Meta") {
		t.Fatalf("提示应点出网卡名，得到 %v", r.Notes())
	}
}

func TestAnalyzeMatchesTunnelByName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"Meta", true},
		{"Clash", true},
		{"wintun", true},
		{"WireGuard", true},
		{"TAP-Windows Adapter V9", true},
		{"以太网", false},
		{"WLAN", false},
		{"vEthernet (WSL (Hyper-V firewall))", false},
	}

	for _, c := range cases {
		in := iface{Name: c.name, Up: true}
		if got := looksLikeTunnel(in); got != c.want {
			t.Errorf("looksLikeTunnel(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAnalyzeFallsBackToCGNATAddress(t *testing.T) {
	// 用户把网卡改名成不含关键字的写法，靠 198.18.0.0/15 兜底。
	in := iface{Name: "本地连接 2", Up: true, Addrs: []net.IP{net.IPv4(198, 19, 255, 2)}}
	if !looksLikeTunnel(in) {
		t.Fatal("198.18.0.0/15 内的地址应被识别为隧道")
	}

	other := iface{Name: "本地连接 2", Up: true, Addrs: []net.IP{net.IPv4(198, 20, 0, 1)}}
	if looksLikeTunnel(other) {
		t.Fatal("198.20.0.0/15 不应被误判为隧道")
	}
}

func TestAnalyzeIgnoresDownTunnel(t *testing.T) {
	ifaces := []iface{{Name: "Meta", Up: false, Addrs: []net.IP{net.IPv4(198, 18, 0, 1)}}}
	if r := analyze(ifaces, false, ""); r.TunnelUp() {
		t.Fatal("Down 状态的隧道不应计入")
	}
}

func TestAnalyzeCleanEnvironment(t *testing.T) {
	ifaces := []iface{{Name: "WLAN", Up: true, Addrs: []net.IP{net.IPv4(192, 168, 43, 5)}}}
	r := analyze(ifaces, false, "")

	if r.TunnelUp() {
		t.Fatal("干净环境不应识别出隧道")
	}
	if got := r.Notes(); len(got) != 1 || !strings.Contains(got[0], "未检测到") {
		t.Fatalf("提示 = %v", got)
	}
}

// 2026-11-29 傍晚的实际形态：TUN 关闭、系统代理开启、mode: rule。
// 这是「换环境之后仍然不该误报隧道」的回归点。
func TestAnalyzeSystemProxyOnlyNoTunnel(t *testing.T) {
	ifaces := []iface{
		{Name: "WLAN", Up: true, Addrs: []net.IP{net.IPv4(192, 168, 43, 5)}},
		{Name: "vEthernet (Default Switch)", Up: true, Addrs: []net.IP{net.IPv4(172, 28, 16, 1)}},
	}
	r := analyze(ifaces, true, "127.0.0.1:7897")

	if r.TunnelUp() {
		t.Fatalf("TUN 已关，不应识别出隧道，得到 %v", r.Tunnels)
	}
	if !r.ProxyOn || r.ProxyAddr != "127.0.0.1:7897" {
		t.Fatalf("应记录系统代理，得到 %+v", r)
	}
	notes := strings.Join(r.Notes(), " ")
	if !strings.Contains(notes, "7897") {
		t.Fatalf("提示应包含系统代理地址，得到 %v", r.Notes())
	}
}

func TestAnalyzeReportsActiveSystemProxy(t *testing.T) {
	ifaces := []iface{{Name: "WLAN", Up: true}}
	r := analyze(ifaces, true, "127.0.0.1:7897")

	if !r.ProxyOn || r.ProxyAddr != "127.0.0.1:7897" {
		t.Fatalf("系统代理未正确记录: %+v", r)
	}
	combined := strings.Join(r.Notes(), " ")
	if !strings.Contains(combined, "7897") {
		t.Fatalf("提示应包含代理地址，得到 %v", r.Notes())
	}
}

func TestIsLoopbackAddr(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:21000", true},
		{"127.0.0.1", true},
		{"localhost:23301", true},
		{"[::1]:21000", true},
		{"0.0.0.0:21000", false},
		{"198.18.0.2:443", false},
		{"api.hoyoverse.com:443", false},
		{"", false},
	}

	for _, c := range cases {
		if got := IsLoopbackAddr(c.addr); got != c.want {
			t.Errorf("IsLoopbackAddr(%q) = %v, want %v", c.addr, got, c.want)
		}
	}
}

func TestDirectClientHasNilProxy(t *testing.T) {
	// 关键断言：Proxy 必须是 nil 而不是 ProxyFromEnvironment，
	// 否则会读 HTTP_PROXY 并把启动器自己的请求送回自己的代理。
	tr, ok := Direct().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport 类型 = %T", Direct().Transport)
	}
	if tr.Proxy != nil {
		t.Fatal("Direct() 的 Transport.Proxy 必须为 nil")
	}
}

func TestUnknownProxyDoesNotClaimDisabled(t *testing.T) {
	notes := Report{ProxyUnknown: true}.Notes()
	if len(notes) != 1 || !strings.Contains(notes[0], "无法读取") {
		t.Fatal(notes)
	}
}
