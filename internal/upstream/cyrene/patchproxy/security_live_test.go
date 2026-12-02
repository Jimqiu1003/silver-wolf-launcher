//go:build windows

package patchproxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 真机验证 cache-through：走与线上完全相同的 forward 路径访问官方，
// 断言响应被自动落盘且内容是合法 JSON。
//
// 默认跳过（依赖外网）。手动运行：
//
//	$env:SILVERWOLF_LIVE_PROBE='1'
//	go test ./internal/upstream/cyrene/patchproxy/ -run TestLiveCacheThroughWrites -v
//
// 这条测试不需要管理员权限，是 UAC 不可用时验证自动抓取的主要手段。
func TestLiveCacheThroughWrites(t *testing.T) {
	if os.Getenv("SILVERWOLF_LIVE_PROBE") != "1" {
		t.Skip("需要 SILVERWOLF_LIVE_PROBE=1 且能访问外网")
	}

	dir := t.TempDir()
	p, err := New("http://127.0.0.1:21000", PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.SetSecurityCacheDir(dir)

	const apiHost = "globaldp-prod-cn01.bhsr.com"
	const fileKey = "CNPRODWin4.7.0"
	req, err := http.NewRequest(http.MethodGet, "http://"+apiHost+"/query_security_file?file_key="+fileKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = apiHost

	var buf bytes.Buffer
	p.forward(&buf, req, true, apiHost)

	first := strings.SplitN(buf.String(), "\r\n", 2)[0]
	t.Logf("响应首行: %s", first)

	path := filepath.Join(dir, fileKey+".json")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("未生成缓存文件: %v（响应首行: %s）", err, first)
	}
	t.Logf("缓存已生成: %d 字节", len(body))

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("缓存内容不是合法 JSON: %v", err)
	}
	if rc, ok := parsed["retcode"].(float64); !ok || rc != 0 {
		t.Fatalf("retcode 非 0: %v", parsed["retcode"])
	}
	if _, ok := parsed[fileKey]; !ok {
		t.Fatalf("缓存内容缺少 %s 字段", fileKey)
	}
}
