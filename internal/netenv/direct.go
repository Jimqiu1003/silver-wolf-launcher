package netenv

import (
	"net"
	"net/http"
	"time"
)

// Direct 返回一个显式绕过所有代理的 HTTP client。
//
// http.Transport.Proxy 为 nil 表示「不使用代理」，与 http.ProxyFromEnvironment
// 相反——后者会读 HTTP_PROXY / HTTPS_PROXY / NO_PROXY。本项目的私服链路自己就会
// 设置这些环境变量供游戏使用，若启动器自身也跟随它们，就会形成
// 「启动器 → 自己的代理 → 再出网」的自我代理环。
//
// 这是「不受 Clash 影响」在代码层最直接的一条：本项目的出网永远直连。
func Direct() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        8,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
	}
}
