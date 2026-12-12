// Package netenv 提供网络环境快照和启动器自身使用的直连客户端。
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
	ProxyOn      bool
	ProxyUnknown bool
	// ProxyAddr 是系统代理地址，未启用时为空。
	ProxyAddr string
}

// TunnelUp 表示发现疑似隧道网卡，无法由此得知具体连接的去向。
func (r Report) TunnelUp() bool { return len(r.Tunnels) > 0 }

// Notes 生成给人看的中文提示，供 CLI 与 UI 直接展示。纯函数。
//
// 注意：这里只描述「外部环境现在是什么样」，不推导私服链路该怎么做。
// 「私服链路只用 loopback 字面量地址」是本项目的固有约束（见 ADR-006），
// 与环境无关——环境变化只改变理由，不改变结论。
func (r Report) Notes() []string {
	var out []string

	if len(r.Tunnels) > 0 {
		out = append(out, fmt.Sprintf("检测到活动的疑似隧道网卡 %s，是否影响游戏取决于实际路由", strings.Join(r.Tunnels, "、")))
	}
	if r.ProxyUnknown {
		out = append(out, "无法读取 Windows 系统代理开关")
	} else if r.ProxyOn && r.ProxyAddr != "" {
		out = append(out, fmt.Sprintf("系统代理指向 %s，启动器的本地探测走直连。游戏连接请看本次私服记录", r.ProxyAddr))
	} else if r.ProxyOn {
		out = append(out, "系统代理已启用，未读取到固定地址")
	}
	if len(out) == 0 {
		out = append(out, "未检测到启用的系统代理或已知隧道网卡")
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
