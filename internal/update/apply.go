// Package update —— 下载、校验、暂存。
//
// 与发布渠道无关：这里只关心「一个 zip 的地址、一个校验和清单的地址」，
// 是 GitHub 公开仓、镜像站还是自建服务，对这段代码没有区别。
package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Plan 描述一次更新的取件信息。
type Plan struct {
	Version      string
	AssetURL     string // 更新包（zip）
	AssetName    string // 用于在校验和清单里查
	ChecksumsURL string // checksums.txt
	Notes        string
}

// Staged 是下载并校验完成、可直接用于替换的产物。
type Staged struct {
	Version string
	Dir     string // 解压目录
	Exe     string // 新可执行文件
}

// 单件上限：更新包远小于这个数，超过就不必再读了。
const maxAssetBytes = 256 << 20

// Fetch 下载并校验更新包，解压到 dir/version 下。
//
// **校验和缺失即拒绝**，不提供跳过开关：没有代码签名时，这是唯一能确认
// 「下载到的就是我们发布的」的手段。
func Fetch(ctx context.Context, c *Checker, plan Plan, dir string) (Staged, error) {
	if plan.AssetURL == "" {
		return Staged{}, fmt.Errorf("没有可下载的更新包地址")
	}
	if plan.ChecksumsURL == "" {
		return Staged{}, fmt.Errorf("缺少 checksums.txt 地址；没有校验和就不替换可执行文件")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Staged{}, err
	}

	want, err := c.fetchChecksums(ctx, plan.ChecksumsURL)
	if err != nil {
		return Staged{}, err
	}
	if len(want) == 0 {
		return Staged{}, fmt.Errorf("checksums.txt 是空的，拒绝继续")
	}

	zipPath := filepath.Join(dir, "download.zip")
	got, err := c.download(ctx, plan.AssetURL, zipPath)
	if err != nil {
		return Staged{}, err
	}

	// 校验和清单里的键是文件名。清单里有同名条目就比，没有就是拒绝——
	// 「找不到条目」不能被当成「不需要校验」。
	name := plan.AssetName
	if name == "" {
		name = filepath.Base(plan.AssetURL)
	}
	expected, ok := want[name]
	if !ok {
		return Staged{}, fmt.Errorf("checksums.txt 里没有 %s 的条目，拒绝继续", name)
	}
	if !strings.EqualFold(expected, got) {
		_ = os.Remove(zipPath)
		return Staged{}, fmt.Errorf(
			"校验和与清单不符，已丢弃下载的包\n  期望 %s\n  实际 %s", expected, got)
	}

	dest := filepath.Join(dir, plan.Version)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return Staged{}, err
	}
	exe, err := extractExe(zipPath, dest)
	if err != nil {
		return Staged{}, err
	}
	_ = os.Remove(zipPath)

	return Staged{Version: plan.Version, Dir: dest, Exe: exe}, nil
}

// fetchChecksums 读取 "sha256  filename" 形式的清单。
func (c *Checker) fetchChecksums(ctx context.Context, url string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("取校验和失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("取校验和失败: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return ParseChecksums(string(body)), nil
}

// ParseChecksums 解析 `sha256sum` 格式：每行「64 位十六进制 + 空白 + 文件名」。
//
// 允许空行与注释行（以 # 开头），其余不合格式的行直接跳过——
// 跳过的后果是「找不到条目 → 拒绝」，方向是安全的。
func ParseChecksums(s string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		// 文件名可能带 * 前缀（二进制模式），去掉
		name := strings.TrimPrefix(fields[1], "*")
		out[name] = sum
	}
	return out
}

// download 把 url 下到本地文件，返回其 sha256。
func (c *Checker) download(ctx context.Context, url, dest string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("下载更新包失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载更新包失败: HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxAssetBytes+1))
	if err != nil {
		return "", fmt.Errorf("下载更新包失败: %w", err)
	}
	if n > maxAssetBytes {
		return "", fmt.Errorf("更新包超过 %d 字节上限", maxAssetBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extractExe 从 zip 里取出可执行文件。
func extractExe(zipPath, dest string) (string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("更新包不是合法 zip: %w", err)
	}
	defer r.Close()

	var target *zip.File
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Base(f.Name), "SilverWolf.exe") {
			target = f
			break
		}
	}
	if target == nil {
		return "", fmt.Errorf("更新包里没有 SilverWolf.exe")
	}

	out := filepath.Join(dest, "SilverWolf.exe")
	rc, err := target.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, io.LimitReader(rc, maxAssetBytes)); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}

	if err := verifyPE(out); err != nil {
		return "", err
	}
	return out, nil
}

// verifyPE 做最基本的可执行文件检查：MZ 头。
//
// 这不是安全检查（zip 已由校验和确认），只是防止把一个 0 字节或
// HTML 错误页当成新程序换上去——那会让程序再也起不来。
func verifyPE(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil {
		return fmt.Errorf("新程序文件不完整: %w", err)
	}
	if head[0] != 'M' || head[1] != 'Z' {
		return fmt.Errorf("新程序不是合法的 PE 文件（缺少 MZ 头）")
	}
	return nil
}
