package update

import (
	"net/http"
	"net/url"
	"strings"
)

// GitHub 仓库资产下载的代理策略。
//
// 背景（取舍说明）：
//   - 更新链路刻意不读 HTTP_PROXY / HTTPS_PROXY 环境变量：私服会话会设置
//     HTTP_PROXY 供游戏使用，跟随环境代理会形成「启动器 → 自己的代理」环。
//   - api.github.com 与 github.com 的可达性并不相同：实测某些网络下 API
//     直连正常、github.com 的 release 下载必须走用户已在用的 Windows 系统代理。
//     所以这里只对 GitHub 资产主机读取系统代理（HKCU ProxyEnable/ProxyServer），
//     API 元数据请求（api.github.com）仍然直连。
//   - 资产下载优先直连（见 apply.go 的 downloadClients）；直连传输层失败后才
//     用走系统代理的这条路径。系统代理只在用户自己开启时生效，完全绕开环境变量。
func githubProxyForRequest(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	if !isGitHubAssetHost(req.URL.Hostname()) {
		return nil, nil
	}
	return systemProxyURL(), nil
}

// isGitHubAssetHost 判断主机是否承载 GitHub Release 资产。
//
// github.com 用于释放下载入口（会 302 到 release-assets.githubusercontent.com），
// 两者都需要走同一套代理判定；api.github.com 不在其中（直连）。
func isGitHubAssetHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	return h == "github.com" || strings.HasSuffix(h, ".githubusercontent.com")
}
