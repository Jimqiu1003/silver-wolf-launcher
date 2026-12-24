package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Latest 是某个仓库最新发布的摘要，不做版本比较。
//
// 外部组件（服务端、SRMI）的本地版本来源各不相同：
// 服务端是带 commit hash 的 ProductVersion，SRMI 是文件版本号。
// 把「怎么比」留给他们各自的调用方，这里只负责把上游有什么说清楚。
type Latest struct {
	Repo      string    `json:"repo"`
	Tag       string    `json:"tag"`
	Commit    string    `json:"commit"` // release 的 target_commitish
	URL       string    `json:"url"`
	Published time.Time `json:"published"`
}

// ComponentCache 是多个仓库的查询结果缓存。
//
// 与自更新检查分开存：那个只有一个仓库且参与版本判定，这个是「顺便看一眼上游」，
// 失败与过期都不该影响自更新。
type ComponentCache struct {
	CheckedAt time.Time         `json:"checkedAt"`
	ByRepo    map[string]Latest `json:"byRepo"`
	Errors    map[string]string `json:"errors"`
}

// ReadComponentCache 只读缓存，不发起网络请求。
func (c *Checker) ReadComponentCache() ComponentCache {
	if c.Cache == "" {
		return ComponentCache{ByRepo: map[string]Latest{}, Errors: map[string]string{}}
	}
	data, err := os.ReadFile(componentCachePath(c.Cache))
	if err != nil {
		return ComponentCache{ByRepo: map[string]Latest{}, Errors: map[string]string{}}
	}
	var cc ComponentCache
	if err := json.Unmarshal(data, &cc); err != nil {
		return ComponentCache{ByRepo: map[string]Latest{}, Errors: map[string]string{}}
	}
	if cc.ByRepo == nil {
		cc.ByRepo = map[string]Latest{}
	}
	if cc.Errors == nil {
		cc.Errors = map[string]string{}
	}
	return cc
}

// RefreshComponents 逐个仓库查询最新发布，结果写入缓存。
//
// repos 里的空字符串会被跳过（比如没有配置上游的外部组件）。
// 单个仓库失败不影响其他仓库——错误按仓库记录。
func (c *Checker) RefreshComponents(ctx context.Context, repos []string) ComponentCache {
	return c.RefreshComponentsWith(ctx, repos, nil)
}

// RefreshComponentsWith 同 RefreshComponents，但 prod 里的仓库走 prod-* 正式服通道。
//
// March7thHoney 同时发 prod-*（正式服）与 v1.x（测试服）两条线；
// /releases/latest 会挑到非 prerelease 的 v1.x，对正式服客户端是错的包。
func (c *Checker) RefreshComponentsWith(ctx context.Context, repos []string, prod map[string]bool) ComponentCache {
	cc := ComponentCache{
		CheckedAt: time.Now(),
		ByRepo:    map[string]Latest{},
		Errors:    map[string]string{},
	}
	for _, repo := range repos {
		if strings.TrimSpace(repo) == "" {
			continue
		}
		var lt Latest
		var err error
		if prod[repo] {
			var rel ProdRelease
			rel, err = c.LatestProd(ctx, repo)
			if err == nil {
				lt = Latest{Repo: repo, Tag: rel.Version, URL: rel.URL, Published: rel.Published}
			}
		} else {
			lt, err = c.LatestRelease(ctx, repo)
		}
		if err != nil {
			cc.Errors[repo] = err.Error()
			continue
		}
		cc.ByRepo[repo] = lt
	}
	c.writeComponentCache(cc)
	return cc
}

// LatestRelease 查询一个仓库的最新发布。
//
// 先试 release，再退到 tag：外部项目有的发 Release、有的只打 tag。
func (c *Checker) LatestRelease(ctx context.Context, repo string) (Latest, error) {
	lt := Latest{Repo: repo}

	rel, code, err := c.getRelease(ctx, repo)
	if err != nil {
		return lt, err
	}
	if code == http.StatusOK {
		lt.Tag = strings.TrimPrefix(rel.TagName, "v")
		lt.Commit = rel.TargetCommitish
		lt.URL = rel.HTMLURL
		lt.Published = rel.PublishedAt
		return lt, nil
	}
	if code != http.StatusNotFound {
		return lt, fmt.Errorf("查询 %s 失败: HTTP %d", repo, code)
	}

	// 没有 Release：退到 tags
	tags, code, err := c.getTags(ctx, repo)
	if err != nil {
		return lt, err
	}
	if code == http.StatusNotFound {
		return lt, fmt.Errorf("%s 无法匿名访问（可能是私有仓库）", repo)
	}
	if code != http.StatusOK {
		return lt, fmt.Errorf("查询 %s 的 tag 失败: HTTP %d", repo, code)
	}
	best := ""
	for _, t := range tags {
		v := strings.TrimPrefix(t.Name, "v")
		if best == "" || Compare(v, best) > 0 {
			best = v
		}
	}
	if best == "" {
		return lt, fmt.Errorf("%s 没有可识别的版本 tag", repo)
	}
	lt.Tag = best
	lt.URL = fmt.Sprintf("https://github.com/%s/tags", repo)
	return lt, nil
}

type releaseJSON struct {
	TagName         string    `json:"tag_name"`
	TargetCommitish string    `json:"target_commitish"`
	HTMLURL         string    `json:"html_url"`
	PublishedAt     time.Time `json:"published_at"`
}

type tagJSON struct {
	Name string `json:"name"`
}

func (c *Checker) getRelease(ctx context.Context, repo string) (releaseJSON, int, error) {
	var out releaseJSON
	code, err := c.getJSON(ctx, fmt.Sprintf("%s/repos/%s/releases/latest", c.apiBase(), repo), &out)
	return out, code, err
}

func (c *Checker) getTags(ctx context.Context, repo string) ([]tagJSON, int, error) {
	var out []tagJSON
	code, err := c.getJSON(ctx, fmt.Sprintf("%s/repos/%s/tags?per_page=100", c.apiBase(), repo), &out)
	return out, code, err
}

func (c *Checker) getJSON(ctx context.Context, url string, dst any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.client().Do(req)
	if err != nil {
		return 0, fmt.Errorf("请求 %s 失败: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return resp.StatusCode, fmt.Errorf("解析 %s 失败: %w", url, err)
	}
	return resp.StatusCode, nil
}

func (c *Checker) writeComponentCache(cc ComponentCache) {
	if c.Cache == "" {
		return
	}
	path := componentCachePath(c.Cache)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(cc, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Remove(path)
	_ = os.Rename(tmp, path)
}

func componentCachePath(updateCache string) string {
	return strings.TrimSuffix(updateCache, ".json") + "-components.json"
}
