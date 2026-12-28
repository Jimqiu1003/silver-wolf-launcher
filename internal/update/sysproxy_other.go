//go:build !windows

package update

import "net/url"

// systemProxyURL 在非 Windows 上不读取系统代理，保持直连。
func systemProxyURL() *url.URL { return nil }
