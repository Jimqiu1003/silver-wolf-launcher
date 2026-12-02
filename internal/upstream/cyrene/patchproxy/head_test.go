//go:build windows

package patchproxy

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// HEAD 探测不能消耗 GET 的一次性 Ec2b 交接。
//
// 这条与「HEAD 是否被补偿成 GET」无关：上游对 HEAD 回 405、body 为空，
// 于是 captureEc2b 找不到 blob、不置位 ec2bDone，真正的 GET 仍能完成交接。
func TestGatewayHeadLeavesHandoffForGet(t *testing.T) {
	probe := make([]byte, ec2bLen)
	copy(probe, ec2bMagic)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(probe)))
	}))
	defer srv.Close()

	p := mustProxy(t, srv.URL)
	p.client = srv.Client()
	handoff := filepath.Join(t.TempDir(), "gateway.bin")
	p.SetEc2bFile(handoff)
	doRequest := func(method string) string {
		t.Helper()
		req := httptest.NewRequest(method, "http://gateway.test/query_gateway", nil)
		req.Host = "gateway.bhsr.com"
		var response bytes.Buffer
		p.forward(&response, req, false, "")
		return response.String()
	}

	// HEAD 原样转发：上游只认 GET，于是回 405。客户端据此改发正式 GET。
	head := doRequest(http.MethodHead)
	if !strings.HasPrefix(head, "HTTP/1.1 405") {
		t.Fatalf("HEAD 应原样透出上游的 405，实际: %q", strings.SplitN(head, "\r\n", 2)[0])
	}
	if _, err := os.Stat(handoff); !os.IsNotExist(err) {
		t.Fatalf("HEAD 不应创建 handoff 文件: %v", err)
	}
	// 正式 GET 必须能完成一次性交接。
	doRequest(http.MethodGet)
	if got, err := os.ReadFile(handoff); err != nil || !bytes.Equal(got, probe) {
		t.Fatalf("handoff 应来自 GET 且等于上游 blob: err=%v len=%d", err, len(got))
	}
}

// HEAD 必须原样转发，**不能**补偿成 GET。
//
// 2026-12-02 实测反证：客户端把 405 当作「HEAD 不支持，请走正式 GET」的信号，
// 随后发出带 version 的正式请求；把 HEAD 变成 200 之后，客户端认为探活已经
// 拿到结果，不再发正式 GET——gateway 数据拿不到，ComboLogin 与 UDP 握手
// 都不再出现（服务端日志里只剩一次 `No local hotfix found for version: `）。
//
// 回滚到 11-30 的版本（无任何 HEAD 处理）用同一份客户端与服务端走完了全部
// 七个环节，这就是本测试的依据。
func TestHeadIsForwardedAsIs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			// 复刻 app.MapGet 的真实行为
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("YmFzZTY0"))
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatalf("构造代理失败: %v", err)
	}
	p.client = srv.Client()

	req, err := http.NewRequest(http.MethodHead, srv.URL+"/query_dispatch", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = strings.TrimPrefix(srv.URL, "http://")

	var buf bytes.Buffer
	p.forward(&buf, req, false, "")

	raw := buf.String()
	if !strings.HasPrefix(raw, "HTTP/1.1 405") {
		t.Fatalf("HEAD 应原样透出 405，实际响应首行: %q", strings.SplitN(raw, "\r\n", 2)[0])
	}
	if _, body, _ := strings.Cut(raw, "\r\n\r\n"); body != "" {
		t.Fatalf("405 响应不应携带 body，实际 %q", body)
	}
}

// 普通 GET 不能被任何 HEAD 逻辑影响。
func TestGetStillReturnsBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("YmFzZTY0"))
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/query_dispatch", nil)
	req.Host = strings.TrimPrefix(srv.URL, "http://")

	var buf bytes.Buffer
	p.forward(&buf, req, false, "")

	raw := buf.String()
	_, body, ok := strings.Cut(raw, "\r\n\r\n")
	if !ok || body != "YmFzZTY0" {
		t.Fatalf("GET 必须原样带回 body，实际 body=%q", body)
	}
}

// 上游真的出错时（例如 500），不能把错误吞成 200。
func TestHeadDoesNotMaskUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.client = srv.Client()

	req, _ := http.NewRequest(http.MethodHead, srv.URL+"/x", nil)
	req.Host = strings.TrimPrefix(srv.URL, "http://")

	var buf bytes.Buffer
	p.forward(&buf, req, false, "")

	if !strings.HasPrefix(buf.String(), "HTTP/1.1 500") {
		t.Fatalf("上游 500 必须如实透出，实际: %q", strings.SplitN(buf.String(), "\r\n", 2)[0])
	}
}
