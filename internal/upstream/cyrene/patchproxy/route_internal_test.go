package patchproxy

import (
	"net/url"
	"testing"
)

func mustProxy(t *testing.T, target string) *Proxy {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatalf("bad target %q: %v", target, err)
	}
	return &Proxy{target: u}
}

// 域名表来自 Cyrene v1.3.0 pkg/patch-proxy。命中与否决定流量去私服还是原目标，
// 判错一个后缀就等于把某类请求送错地方，所以逐条固定。
func TestMatchRedirect(t *testing.T) {
	p := mustProxy(t, "http://127.0.0.1:21000")

	cases := []struct {
		host string
		want bool
	}{
		// 实测流量（2026-11-29 真机验证中观察到的真实 host）
		{"globaldp-prod-cn01.bhsr.com", true},
		{"hkrpg-sdk-os.hoyoverse.com", true},
		{"webstatic.hoyoverse.com", true},
		{"apm-log-upload-v6.mihoyo.com", true},
		{"h5log-api-dualstack.mihoyo.com", true},
		// 其他已知后缀
		{"starrails.com", true},
		{"api.zenlesszonezero.com", true},
		{"yuanshen.com", true},
		// 不该命中
		{"example.com", false},
		{"ngx.download.nvidia.com", false},
		// 目标自身绝不重定向，否则成环
		{"127.0.0.1", false},
		// 边界：后缀必须落在点上，不能是「末尾拼字母」
		{"notmihoyo.com", false},
		{"evil-hoyoverse.com", false},
	}

	for _, c := range cases {
		if got := p.matchRedirect(c.host); got != c.want {
			t.Errorf("matchRedirect(%q) = %v, want %v", c.host, got, c.want)
		}
	}
}

func TestMatchRedirectIsCaseInsensitive(t *testing.T) {
	p := mustProxy(t, "http://127.0.0.1:21000")
	if !p.matchRedirect("GLOBALDP-PROD-CN01.BHSR.COM") {
		t.Fatal("大写域名应命中")
	}
}

func TestHostOnly(t *testing.T) {
	cases := map[string]string{
		"hoyoverse.com:443": "hoyoverse.com",
		"127.0.0.1:21000":   "127.0.0.1",
		"hoyoverse.com":     "hoyoverse.com",
		"[::1]:443":         "::1",
	}
	for in, want := range cases {
		if got := hostOnly(in); got != want {
			t.Errorf("hostOnly(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsGatewayPath(t *testing.T) {
	if !isGatewayPath("/query_gateway?version=4.7.0") {
		t.Fatal("query_gateway 应被识别")
	}
	if isGatewayPath("/query_dispatch") {
		t.Fatal("query_dispatch 不是 gateway 路径")
	}
}

// 事件回调是本项目唯一的结构化日志出口，必须能装能卸。
func TestObserverDelivery(t *testing.T) {
	var got []Event
	SetObserver(func(e Event) { got = append(got, e) })
	defer SetObserver(nil)

	report(Event{Host: "a.bhsr.com", Route: RouteRedirect, Upstream: "127.0.0.1:21000", Status: 200})
	report(Event{Host: "example.com", Route: RouteTunnel, TLS: TLSOpaque})

	if len(got) != 2 {
		t.Fatalf("收到 %d 条事件, want 2", len(got))
	}
	if got[0].Route != RouteRedirect || got[0].Status != 200 {
		t.Fatalf("第一条事件不对: %+v", got[0])
	}
	if got[1].TLS != TLSOpaque {
		t.Fatalf("隧道事件 TLS 应为 opaque: %+v", got[1])
	}

	// 卸载后不应再收到
	SetObserver(nil)
	report(Event{Host: "z.com"})
	if len(got) != 2 {
		t.Fatalf("卸载后仍收到事件，共 %d 条", len(got))
	}
}

func TestTLSDownstreamFailureString(t *testing.T) {
	if got := tlsFail("dial: timeout"); got != "fail: dial: timeout" {
		t.Fatalf("tlsFail = %q", got)
	}
}
