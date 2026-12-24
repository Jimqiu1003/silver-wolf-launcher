//go:build windows

package update

import (
	"net/url"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// systemProxyURL 读取当前用户的 Windows 系统代理（HKCU ProxyEnable/ProxyServer）。
//
// 只读、不修改任何系统设置。返回 nil 表示未启用或格式不可用，此时请求直连。
func systemProxyURL() *url.URL {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return nil
	}
	raw, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return nil
	}
	return parseWindowsProxyServer(raw, "https")
}

// parseWindowsProxyServer 解析 ProxyServer 的两种常见写法：
//
//	"127.0.0.1:7897"
//	"http=127.0.0.1:7897;https=127.0.0.1:7897;ftp=..."
//
// 只支持 HTTP 代理（Go 的 net/http 对 HTTPS 走 CONNECT）；只有 socks= 时返回 nil。
func parseWindowsProxyServer(raw, forScheme string) *url.URL {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	chosen := ""
	if strings.Contains(s, "=") {
		parts := strings.Split(s, ";")
		byScheme := map[string]string{}
		for _, p := range parts {
			kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
			if len(kv) == 2 {
				byScheme[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
			}
		}
		chosen = byScheme[strings.ToLower(forScheme)]
		if chosen == "" {
			chosen = byScheme["https"]
		}
		if chosen == "" {
			chosen = byScheme["http"]
		}
	} else {
		chosen = s
	}
	if chosen == "" {
		return nil
	}
	if !strings.Contains(chosen, "://") {
		chosen = "http://" + chosen
	}
	u, err := url.Parse(chosen)
	if err != nil || u.Host == "" {
		return nil
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil
	}
	return u
}
