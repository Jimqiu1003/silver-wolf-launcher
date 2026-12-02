package update

import (
	"net/http"
	"testing"
)

// ADR-006 / ADR-011：更新链路的请求必须直连，不跟随环境代理。
//
// 断言方式说明：这里检查 Transport.Proxy 是否为 nil，而不是"设了 HTTP_PROXY 还能不能通"。
// 后者在最常见的环境（代理地址不可达）下也能通过——因为 Go 对 localhost 不走代理，
// 而测试服务器就在 localhost。只有结构断言能真正证明"我们没有读取环境代理"。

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

func TestAPIClientDoesNotUseEnvProxy(t *testing.T) {
	c := (&Checker{}).apiClient()
	tr := transportOf(t, c)
	if tr.Proxy != nil {
		t.Fatalf("API client 不得使用代理（Proxy 应为 nil），当前不为 nil")
	}
	if c.Timeout == 0 {
		t.Fatal("API client 应有总超时（原缺陷是缺失或过长）")
	}
}

func TestDownloadClientDoesNotUseEnvProxy(t *testing.T) {
	c := (&Checker{}).downloadClient()
	tr := transportOf(t, c)
	if tr.Proxy != nil {
		t.Fatalf("下载 client 不得使用代理（Proxy 应为 nil），当前不为 nil")
	}
	// R6-05 的修复不能被回退：下载不能有总超时
	if c.Timeout != 0 {
		t.Fatalf("下载 client 不得设总超时（会截断调用方的 ctx），当前 %v", c.Timeout)
	}
}

// 注入的 Client 必须被原样使用（测试与自定义场景依赖这一点）。
func TestInjectedClientIsRespected(t *testing.T) {
	custom := &http.Client{}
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
