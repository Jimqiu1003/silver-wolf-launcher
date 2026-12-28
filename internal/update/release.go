package update

import (
	"context"
	"fmt"
	"strings"
)

// LatestReleaseDetail returns the latest published release including its
// assets, without a fallback to tags that have no downloadable artifacts.
func (c *Checker) LatestReleaseDetail(ctx context.Context) (Release, error) {
	if c.Repo == "" {
		return Release{}, fmt.Errorf("未配置上游仓库")
	}
	var rel Release
	code, err := c.getJSON(ctx, fmt.Sprintf("%s/repos/%s/releases/latest", c.apiBase(), c.Repo), &rel)
	if err != nil {
		return Release{}, err
	}
	if code != 200 {
		return Release{}, fmt.Errorf("读取发布信息失败，HTTP %d", code)
	}
	return rel, nil
}

// Asset 是 release 里的一个附件。
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
	// 部分渠道会直接给摘要（GitHub 的 digest 字段），没有就靠 checksums.txt
	Digest string `json:"digest"`
}

// PlanFrom 从 release 信息里挑出更新包与校验和清单。
//
// 挑法刻意保守：
//   - 更新包必须是 .zip
//   - 校验和清单必须存在，名字固定为 checksums.txt
//
// 缺任何一样都返回错误。**不提供「没有校验和也继续」的路径**——
// 校验和只提供完整性（与某个摘要一致），不提供真实性。摘要是随产物一起下载的，
// 两者可以同时被替换。真实性依赖签名清单，见 signature.go。
func PlanFrom(rel Release, version string) (Plan, error) {
	var zipAsset, sumsAsset, manifestAsset, sigAsset *Asset
	for i := range rel.Assets {
		a := &rel.Assets[i]
		switch {
		case strings.EqualFold(a.Name, "checksums.txt"):
			sumsAsset = a
		case strings.EqualFold(a.Name, "manifest.json"):
			manifestAsset = a
		case strings.EqualFold(a.Name, "manifest.sig"):
			sigAsset = a
		case strings.HasSuffix(strings.ToLower(a.Name), ".zip"):
			// 有多个 zip 时取第一个，名字里带版本号的优先
			if zipAsset == nil || strings.Contains(a.Name, version) {
				zipAsset = a
			}
		}
	}

	if zipAsset == nil {
		return Plan{}, fmt.Errorf("发布里没有 .zip 更新包")
	}
	if sumsAsset == nil {
		return Plan{}, fmt.Errorf("发布里没有 checksums.txt，拒绝更新（没有校验和就不替换可执行文件）")
	}

	plan := Plan{
		Version:      version,
		AssetURL:     zipAsset.URL,
		AssetName:    zipAsset.Name,
		ChecksumsURL: sumsAsset.URL,
	}
	if manifestAsset != nil {
		plan.ManifestURL = manifestAsset.URL
	}
	if sigAsset != nil {
		plan.SignatureURL = sigAsset.URL
	}
	return plan, nil
}

// ReleaseDetail 取某个 tag 的完整发布信息（含附件列表）。
func (c *Checker) ReleaseDetail(ctx context.Context, tag string) (Release, error) {
	if c.Repo == "" {
		return Release{}, fmt.Errorf("未配置上游仓库")
	}
	url := fmt.Sprintf("%s/repos/%s/releases/tags/%s", c.apiBase(), c.Repo, tag)
	var out Release
	code, err := c.getJSON(ctx, url, &out)
	if err != nil {
		return Release{}, err
	}
	if code == 404 {
		// 也允许不带 v 前缀的 tag
		alt := tag
		if strings.HasPrefix(alt, "v") {
			alt = strings.TrimPrefix(alt, "v")
		} else {
			alt = "v" + alt
		}
		url = fmt.Sprintf("%s/repos/%s/releases/tags/%s", c.apiBase(), c.Repo, alt)
		code, err = c.getJSON(ctx, url, &out)
		if err != nil {
			return Release{}, err
		}
	}
	if code == 404 {
		return Release{}, fmt.Errorf("上游没有 %s 的发布", tag)
	}
	if code != 200 {
		return Release{}, fmt.Errorf("取发布信息失败: HTTP %d", code)
	}
	return out, nil
}
