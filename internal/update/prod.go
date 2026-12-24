package update

import (
	"archive/zip"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// 服务端（March7thHoney）正式服发布的取件与安装。
//
// 与启动器自更新是两条信任链，刻意分开：
//   - 启动器自更新有 Ed25519 签名清单（见 signature.go），因为发布者是我们自己；
//   - 上游服务端没有签名清单，完整性只能依赖 GitHub Releases 的资产摘要
//     （asset.digest，形如 "sha256:..."）与字节数。摘要和资产同源于 GitHub API
//     的 HTTPS 响应，这证明「下载物与 GitHub 上登记的资产一致」，不证明上游
//     发布者身份；上游信任边界本来就在 GitHub 仓库与账号。

// ProdRelease 是上游服务端某个 prod-* 正式服发布里与安装有关的最小信息。
type ProdRelease struct {
	Tag       string    `json:"tag"`
	Version   string    `json:"version"`
	URL       string    `json:"url"`
	Notes     string    `json:"notes"`
	Published time.Time `json:"published"`
	AssetName string    `json:"assetName"`
	AssetURL  string    `json:"assetUrl"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
}

const (
	prodTagPrefix     = "prod-"
	serverAssetName   = "win-x64.zip"
	serverExeName     = "March7thHoney.exe"
	serverDirPrefix   = "March7thHoney-"
	maxServerExtract  = 1 << 30 // 解压后总大小上限：4.8.0 实测约 177 MB
	maxServerZipEntry = 4096
)

type prodReleaseJSON struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool      `json:"draft"`
	Assets      []Asset   `json:"assets"`
}

// LatestProd 查询仓库里版本号最高的 prod-* 正式服发布。
//
// 不能用 /releases/latest：上游把 prod-* 标成了 prerelease（v1.x 是测试服通道），
// /releases/latest 会返回稳定通道的 v1.x 包，对正式服客户端是错的版本。
func (c *Checker) LatestProd(ctx context.Context, repo string) (ProdRelease, error) {
	if strings.TrimSpace(repo) == "" {
		return ProdRelease{}, fmt.Errorf("未配置服务端上游仓库")
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=100", c.apiBase(), repo)
	var list []prodReleaseJSON
	code, err := c.getJSON(ctx, endpoint, &list)
	if err != nil {
		return ProdRelease{}, err
	}
	if code == http.StatusNotFound {
		return ProdRelease{}, fmt.Errorf("%s 无法匿名访问（可能是私有仓库）", repo)
	}
	if code != http.StatusOK {
		return ProdRelease{}, fmt.Errorf("查询 %s 的服务端发布失败: HTTP %d", repo, code)
	}

	var picked *prodReleaseJSON
	var version string
	for i := range list {
		r := &list[i]
		if r.Draft || !strings.HasPrefix(r.TagName, prodTagPrefix) {
			continue
		}
		v := strings.TrimPrefix(r.TagName, prodTagPrefix)
		if !looksLikeVersionNumber(v) {
			continue
		}
		if picked == nil || Compare(v, version) > 0 {
			picked, version = r, v
		}
	}
	if picked == nil {
		return ProdRelease{}, fmt.Errorf("%s 没有找到 prod-* 正式服发布", repo)
	}

	var asset *Asset
	for i := range picked.Assets {
		if strings.EqualFold(picked.Assets[i].Name, serverAssetName) {
			asset = &picked.Assets[i]
			break
		}
	}
	if asset == nil {
		return ProdRelease{}, fmt.Errorf("发布 %s 里没有 %s", picked.TagName, serverAssetName)
	}
	if err := validateProdAssetURL(asset.URL, repo); err != nil {
		return ProdRelease{}, fmt.Errorf("发布 %s 的下载地址不可信: %w", picked.TagName, err)
	}
	if asset.Size <= 0 {
		return ProdRelease{}, fmt.Errorf("发布 %s 没有给出 %s 的大小", picked.TagName, serverAssetName)
	}
	if asset.Size > maxAssetBytes {
		return ProdRelease{}, fmt.Errorf("发布 %s 的 %s 超过大小上限（%d 字节）", picked.TagName, serverAssetName, asset.Size)
	}
	sum, err := parseDigest(asset.Digest)
	if err != nil {
		return ProdRelease{}, fmt.Errorf("发布 %s 的 %s 无法校验: %w", picked.TagName, serverAssetName, err)
	}

	return ProdRelease{
		Tag:       picked.TagName,
		Version:   version,
		URL:       picked.HTMLURL,
		Notes:     picked.Body,
		Published: picked.PublishedAt,
		AssetName: asset.Name,
		AssetURL:  asset.URL,
		Size:      asset.Size,
		SHA256:    sum,
	}, nil
}

// validateProdAssetURL 把下载源限制在 GitHub 本仓库的 releases/download 路径；
// 回环地址只用于测试（与 ValidateSourceURL 的边界一致）。
func validateProdAssetURL(raw, repo string) error {
	if err := ValidateSourceURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	host := strings.ToLower(u.Hostname())
	if host == "127.0.0.1" || host == "localhost" || host == "::1" {
		return nil
	}
	if host != "github.com" {
		return fmt.Errorf("下载地址主机不是 github.com：%s", host)
	}
	if repo != "" {
		prefix := "/" + repo + "/releases/download/"
		if !strings.HasPrefix(u.Path, prefix) {
			return fmt.Errorf("下载地址不属于 %s 的发布：%s", repo, u.Path)
		}
	}
	return nil
}

// parseDigest 解析 GitHub asset.digest：只接受 "sha256:<64 位十六进制>"。
func parseDigest(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("上游发布没有提供 SHA-256 摘要")
	}
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "sha256") {
		return "", fmt.Errorf("不支持的摘要格式 %q", raw)
	}
	sum := strings.ToLower(strings.TrimSpace(parts[1]))
	if len(sum) != 64 {
		return "", fmt.Errorf("SHA-256 摘要长度非法（%d）", len(sum))
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return "", fmt.Errorf("SHA-256 摘要不是十六进制: %v", err)
	}
	return sum, nil
}

func looksLikeVersionNumber(v string) bool {
	if v == "" {
		return false
	}
	digits := 0
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.':
		default:
			return false
		}
	}
	return digits > 0
}

// IsVersionNumber 报告字符串是否只由数字与点组成（版本号的格式约束）。
func IsVersionNumber(v string) bool { return looksLikeVersionNumber(v) }

// DownloadProdRelease 下载服务端 zip，校验字节数与 SHA-256，返回本地 zip 路径。
//
// 大小或摘要不符、下载中断，都会删除半成品并报错；不会留下一个能被误装的包。
// 超时由 ctx 控制（下载 client 没有总超时），调用方负责停滞超时。
func (c *Checker) DownloadProdRelease(ctx context.Context, rel ProdRelease, dir string, progress func(done, total int64)) (string, error) {
	if rel.AssetURL == "" {
		return "", fmt.Errorf("没有可下载的服务端包地址")
	}
	if !looksLikeVersionNumber(rel.Version) {
		return "", fmt.Errorf("服务端版本号非法：%q", rel.Version)
	}
	if rel.Size <= 0 || rel.SHA256 == "" {
		return "", fmt.Errorf("服务端发布缺少大小或 SHA-256 摘要，拒绝下载")
	}
	if err := ValidateSourceURL(rel.AssetURL); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("无法创建服务端更新目录: %w", err)
	}

	tmp := filepath.Join(dir, fmt.Sprintf("march7honey-%s-%d.zip", rel.Version, time.Now().UnixNano()))
	got, size, err := c.download(ctx, rel.AssetURL, tmp, progress)
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if size != rel.Size {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("服务端包大小不符：上游声明 %d 字节，实际 %d 字节，已丢弃", rel.Size, size)
	}
	if !strings.EqualFold(got, rel.SHA256) {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("服务端包 SHA-256 校验失败，已丢弃\n  期望 %s\n  实际 %s", rel.SHA256, got)
	}
	return tmp, nil
}

// InstallServerZip 把已校验的 zip 解压到 <sandbox>/March7thHoney-<version>。
//
// 若目标目录已存在且含 March7thHoney.exe，视为已安装并直接返回（不覆盖：
// 用户可能已经运行过它，里面有 Config.json、数据库和日志）。
// 解压先落到同目录的临时目录，成功后再改名；任何失败都清理临时目录。
func InstallServerZip(zipPath, sandbox, version string) (string, error) {
	if strings.TrimSpace(sandbox) == "" {
		return "", fmt.Errorf("未指定服务端安装目录")
	}
	if !looksLikeVersionNumber(version) {
		return "", fmt.Errorf("服务端版本号非法：%q", version)
	}
	if err := os.MkdirAll(sandbox, 0o755); err != nil {
		return "", fmt.Errorf("无法创建服务端目录: %w", err)
	}

	target := filepath.Join(sandbox, serverDirPrefix+version)
	if info, err := os.Stat(target); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("目标路径已存在但不是目录：%s", target)
		}
		if isRegularFile(filepath.Join(target, serverExeName)) {
			return target, nil
		}
		return "", fmt.Errorf("目标目录已存在但缺少 %s，拒绝覆盖：%s", serverExeName, target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("检查服务端目录失败: %w", err)
	}

	staging, err := os.MkdirTemp(sandbox, ".march7honey-install-"+version+"-")
	if err != nil {
		return "", fmt.Errorf("无法创建解压临时目录: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()

	if err := extractServerZipTo(zipPath, staging); err != nil {
		return "", err
	}
	if !isRegularFile(filepath.Join(staging, serverExeName)) {
		return "", fmt.Errorf("服务端包里没有 %s，拒绝安装", serverExeName)
	}
	if err := os.Rename(staging, target); err != nil {
		return "", fmt.Errorf("无法把服务端放到最终目录 %s: %w", target, err)
	}
	cleanup = false
	return target, nil
}

func extractServerZipTo(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("服务端包不是合法 zip: %w", err)
	}
	defer r.Close()
	if len(r.File) > maxServerZipEntry {
		return fmt.Errorf("服务端包条目过多（%d），超过上限 %d", len(r.File), maxServerZipEntry)
	}

	root := filepath.Clean(dest)
	var total int64
	for _, f := range r.File {
		rel, err := safeZipPath(f.Name)
		if err != nil {
			return fmt.Errorf("服务端包包含不安全路径 %q: %w", f.Name, err)
		}
		if rel == "" {
			continue
		}
		target := filepath.Join(root, rel)
		if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return fmt.Errorf("服务端包路径越界：%q", f.Name)
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("服务端包包含符号链接，拒绝解压：%s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("创建目录失败: %w", err)
			}
			continue
		}
		if !mode.IsRegular() {
			return fmt.Errorf("服务端包包含非常规文件，拒绝解压：%s", f.Name)
		}
		if f.UncompressedSize64 > uint64(maxServerExtract) {
			return fmt.Errorf("服务端包内文件解压后超过上限：%s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("创建目录失败: %w", err)
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("读取压缩包条目失败: %w", err)
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return fmt.Errorf("写入解压文件失败: %w", err)
		}
		remaining := int64(maxServerExtract) - total
		n, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return fmt.Errorf("解压 %s 失败: %w", f.Name, copyErr)
		}
		if n > remaining {
			return fmt.Errorf("服务端包解压后超过上限（%d 字节）", maxServerExtract)
		}
		if closeErr != nil {
			return fmt.Errorf("写入解压文件失败: %w", closeErr)
		}
		total += n
	}
	return nil
}

// safeZipPath 把 zip 条目名转成相对路径；绝对路径、盘符、.. 一律拒绝。
func safeZipPath(name string) (string, error) {
	p := strings.ReplaceAll(name, "\\", "/")
	if p == "" {
		return "", nil
	}
	if strings.HasPrefix(p, "/") {
		return "", errors.New("绝对路径")
	}
	if strings.Contains(p, ":") {
		return "", errors.New("包含盘符或冒号")
	}
	clean := path.Clean(p)
	if clean == "." || clean == "" {
		return "", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("路径穿越")
	}
	return filepath.FromSlash(clean), nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
