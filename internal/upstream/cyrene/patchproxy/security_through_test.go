//go:build windows

package patchproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cache-through 全链路：缓存未命中 → 转发上游 → 成功后落盘 → 再次请求命中。
//
// 这里把 target 指成测试服务器，于是 matchRedirect 为假（target 自身主机不劫持），
// 请求会真的打到 httptest；而 path 命中豁免，exempt 仍为真，正好覆盖
// "exempt + MISS + 200" 这条透写路径。
func TestSecurityCacheThroughWritesOnMiss(t *testing.T) {
	const body = `{"TESTKEY":"blob","retcode":0}`
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	dir := t.TempDir()
	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.client = srv.Client()
	p.SetSecurityCacheDir(dir)

	host := strings.TrimPrefix(srv.URL, "http://")
	do := func() string {
		req, err := http.NewRequest(http.MethodGet, "http://"+host+"/query_security_file?file_key=TESTKEY", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		var buf bytes.Buffer
		p.forward(&buf, req, false, "")
		return buf.String()
	}

	// 第一次：MISS，应转发并落盘
	raw := do()
	if hits != 1 {
		t.Fatalf("第一次应转发一次，实际 %d", hits)
	}
	if !strings.Contains(raw, "200") {
		t.Fatalf("应返回 200，实际首行: %q", strings.SplitN(raw, "\r\n", 2)[0])
	}
	cached, err := os.ReadFile(filepath.Join(dir, "TESTKEY.json"))
	if err != nil {
		t.Fatalf("MISS 后应写入缓存文件: %v", err)
	}
	if string(cached) != body {
		t.Fatalf("缓存内容不一致: %q", cached)
	}

	// 第二次：命中，不应再打上游
	raw = do()
	if hits != 1 {
		t.Fatalf("缓存命中不应再访问上游，实际 %d 次", hits)
	}
	if _, got, _ := strings.Cut(raw, "\r\n\r\n"); got != body {
		t.Fatalf("命中应原样重放，实际 %q", got)
	}
}

// 非 200 不得落盘：错误页被当成真清单重放比没有缓存更糟。
func TestSecurityCacheThroughSkipsNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"retcode":-1}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.client = srv.Client()
	p.SetSecurityCacheDir(dir)

	host := strings.TrimPrefix(srv.URL, "http://")
	req, _ := http.NewRequest(http.MethodGet, "http://"+host+"/query_security_file?file_key=BADKEY", nil)
	req.Host = host
	var buf bytes.Buffer
	p.forward(&buf, req, false, "")

	// 只统计 .json：目录里可能还有本特性自己的诊断日志文件。
	var jsons []string
	if entries, _ := os.ReadDir(dir); entries != nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				jsons = append(jsons, e.Name())
			}
		}
	}
	if len(jsons) != 0 {
		t.Fatalf("非 200 不应落盘，实际写入了 %v", jsons)
	}
}

// 没有设置缓存目录时，MISS 仍要正常转发，行为与未引入本特性时一致。
func TestSecurityCacheThroughWithoutDir(t *testing.T) {
	const body = `{"K":"v","retcode":0}`
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	p, err := New(srv.URL, PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.client = srv.Client()

	host := strings.TrimPrefix(srv.URL, "http://")
	req, _ := http.NewRequest(http.MethodGet, "http://"+host+"/query_security_file?file_key=K", nil)
	req.Host = host
	var buf bytes.Buffer
	p.forward(&buf, req, false, "")

	if hits != 1 {
		t.Fatalf("应转发一次，实际 %d", hits)
	}
	if _, got, _ := strings.Cut(buf.String(), "\r\n\r\n"); got != body {
		t.Fatalf("应原样返回上游 body，实际 %q", got)
	}
}
