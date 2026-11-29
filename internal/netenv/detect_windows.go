//go:build windows

package netenv

import (
	"net"

	"golang.org/x/sys/windows/registry"
)

// internetSettings 是系统代理所在的注册表位置（与 hsr-launcher 使用的是同一处）。
const internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// Detect 读取本机网卡与系统代理状态，返回环境判定。
//
// 只读取，不修改任何系统设置。读取失败时降级为「未发现」，而不是报错——
// 排障信息缺失不应该阻塞 status 这类只读命令。
func Detect() Report {
	on, addr := systemProxy()
	return analyze(snapshotInterfaces(), on, addr)
}

// snapshotInterfaces 抓取所有网卡的名称、Up 状态与地址。
func snapshotInterfaces() []iface {
	list, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := make([]iface, 0, len(list))
	for _, ni := range list {
		in := iface{
			Name: ni.Name,
			Up:   ni.Flags&net.FlagUp != 0 && ni.Flags&net.FlagLoopback == 0,
		}
		if addrs, err := ni.Addrs(); err == nil {
			for _, a := range addrs {
				switch v := a.(type) {
				case *net.IPNet:
					in.Addrs = append(in.Addrs, v.IP)
				case *net.IPAddr:
					in.Addrs = append(in.Addrs, v.IP)
				}
			}
		}
		out = append(out, in)
	}
	return out
}

// systemProxy 读取 HKCU 下的 ProxyEnable / ProxyServer。
func systemProxy() (on bool, addr string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.QUERY_VALUE)
	if err != nil {
		return false, ""
	}
	defer k.Close()

	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil && v != 0 {
		on = true
	}
	if s, _, err := k.GetStringValue("ProxyServer"); err == nil {
		addr = s
	}
	return on, addr
}
