//go:build windows

package patchproxy

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// 验证分流：/query_security_file 必须去"官方"，dispatch 必须去私服。
//
// 这是 2026-12-01 故障的核心修复。用两个假上游替代真实主机：
//
//	· private：扮演本地 March7thHoney（有 dispatch，没有 security_file）
//	· official：扮演真官方（有 security_file）
//
// 通过替换 client 的 DialContext 把域名路由到假上游，测试既不打外网，
// 也不需要真实游戏，但走的是与线上完全相同的 forward 逻辑。
func TestSecurityFileBypassesPrivateServer(t *testing.T) {
	const apiHost = "globaldp-prod-cn01.bhsr.com"

	var privateHits, officialHits atomic.Int32

	privateSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		privateHits.Add(1)
		if r.URL.Path == "/query_dispatch" {
			_, _ = w.Write([]byte("cHJpdmF0ZQ=="))
			return
		}
		// 复刻真实服务端：没有 security_file 路由
		w.WriteHeader(http.StatusNotFound)
	}))
	defer privateSrv.Close()

	officialSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		officialHits.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("OFFICIAL-SECURITY-FILE"))
	}))
	defer officialSrv.Close()

	privateAddr := strings.TrimPrefix(privateSrv.URL, "http://")
	officialAddr := strings.TrimPrefix(officialSrv.URL, "http://")

	p, err := New(privateSrv.URL, PatchOptions{})
	if err != nil {
		t.Fatalf("构造代理失败: %v", err)
	}

	d := &net.Dialer{}
	p.client = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if hostOnly(addr) == apiHost {
				return d.DialContext(ctx, network, officialAddr)
			}
			return d.DialContext(ctx, network, privateAddr)
		},
	}}

	do := func(path string) string {
		req, err := http.NewRequest(http.MethodGet, "http://"+apiHost+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = apiHost
		var buf bytes.Buffer
		p.forward(&buf, req, false, "")
		raw := buf.String()
		_, body, _ := strings.Cut(raw, "\r\n\r\n")
		return raw[:strings.Index(raw, "\r\n")] + " || " + body
	}

	// 1) security_file 必须落到 official
	got := do("/query_security_file")
	if officialHits.Load() != 1 {
		t.Fatalf("security_file 应请求官方一次，实际 officialHits=%d", officialHits.Load())
	}
	if privateHits.Load() != 0 {
		t.Fatalf("security_file 不应打到私服，实际 privateHits=%d", privateHits.Load())
	}
	if !strings.Contains(got, "OFFICIAL-SECURITY-FILE") {
		t.Fatalf("客户端应拿到官方的校验清单，实际响应: %s", got)
	}

	// 2) dispatch 必须仍然落到 private
	got = do("/query_dispatch")
	if privateHits.Load() != 1 {
		t.Fatalf("dispatch 应请求私服，实际 privateHits=%d", privateHits.Load())
	}
	if officialHits.Load() != 1 {
		t.Fatalf("dispatch 不应再打官方，实际 officialHits=%d", officialHits.Load())
	}
	if !strings.Contains(got, "cHJpdmF0ZQ==") {
		t.Fatalf("dispatch 应从私服返回，实际响应: %s", got)
	}
}

// 豁免不能顺手把整个域名放过：同一个 host 的其它路径照旧走私服。
func TestExemptionIsPathScopedOnly(t *testing.T) {
	const apiHost = "globaldp-prod-cn01.bhsr.com"

	var privateHits atomic.Int32
	privateSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		privateHits.Add(1)
		_, _ = w.Write([]byte("local"))
	}))
	defer privateSrv.Close()

	officialSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("official"))
	}))
	defer officialSrv.Close()

	privateAddr := strings.TrimPrefix(privateSrv.URL, "http://")
	officialAddr := strings.TrimPrefix(officialSrv.URL, "http://")

	p, err := New(privateSrv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := &net.Dialer{}
	p.client = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if hostOnly(addr) == apiHost {
				return d.DialContext(ctx, network, officialAddr)
			}
			return d.DialContext(ctx, network, privateAddr)
		},
	}}

	for _, path := range []string{"/query_dispatch", "/other/api", "/"} {
		req, _ := http.NewRequest(http.MethodGet, "http://"+apiHost+path, nil)
		req.Host = apiHost
		var buf bytes.Buffer
		p.forward(&buf, req, false, "")
		if !strings.Contains(buf.String(), "local") {
			t.Fatalf("%s 应走本地私服，实际: %s", path, buf.String())
		}
	}
	if privateHits.Load() != 3 {
		t.Fatalf("三个非豁免路径都应打到私服，实际 %d", privateHits.Load())
	}
}
