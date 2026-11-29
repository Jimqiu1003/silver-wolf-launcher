// SPDX-License-Identifier: MIT
//
// SILVER-WOLF 新增文件（非上游代码）。
// 为 patch-proxy 加一层可观测性：每个请求/隧道产出一条结构化事件，
// 覆盖任务书要求的六项 —— CONNECT Host、TLS 状态、路由匹配结果、
// 上游目标、HTTP 状态、请求耗时。
package patchproxy

import (
	"io"
	"sync/atomic"
	"time"
)

// 路由判定结果。
const (
	// RouteRedirect 命中 redirectDomains，转发到 target（私服）。
	RouteRedirect = "redirect"
	// RoutePassthrough 未命中，按原目标转发（仍可能是 MITM 后的请求）。
	RoutePassthrough = "passthrough"
	// RouteTunnel 未命中的 CONNECT，字节直通、不解密。
	RouteTunnel = "tunnel"
)

// TLS 状态取值。失败时形如 "fail: <原因>"。
const (
	TLSOK     = "ok"     // MITM 握手成功
	TLSPlain  = "plain"  // 明文 HTTP
	TLSOpaque = "opaque" // 隧道，不解密
	TLSFail   = "fail"
)

// tlsFail 拼出 "fail: <原因>"。
func tlsFail(reason string) string { return TLSFail + ": " + reason }

// Event 是一次代理动作的记录。
type Event struct {
	Time     time.Time `json:"t"`
	Method   string    `json:"method"`
	Host     string    `json:"host"`
	SNI      string    `json:"sni,omitempty"`
	Route    string    `json:"route"`
	Upstream string    `json:"upstream"`
	TLS      string    `json:"tls"`
	Status   int       `json:"status,omitempty"`
	Bytes    int64     `json:"bytes"`
	DurMS    int64     `json:"dur_ms"`
}

type observerFn func(Event)

var observer atomic.Pointer[observerFn]

// SetObserver 注册事件回调，传 nil 关闭。
//
// 回调在代理的 goroutine 中同步执行：必须并发安全，不要做阻塞 IO。
func SetObserver(f func(Event)) {
	if f == nil {
		observer.Store(nil)
		return
	}
	of := observerFn(f)
	observer.Store(&of)
}

func report(e Event) {
	if p := observer.Load(); p != nil {
		if f := *p; f != nil {
			f(e)
		}
	}
}

// countWriter 统计写出的字节数，用于回填 Event.Bytes。
type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
