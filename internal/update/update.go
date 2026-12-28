// Package update 负责「有没有新版本」这件事。
//
// 本阶段只做检测：查询 GitHub Releases，和当前版本比对，把结论缓存下来。
// 下载、校验、替换属于下一阶段，刻意分开——检测是可以随时关闭的功能，
// 替换二进制则不可逆。
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Status 是一次检查的结论，也是缓存的内容。
type Status struct {
	CheckedAt time.Time `json:"checkedAt"`
	Current   string    `json:"current"`
	Latest    string    `json:"latest"`
	Available bool      `json:"available"`
	URL       string    `json:"url"`
	Notes     string    `json:"notes"`
	Error     string    `json:"error"`

	// Channel 说明版本号是从哪来的：
	//   "release" —— 有可下载的 Release（有资产，能装）
	//   "tag"     —— 只有 git tag（知道有新版，但没有可下载的东西）
	//   ""        —— 未知
	// 两者不能混：只有 tag 时界面不该提供「下载」。
	Channel string `json:"channel"`
}

// Release 是从 GitHub Releases API 里取出的最小子集。
type Release struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []Asset   `json:"assets"`
}

// Checker 按需查询上游版本，并把结论缓存在磁盘上。
//
// 缓存是必需的：GitHub 匿名 API 每小时只有 60 次额度，
// 而界面会反复问「现在是什么状态」。
type Checker struct {
	Repo    string        // owner/repo
	Current string        // 本程序版本，如 0.7.1
	Cache   string        // 缓存文件路径
	TTL     time.Duration // 缓存有效期
	Client  *http.Client
	APIBase string // 便于测试替换，默认 https://api.github.com
	// Trust 是发布签名信任根。零值表示未配置 → 应用更新禁用。
	Trust Trust
}

const defaultTTL = 6 * time.Hour

func (c *Checker) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return defaultTTL
}

// client 返回元数据查询用的 client。保留这个名字是为了不动已有的调用点。
func (c *Checker) client() *http.Client { return c.apiClient() }

// apiClient 用于 API 元数据查询：响应很小，10 秒总超时足够。
func (c *Checker) apiClient() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	// 必须显式给 Transport：http.Client{} 的零值会退到 http.DefaultTransport，
	// 而 DefaultTransport 的 Proxy 是 ProxyFromEnvironment——即读取 HTTP_PROXY。
	// 更新链路不读环境代理；仅 GitHub 资产下载允许在用户启用 Windows 系统代理时走它，
	// 见 transport.go 的说明。
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: updateTransport(),
	}
}

// directTransport 返回一个**不使用任何代理**的 Transport（更新 client 的基础实现）。
//
// 零值 http.Transport 的 Proxy 为 nil 也等同于「不用代理」，这里显式写出并加注释，
// 让刻意不用代理成为可读意图，而不是依赖零值语义。API 元数据请求走的是
// updateTransport 里 Proxy 判定返回 nil 的那条路径，因此始终直连。
func directTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 5 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	}
}

// updateTransport 是更新 client 使用的 Transport：默认直连，
// 只有 GitHub 资产主机（github.com / *.githubusercontent.com）在用户启用了
// Windows 系统代理时走系统代理；api.github.com 与其它主机保持直连。
// 不读 HTTP_PROXY/HTTPS_PROXY 环境变量（避免启动器自己的代理环），
// 同时解决部分网络下 github.com 直连不可达、API 直连正常的问题。
func updateTransport() *http.Transport {
	t := directTransport()
	t.Proxy = githubProxyForRequest
	return t
}

// downloadClient 用于更新包下载。
//
// **不能设总超时**：一个 10 秒的总超时会覆盖调用方给的 5 分钟下载上下文，
// 于是任何稍大的包必然失败（R6-05 的原始缺陷）。
// 这里只设「卡住就放弃」的那几个环节，整体时长由 ctx 决定。
func (c *Checker) downloadClient() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Transport: updateTransport()}
}

func (c *Checker) apiBase() string {
	if c.APIBase != "" {
		return c.APIBase
	}
	return "https://api.github.com"
}

// Cached 只读缓存，绝不发起网络请求。
//
// 界面每两秒刷新一次快照，走的必须是这条路——否则就是在轮询路径上做网络 I/O。
func (c *Checker) Cached() Status {
	st, err := c.readCache()
	if err != nil {
		return Status{Current: c.Current}
	}
	st.Current = c.Current
	return st
}

// Refresh 无视缓存直接查询，失败时把错误写进 Status 而不是丢弃缓存。
func (c *Checker) Refresh(ctx context.Context) Status {
	st, err := c.fetch(ctx)
	if err != nil {
		// 保留上一次的成功结论，只更新错误，避免「网络抖一下就说没新版」
		prev, cacheErr := c.readCache()
		if cacheErr != nil {
			prev = Status{Current: c.Current}
		}
		prev.Error = err.Error()
		prev.CheckedAt = time.Now()
		return prev
	}
	_ = c.writeCache(st)
	return st
}

// Status 返回缓存；缓存过期时顺手刷新一次。
func (c *Checker) Status(ctx context.Context) Status {
	st, err := c.readCache()
	if err == nil && time.Since(st.CheckedAt) < c.ttl() {
		st.Current = c.Current
		return st
	}
	return c.Refresh(ctx)
}

