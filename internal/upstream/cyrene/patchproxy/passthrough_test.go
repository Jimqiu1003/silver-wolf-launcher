//go:build windows

package patchproxy

import (
	"net/url"
	"testing"
)

// pathExempt 决定一个请求是否要从劫持中放过。
//
// 这条逻辑很窄但极关键：客户端 4.7.0 拿不到 /query_security_file 就会放弃
// 整个私服链路（转去官服）。所以这里要钉住两个方向——
// 该放的必须放，不该放的绝不能放（放过 dispatch 就等于私服失效）。
func TestPathExempt(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/query_security_file", true},
		{"/query_security_file/", true},
		{"/query_dispatch", false},
		{"/query_gateway", false},
		// 前缀相近但不同的路径不能被误放
		{"/query_security_filex", false},
		{"/query_security_fil", false},
		{"/api/query_security_file", false},
		{"", false},
		{"/", false},
	}
	for _, c := range cases {
		if got := pathExempt(c.path); got != c.want {
			t.Errorf("pathExempt(%q) = %v，期望 %v", c.path, got, c.want)
		}
	}
}

// 组合判定：host 命中劫持 + 路径豁免 = 不重定向（请求去真官方）。
// 其余组合保持原行为。
func TestRedirectDecisionWithExemption(t *testing.T) {
	p := &Proxy{target: &url.URL{Scheme: "http", Host: "127.0.0.1:21000"}}

	const apiHost = "globaldp-prod-cn01.bhsr.com"
	if !p.matchRedirect(apiHost) {
		t.Fatalf("%s 本来就应该命中劫持，否则 dispatch 也到不了私服", apiHost)
	}

	// 与 forward 里完全相同的判定式
	decide := func(path string) bool {
		return p.matchRedirect(apiHost) && !pathExempt(path)
	}

	if decide("/query_security_file") {
		t.Fatal("security_file 必须放过到官方，否则客户端拿到 404 就会转去官服")
	}
	if !decide("/query_dispatch") {
		t.Fatal("dispatch 必须仍然重定向到私服")
	}
	if !decide("/query_gateway") {
		t.Fatal("gateway 必须仍然重定向到私服")
	}
}

// 豁免只针对特定路径，不能顺手把整个域名放过。
func TestExemptionDoesNotLeakToOtherHosts(t *testing.T) {
	for _, path := range pathPassthrough {
		if path == "" || path == "/" {
			t.Fatalf("豁免路径 %q 过于宽泛：会放过整个站点", path)
		}
	}
}
