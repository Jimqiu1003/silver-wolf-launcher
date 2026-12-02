//go:build windows

package patchproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// security_file 缓存命中时必须直接重放，且绝不能碰上游。
//
// 这条通道的由来：客户端 4.7.0 在 query_dispatch 之前必须先拿到
// /query_security_file，而 March7thHoney 没有该路由。该响应按客户端版本
// 固定（无 nonce），因此缓存重放是安全的；一旦缓存 MISS，必须老实回落到
// 转发上游，否则会把"没缓存"变成"永远 404"。
func TestSecurityCacheServesWithoutUpstream(t *testing.T) {
	var upstreamHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}

	const fileKey = "CNPRODWin4.7.0"
	const body = `{"CNPRODWin4.7.0":"blob","retcode":0}`
	SetSecurityBody(fileKey, []byte(body))

	const apiHost = "globaldp-prod-cn01.bhsr.com"
	do := func(path string) (string, string) {
		req, err := http.NewRequest(http.MethodGet, "http://"+apiHost+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = apiHost
		var buf bytes.Buffer
		p.forward(&buf, req, true, apiHost)
		head, b, _ := strings.Cut(buf.String(), "\r\n\r\n")
		return head, b
	}

	head, got := do("/query_security_file?file_key=" + fileKey)
	if !strings.Contains(head, "200") {
		t.Fatalf("缓存命中应为 200，实际首行: %q", head)
	}
	if got != body {
		t.Fatalf("应原样重放缓存内容，实际 %q", got)
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("缓存命中不应访问上游，实际被请求 %d 次", upstreamHits.Load())
	}

	// 未缓存的 file_key 必须回落到转发上游，不能被空缓存顶掉。
	//
	// 注意：豁免路径是"直连原 host"，不走这里的测试替身，所以这条会真的
	// 访问官方（或它的 DNS 解析结果）。因此只断言"没有重放缓存内容"，
	// 不断言上游被调用了多少次——那样会依赖外网，测试就不稳定了。
	_, unknownBody := do("/query_security_file?file_key=UNKNOWN")
	if unknownBody == body {
		t.Fatalf("未命中的 file_key 不应返回缓存内容")
	}
}

// 缓存只对豁免路径生效：dispatch 必须仍然被劫持到本地服务端。
//
// 这是 12/02 那次错误的直接回归测试——当时把整个 globaldp 主机设为透传，
// dispatch 被一起送去官方，客户端拿到官方 gateway 后进了官服。
func TestSecurityCacheDoesNotAffectDispatch(t *testing.T) {
	var upstreamHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	SetSecurityBody("CNPRODWin4.7.0", []byte(`{"k":"v"}`))

	req, _ := http.NewRequest(http.MethodGet, "http://globaldp-prod-cn01.bhsr.com/query_dispatch?version=CNPRODWin4.7.0", nil)
	req.Host = "globaldp-prod-cn01.bhsr.com"
	var buf bytes.Buffer
	p.forward(&buf, req, true, "globaldp-prod-cn01.bhsr.com")

	if upstreamHits.Load() != 1 {
		t.Fatalf("dispatch 应转发到上游（本地私服），实际 %d 次", upstreamHits.Load())
	}
}

// 空内容不得入表：否则一个失败的抓取会把真实响应永久盖掉。
func TestSetSecurityBodyIgnoresEmpty(t *testing.T) {
	SetSecurityBody("EMPTY_KEY", nil)
	SetSecurityBody("", []byte("x"))
	if _, ok := securityBodies.Load("EMPTY_KEY"); ok {
		t.Fatal("空 body 不应入缓存")
	}
	if _, ok := securityBodies.Load(""); ok {
		t.Fatal("空 file_key 不应入缓存")
	}
}
