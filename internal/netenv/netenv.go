// Package netenv 负责「本机网络环境是否干净」的判定，以及不受外部代理客户端
// （Clash / mihomo / sing-box 等）影响的出网通道。
//
// # 为什么需要它
//
// 2026-11-29 实测：本机 Clash Verge 同时开着 TUN 模式（auto-route + strict-route）
// 与 global 模式，且 dns-hijack 劫持了 any:53。在这种状态下，任何发往公网地址的
// 连接都会在网络层被 Meta 虚拟网卡抢走，改系统代理、改 hosts、改 WinHTTP 都无效。
//
// 唯一确定不受影响的是 loopback（127.0.0.0/8）：TUN 不路由它，DNS 劫持也碰不到
// 字面量 IP。因此本项目的私服链路被约束成「全程 loopback + 字面量地址」。
//
// # 分工
//
//   - analyze() 是纯函数：输入网卡快照，输出判定。可脱离操作系统单测。
//   - Detect() 只做取证（读网卡、读注册表），把结果交给 analyze。
//   - Direct() 给出显式绕过一切代理的出网 client，供本项目自身请求使用。
package netenv

import (
	"fmt"
	"net"
	"strings"
)

// iface 是判定所需的网卡最小信息，与操作系统解耦，便于表驱动测试。
type iface struct {
	Name  string
	Up    bool
	Addrs []net.IP
}

// tunnelKeywords 命中即认为是隧道/代理虚拟网卡。只做小写子串匹配。
//
// 覆盖 Clash Verge(mihomo) 的 Meta、WireGuard、OpenVPN(TAP)、sing-box、wintun 等
// 常见命名。宁可多报也不漏报：误报的代价只是一句提示，漏报的代价是排障方向全错。
//
// 注意 Go 的 net.Interfaces() 在 Windows 上只给 FriendlyName（"Meta"），不给
// InterfaceDescription（"Meta Tunnel"），所以必须同时收裸名。
var tunnelKeywords = []string{
	"meta tunnel", "meta", "mihomo", "clash", "tun", "tap-", "tap adapter",
	"wintun", "wireguard", "sing-box", "singbox", "tailscale", "zerotier",
}

// cgnatPrefix 是 Meta TUN 默认使用的地址段（198.18.0.0/15，RFC 2544 基准测试段）。
// 网卡名被用户改过时用地址兜底识别。
var cgnat = &net.IPNet{IP: net.IPv4(198, 18, 0, 0), Mask: net.CIDRMask(15, 32)}

// Report 是一次网络环境取证的结论。
type Report struct {
	// Tunnels 列出处于 Up 状态的隧道网卡名。
	Tunnels []string
	// ProxyOn 表示系统代理（HKCU Internet Settings）是否启用。
	ProxyOn bool
	// ProxyAddr 是系统代理地址，未启用时为空。
	ProxyAddr string
}

// TunnelUp 表示存在接管公网流量的隧道网卡。
func (r Report) TunnelUp() bool { return len(r.Tunnels) > 0 }

// MustUseLoopback 表示私服链路必须只用 127.0.0.1 字面量地址。
//
// 只要隧道在，任何对公网域名/IP 的直接访问都可能被劫持；而 loopback 永远不受影响。
func (r Report) MustUseLoopback() bool { return r.TunnelUp() }

// Notes 生成给人看的中文提示，供 CLI 与 UI 直接展示。纯函数。
func (r Report) Notes() []string {
	var out []string

	switch {
	case len(r.Tunnels) == 1:
		out = append(out, fmt.Sprintf(
			"隧道网卡 %s 处于 Up：公网流量会被接管，只有 127.0.0.1 不受影响", r.Tunnels[0]))
	case len(r.Tunnels) > 1:
		out = append(out, fmt.Sprintf(
			"隧道网卡 %s 处于 Up：公网流量会被接管，只有 127.0.0.1 不受影响",
			strings.Join(r.Tunnels, "、")))
	}

	if r.ProxyOn && r.ProxyAddr != "" {
		out = append(out, fmt.Sprintf(
			"系统代理已启用（%s）：本项目自身请求显式绕过，不读 HTTP_PROXY 环境变量", r.ProxyAddr))
	}

	if len(out) == 0 {
		out = append(out, "未检测到代理客户端干扰")
	}
	return out
}

// analyze 由网卡快照与系统代理状态推导结论。纯函数，不触碰操作系统。
//
// sysProxyOn/sysProxyAddr 来自 HKCU\...\Internet Settings 的 ProxyEnable/ProxyServer。
func analyze(ifaces []iface, sysProxyOn bool, sysProxyAddr string) Report {
	r := Report{ProxyOn: sysProxyOn, ProxyAddr: sysProxyAddr}
	if !sysProxyOn {
		r.ProxyAddr = ""
	}

	for _, in := range ifaces {
		if !in.Up || !looksLikeTunnel(in) {
			continue
		}
		r.Tunnels = append(r.Tunnels, in.Name)
	}
	return r
}

// looksLikeTunnel 判断单块网卡是否是隧道/代理虚拟网卡。
func looksLikeTunnel(in iface) bool {
	lower := strings.ToLower(in.Name)
	for _, kw := range tunnelKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	for _, ip := range in.Addrs {
		if v4 := ip.To4(); v4 != nil && cgnat.Contains(v4) {
			return true
		}
	}
	return false
}

// IsLoopbackAddr 判断 "host:port" 或裸 host 是否只指向本机。
//
// 用于在 P2 的代理转发路径上做断言：宁可报错，也不要悄悄把私服流量发向公网。
func IsLoopbackAddr(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
