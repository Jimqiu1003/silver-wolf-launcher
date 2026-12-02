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

// 本地应答：豁免路径 + 调用方给了内容时，必须直接回 200，不去访问上游。
//
// 这条通道的用途是"官方地址不可达时的回退"（本机实测 Go/PowerShell/curl
// 请求该接口全部被拒）。它必须严格只在豁免路径上生效，否则会顶掉 dispatch。
func TestLocalReplyServesWithoutUpstream(t *testing.T) {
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

	const body = "STUB-CONTENT"
	SetLocalReply(func(path string) (LocalReply, bool) {
		if strings.TrimSuffix(path, "/") == "/query_security_file" {
			return LocalReply{Body: []byte(body), ContentType: "text/plain; charset=utf-8"}, true
		}
		return LocalReply{}, false
	})
	defer SetLocalReply(nil)

	const apiHost = "globaldp-prod-cn01.bhsr.com"
	do := func(path string) (string, string) {
		req, err := http.NewRequest(http.MethodGet, "http://"+apiHost+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = apiHost
		var buf bytes.Buffer
		p.forward(&buf, req, false, "")
		head, b, _ := strings.Cut(buf.String(), "\r\n\r\n")
		return head, b
	}

	head, gotBody := do("/query_security_file?file_key=CNPRODWin4.7.0")
	if !strings.Contains(head, "200") {
		t.Fatalf("本地应答应为 200，实际首行: %q", head)
	}
	if gotBody != body {
		t.Fatalf("body 应为 %q，实际 %q", body, gotBody)
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("本地应答不应访问上游，实际 upstream 被请求 %d 次", upstreamHits.Load())
	}

	// 非豁免路径仍然走上游（这里上游回 404），证明没被顶掉
	head, _ = do("/query_dispatch")
	if strings.Contains(head, "200 OK") {
		t.Fatalf("dispatch 不应被本地应答接管，实际: %q", head)
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("dispatch 应请求上游一次，实际 %d", upstreamHits.Load())
	}
}

// 空 body 也要给 200：能否通过取决于客户端是否只检查状态码，这正是要测的。
func TestLocalReplyAllowsEmptyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	SetLocalReply(func(string) (LocalReply, bool) {
		return LocalReply{Body: nil}, true
	})
	defer SetLocalReply(nil)

	req, _ := http.NewRequest(http.MethodGet, "http://globaldp-prod-cn01.bhsr.com/query_security_file", nil)
	req.Host = "globaldp-prod-cn01.bhsr.com"
	var buf bytes.Buffer
	p.forward(&buf, req, false, "")

	raw := buf.String()
	if !strings.Contains(raw, "200") {
		t.Fatalf("空 body 也应返回 200，实际: %q", raw)
	}
	if !strings.Contains(strings.ToLower(raw), "content-length: 0") {
		t.Fatalf("空 body 应带 Content-Length: 0，实际: %q", raw)
	}
}
