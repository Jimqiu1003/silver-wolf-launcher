package hsr

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// 接口就绪不代表资源加载完成，更不能作为客户端已连接的证据。
// 对本次启动的服务端，session 还会单独等待它报告初始化完成。
// dispatchProbePath 是服务端必然实现的公开路由（app.MapGet("/query_dispatch")）。
// 它不需要鉴权、不依赖游戏版本，返回非空 base64 即代表路由与配置都活了。
const dispatchProbePath = "/query_dispatch"

// probeClient 禁掉代理。
//
// 机器上如果配了系统代理，探测请求会被它带走，于是"本地服务端没就绪"会
// 被误判成"网络问题"。这里直连，和 update 包里的 directTransport 同一理由。
var probeClient = &http.Client{
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Timeout:       4 * time.Second,
}

// dispatchAnswers 发一次真实探测。任何一层不满足都算没就绪：
// 连接失败、非 200、body 为空。返回 200 但 body 为空说明路由在、数据还没准备好。
func dispatchAnswers(ctx context.Context, port int) bool {
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, dispatchProbePath)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := probeClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	// 只要一个字节就能证明"有内容"，不必读完整。
	buf := make([]byte, 1)
	n, _ := io.ReadFull(resp.Body, buf)
	return n > 0
}

// WaitDispatchReady 只检验本机服务端接口，禁止跟随重定向。
func WaitDispatchReady(ctx context.Context, httpPort int, timeout time.Duration) error {
	if httpPort <= 0 || httpPort > 65535 {
		return fmt.Errorf("HTTP 端口未配置（当前 %d），无法确认服务端可用", httpPort)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return waitUntil(ctx, time.Now().Add(timeout), func() bool {
		return dispatchAnswers(ctx, httpPort)
	}, fmt.Sprintf("服务端 dispatch 接口（127.0.0.1:%d%s）", httpPort, dispatchProbePath))
}
