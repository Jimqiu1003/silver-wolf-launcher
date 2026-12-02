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
	Time   time.Time `json:"t"`
	Method string    `json:"method"`
	Host   string    `json:"host"`
	SNI    string    `json:"sni,omitempty"`
	// Path / Query 是请求行里的路径与查询串（不含 host）。
	//
	// 没有它们就无法区分两种长得完全一样的 404：
	//   · 服务端还没就绪 → 对任何路径都回 404；
	//   · 请求打错了路径 → 路由不存在回 404。
	// 2026-12-01 的排查就卡在这里：日志只有 host 和状态码，
	// 只能靠"服务端日志里没有 query_dispatch 记录"反推路径没匹配上。
	Path         string `json:"path,omitempty"`
	Query        string `json:"query,omitempty"`
	Route        string `json:"route"`
	Upstream     string `json:"upstream"`
	TLS          string `json:"tls"`
	Status       int    `json:"status,omitempty"`
	LoginRetcode *int   `json:"login_retcode,omitempty"`
	// Error 记录上游请求失败的原因（status==0 时）。
	//
	// 少了它，日志里只有一个 `ok 0`，看不出是 DNS 失败、连接被拒还是 TLS 出错——
	// 2026-12-02 的排查就卡在这个裸 0 上：放行到官方的 security_file 明明该 200，
	// 却只显示 status 0，无法判断卡在哪一层。
	Error  string       `json:"error,omitempty"`
	Bytes  int64        `json:"bytes"`
	DurMS  int64        `json:"dur_ms"`
	Tunnel *TunnelEvent `json:"tunnel,omitempty"`
}

// TunnelEvent describes TCP forwarding. It does not establish TLS success.
type TunnelEvent struct {
	ClientAddr        string `json:"client_addr"`
	UpstreamAddr      string `json:"upstream_addr,omitempty"`
	ClientToUpstream  int64  `json:"client_to_upstream_bytes"`
	UpstreamToClient  int64  `json:"upstream_to_client_bytes"`
	FirstCopyEnd      string `json:"first_copy_end,omitempty"`
	ClientCopyError   string `json:"client_to_upstream_error,omitempty"`
	UpstreamCopyError string `json:"upstream_to_client_error,omitempty"`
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
