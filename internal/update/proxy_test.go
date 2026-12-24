package update

import (
	"net/http"
	"testing"
	"time"
)

// ADR-006 / ADR-011：更新链路不得读取 HTTP_PROXY/HTTPS_PROXY 环境代理。
//
// 允许的例外只有一个：用户自己启用了 Windows 系统代理时，GitHub 资产主机
// （github.com / *.githubusercontent.com）走系统代理——这是用户显式的系统设置，
// 与环境变量无关，也不会与私服会话设置的 HTTP_PROXY 形成自我代理环。
// api.github.com 的元数据请求始终直连。

func transportOf(t *testing.T, c *http.Client) *http.Transport {
	t.Helper()
	if c.Transport == nil {
		t.Fatalf("client 没有显式 Transport，会退回 http.DefaultTransport（会读环境代理）")
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport 不是 *http.Transport: %T", c.Transport)
	}
	return tr
}

func proxyForURL(t *testing.T, tr *http.Transport, raw string) string {
	t.Helper()
	if tr.Proxy == nil {
		t.Fatalf("Transport 没有代理判定函数（Proxy 为 nil）")
	}
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	u, err := tr.Proxy(req)
	if err != nil {
		t.Fatalf("代理判定失败: %v", err)
	}
	if u == nil {
		return ""
	}
	return u.String()
}

func TestAPIClientIgnoresEnvProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9")
	c := (&Checker{}).apiClient()
	tr := transportOf(t, c)
	// api.github.com 是元数据请求，必须直连。
	if got := proxyForURL(t, tr, "https://api.github.com/repos/o/r/releases/latest"); got != "" {
		t.Fatalf("api.github.com 必须直连，实际走了代理 %s", got)
	}
	if c.Timeout == 0 {
		t.Fatal("API client 应有总超时（原缺陷是缺失或过长）")
	}
}

func TestDownloadClientIgnoresEnvProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9")
	c := (&Checker{}).downloadClient()
	tr := transportOf(t, c)
	// GitHub 资产可能走系统代理，但绝不能是环境变量里的代理。
	got := proxyForURL(t, tr, "https://github.com/o/r/releases/download/v1.0.0/app.zip")
	if got == "http://127.0.0.1:9" {
		t.Fatalf("不得跟随 HTTPS_PROXY 环境变量，实际走了 %s", got)
	}
	// 非 GitHub 主机必须直连。
	if got := proxyForURL(t, tr, "https://example.com/file.zip"); got != "" {
		t.Fatalf("非 GitHub 主机必须直连，实际走了 %s", got)
	}
	// R6-05 的修复不能被回退：下载不能有总超时
	if c.Timeout != 0 {
		t.Fatalf("下载 client 不得设总超时（会截断调用方的 ctx），当前 %v", c.Timeout)
	}
}

// 注入的 Client 必须被原样使用（测试与自定义场景依赖这一点）。
func TestInjectedClientIsRespected(t *testing.T) {
	custom := &http.Client{Timeout: 3 * time.Second}
	c := &Checker{Client: custom}
	if c.apiClient() != custom {
		t.Fatal("apiClient 应返回注入的 client")
	}
	if c.downloadClient() != custom {
		t.Fatal("downloadClient 应返回注入的 client")
	}
}

// 两个 client 的 Transport 都不应是 DefaultTransport（共享它会污染全局）。
func TestTransportIsNotDefault(t *testing.T) {
	if (&Checker{}).apiClient().Transport == http.DefaultTransport {
		t.Fatal("API client 不得复用 http.DefaultTransport")
	}
	if (&Checker{}).downloadClient().Transport == http.DefaultTransport {
		t.Fatal("下载 client 不得复用 http.DefaultTransport")
	}
}
