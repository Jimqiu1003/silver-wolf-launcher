package hsr

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// 应用层就绪探测。
//
// ── 为什么需要它（2026-12-01 真机故障）────────────────────────────
//
// WaitPorts 只看 TCP/UDP 是否 listen。但 March7thHoney 在端口 listen 之后
// 还要加载数据库、Banner、Activity、资源缓存——实测 2.7 秒以上。这段窗口内
// Kestrel 已经在接受连接，却会把到达的请求按 404 回掉，控制台也只写到
// "现在还不可以进入游戏，请等待所有项目加载完成后再试"。
//
// 后果不是"慢"，是"错"：
//   客户端拿到 dispatch 的 404 之后不会无限重试，它会回落到内置的官方地址；
//   而官方游戏服走 UDP，不经过 HTTP 代理，启动器根本拦不住。
//   用户看到的现象就是「私服起来了，但游戏进了官服」。
//
// 实测时间线（session-20261201-211504.log + 服务端输出）：
//   21:15:04 服务端启动
//   21:15:05 端口 listen 就绪 → 启动器据此判定"已就绪"
//   21:15:06 游戏启动
//   21:15:08 服务端才打印"启动完成！用时 2.67s"
//   21:15:10 客户端 dispatch 请求 → 404（服务端日志里没有 query_dispatch 记录）
//
// 所以闸门必须看**应用层能否应答**，而不是端口在不在听。

// dispatchProbePath 是服务端必然实现的公开路由（app.MapGet("/query_dispatch")）。
// 它不需要鉴权、不依赖游戏版本，返回非空 base64 即代表路由与配置都活了。
const dispatchProbePath = "/query_dispatch"

// probeClient 禁掉代理。
//
// 机器上如果配了系统代理，探测请求会被它带走，于是"本地服务端没就绪"会
// 被误判成"网络问题"。这里直连，和 update 包里的 directTransport 同一理由。
var probeClient = &http.Client{
	Transport: &http.Transport{Proxy: nil},
	Timeout:   4 * time.Second,
}

// dispatchAnswers 发一次真实探测。任何一层不满足都算没就绪：
// 连接失败、非 200、body 为空。返回 200 但 body 为空说明路由在、数据还没准备好。
func dispatchAnswers(port int) bool {
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, dispatchProbePath)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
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

// WaitDispatchReady 等到 dispatch 接口真正能应答为止。
//
// 参数 httpPort 只用于拼探测地址；端口未开时探测自然会失败并继续重试，
// 所以它也可以单独用作"端到端可用"判定。
func WaitDispatchReady(ctx context.Context, httpPort int, timeout time.Duration) error {
	if httpPort <= 0 {
		return fmt.Errorf("HTTP 端口未配置（当前 %d），无法确认服务端可用", httpPort)
	}
	return waitUntil(ctx, time.Now().Add(timeout), func() bool {
		return dispatchAnswers(httpPort)
	}, fmt.Sprintf("服务端 dispatch 接口（127.0.0.1:%d%s）", httpPort, dispatchProbePath))
}