func (c *Checker) fetch(ctx context.Context) (Status, error) {
	if c.Repo == "" {
		return Status{}, errors.New("未配置上游仓库")
	}
	url := fmt.Sprintf("%s/repos/%s/releases/latest", c.apiBase(), c.Repo)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Status{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.client().Do(req)
	if err != nil {
		return Status{}, fmt.Errorf("查询上游版本失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		// 两种可能：仓库还没发过 Release，或者仓库是私有的。
		// 前者退到 tags 还能拿到版本号；后者 tags 也会 404 —— 那时必须明确报错，
		// 不能静默当作「没有新版」，否则用户永远看不到「检查根本用不了」。
		return c.fetchFromTags(ctx)
	}
	if resp.StatusCode != http.StatusOK {
		return Status{}, fmt.Errorf("查询上游版本失败: HTTP %d", resp.StatusCode)
	}

	var rel Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return Status{}, fmt.Errorf("解析上游版本失败: %w", err)
	}

	latest := strings.TrimPrefix(rel.TagName, "v")
	return Status{
		CheckedAt: time.Now(),
		Current:   c.Current,
		Latest:    latest,
		Available: Compare(latest, c.Current) > 0,
		Channel:   "release",
		URL:       rel.HTMLURL,
		Notes:     firstLines(rel.Body, 6),
	}, nil
}

// fetchFromTags 在没有 Release 时退到 git tag 列表取最高版本。
//
// 这条路径只解决「版本号是多少」，解决不了「下载哪个文件」：
// tag 没有资产。真正的发版仍然需要创建 GitHub Release。
func (c *Checker) fetchFromTags(ctx context.Context) (Status, error) {
	url := fmt.Sprintf("%s/repos/%s/tags?per_page=100", c.apiBase(), c.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Status{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.client().Do(req)
	if err != nil {
		return Status{}, fmt.Errorf("查询上游 tag 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Status{}, fmt.Errorf(
			"上游仓库无法匿名访问（可能是私有仓库）：%s。\n"+
				"  更新检查需要仓库公开，或改用其他发布渠道", c.Repo)
	}
	if resp.StatusCode != http.StatusOK {
		return Status{}, fmt.Errorf("查询上游 tag 失败: HTTP %d", resp.StatusCode)
	}

	var tags []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return Status{}, fmt.Errorf("解析上游 tag 失败: %w", err)
	}

	best := ""
	for _, t := range tags {
		v := strings.TrimPrefix(t.Name, "v")
		if best == "" || Compare(v, best) > 0 {
			best = v
		}
	}
	return Status{
		CheckedAt: time.Now(),
		Current:   c.Current,
		Latest:    best,
		Available: Compare(best, c.Current) > 0,
		Channel:   "tag",
		URL:       fmt.Sprintf("https://github.com/%s/tags", c.Repo),
	}, nil
}

func (c *Checker) readCache() (Status, error) {
	if c.Cache == "" {
		return Status{}, errors.New("未配置缓存路径")
	}
	data, err := os.ReadFile(c.Cache)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := json.Unmarshal(data, &st); err != nil {
		return Status{}, err
	}
	return st, nil
}

func (c *Checker) writeCache(st Status) error {
	if c.Cache == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.Cache), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.Cache + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	_ = os.Remove(c.Cache)
	return os.Rename(tmp, c.Cache)
}

// Compare 比较两个版本号：a > b 返回 1，a < b 返回 -1，相等返回 0。
//
// 只按点分段做数值比较，不处理预发布后缀（-rc1 之类会被忽略）。
// 本项目的 tag 一直是纯 x.y.z，够用；真需要时再换完整实现。
func Compare(a, b string) int {
	as := splitVersion(a)
	bs := splitVersion(b)
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(as) {
			av = as[i]
		}
		if i < len(bs) {
			bv = bs[i]
		}
		if av != bv {
			if av > bv {
				return 1
			}
			return -1
		}
	}
	return 0
}

func splitVersion(v string) []int {
	v = strings.TrimSpace(v)

	// 先丢掉**前缀**：v1.2.3 / prod-4.7.0 / release-2.0 都要能解析。
	//
	// 顺序很重要。早期实现先按 "-" 截断后缀，于是 "prod-4.7.0" 在第一个连字符处
	// 被切成 "prod"，Atoi 失败按 0 处理，结果 prod-4.7.0 与 prod-4.6.0 都变成 [0]，
	// 比较结果相等——March7thHoney 的 prod-* 通道会因此永远"已是最新"。
	// 因此必须先定位第一个数字，再从那里开始解析。
	if i := strings.IndexFunc(v, func(r rune) bool { return r >= '0' && r <= '9' }); i > 0 {
		v = v[i:]
	}

	// 再丢掉预发布/构建后缀（4.7.0-rc1 / 4.7.0+abc）
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			// 非数字段按 0 处理，避免把 "1.2.beta" 判成比 "1.2.0" 大
			out = append(out, 0)
			continue
		}
		out = append(out, n)
	}
	return out
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	// 去掉 markdown 标题符号，界面上不需要
	for i := range lines {
		lines[i] = strings.TrimSpace(strings.TrimLeft(lines[i], "#"))
	}
	return strings.Join(lines, "\n")
}
