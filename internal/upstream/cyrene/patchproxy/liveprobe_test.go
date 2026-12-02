//go:build windows

package patchproxy

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// 手动诊断：用与线上完全相同的 forward 路径去请求真官方。
//
// 默认跳过（依赖外网与用户网络环境，不能进 CI）。需要现场排查时：
//
//	$env:SILVERWOLF_LIVE_PROBE='1'
//	go test ./internal/upstream/cyrene/patchproxy/ -run TestLiveProbeSecurityFile -v
//
// 目的：区分"代理放行逻辑错"和"这台机器连不上官方"。
// 2026-12-02 的现场是 security_file 返回 status 0（连接失败），
// 必须拿到真实错误文本才知道卡在哪一层。
func TestLiveProbeSecurityFile(t *testing.T) {
	if os.Getenv("SILVERWOLF_LIVE_PROBE") != "1" {
		t.Skip("需要 SILVERWOLF_LIVE_PROBE=1 且能访问外网")
	}

	const apiHost = "globaldp-prod-cn01.bhsr.com"
	const path = "/query_security_file?file_key=CNPRODWin4.7.0"

	var lastErr string
	SetObserver(func(e Event) {
		if e.Path == "/query_security_file" {
			lastErr = "status=" + itoa(e.Status) + " err=" + e.Error + " dur=" + time.Duration(e.DurMS).String()
		}
	})
	defer SetObserver(nil)

	p, err := New("http://127.0.0.1:21000", PatchOptions{})
	if err != nil {
		t.Fatalf("构造代理失败: %v", err)
	}

	req, err := http.NewRequest(http.MethodGet, "http://"+apiHost+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = apiHost

	var buf bytes.Buffer
	// isTLS=true：真实运行走的是 MITM 后的 HTTPS 请求（日志里 tls=ok）。
	// 传 false 会让 scheme 退化成 http、去拨 80 端口，那是另一次实测的结论，
	// 不是线上路径。
	p.forward(&buf, req, true, apiHost)

	raw := buf.String()
	head, _, _ := strings.Cut(raw, "\r\n\r\n")
	t.Logf("响应首行: %q", strings.SplitN(raw, "\r\n", 2)[0])
	t.Logf("事件: %s", lastErr)

	if !strings.Contains(head, "200") {
		t.Fatalf("放行到官方应拿到 200，实际: %s\n事件: %s", head, lastErr)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
