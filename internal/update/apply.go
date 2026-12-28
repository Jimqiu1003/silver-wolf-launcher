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
	"time"
)

// Plan 描述一次更新的取件信息。
type Plan struct {
	Version      string
	AssetURL     string // 更新包（zip）
	AssetName    string // 用于在校验和清单里查
	ChecksumsURL string // checksums.txt
	Notes        string

	// 签名清单。配了信任根时这两个必须有，否则视为发布不完整。
	ManifestURL  string
	SignatureURL string
}

// Staged 是下载并校验完成、可直接用于替换的产物。
type Staged struct {
	Version string
	Dir     string // 解压目录
	Exe     string // 新可执行文件
	Record  StagedRecord
}

// FetchOptions 控制下载行为。
type FetchOptions struct {
	// Progress 每写完一块回调一次，total 为 0 表示服务端没给 Content-Length
	Progress func(done, total int64)
	// Arch 目标架构，默认 amd64
	Arch string
}

// 大小上限。下载与解压分开限制：压缩包小不代表解压后也小。
const (
	maxAssetBytes      = 256 << 20 // 256 MiB
	maxExtractedBytes  = 512 << 20 // 512 MiB
	maxStagingAttempts = 3
)

// Fetch 下载并校验更新包。等价于 FetchWith 的零配置版本。
func Fetch(ctx context.Context, c *Checker, plan Plan, dir string) (Staged, error) {
	return FetchWith(ctx, c, plan, dir, FetchOptions{})
}

// FetchWith 下载、校验、解压，并写下可供「应用」步骤使用的记录。
//
// **校验和缺失即拒绝**，不提供跳过开关。
//
// 注意它只提供**完整性**：证明文件与某个摘要一致。摘要若与产物同源，
// 两者可以一起被替换，因此这不构成真实性。真实性由签名清单负责（见 R6-04）。
//
// 暂存放在本次调用独有的临时目录里，结束后无论成败都清理；
// 只有确认新产物可用之后才会动旧的版本目录。
func FetchWith(ctx context.Context, c *Checker, plan Plan, dir string, opt FetchOptions) (Staged, error) {
	if plan.AssetURL == "" {
		return Staged{}, fmt.Errorf("没有可下载的更新包地址")
	}
	if plan.ChecksumsURL == "" {
		return Staged{}, fmt.Errorf("缺少 checksums.txt 地址；没有校验和就不替换可执行文件")
	}
	if plan.Version == "" {
		return Staged{}, fmt.Errorf("更新计划缺少版本号")
	}
	arch := opt.Arch
	if arch == "" {
		arch = "amd64"
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Staged{}, fmt.Errorf("无法创建更新目录: %w", err)
	}

	want, err := c.fetchChecksums(ctx, plan.ChecksumsURL)
	if err != nil {
		return Staged{}, err
	}
	if len(want) == 0 {
		return Staged{}, fmt.Errorf("checksums.txt 是空的，拒绝继续")
	}

	// 每次下载独占一个暂存目录，避免两个任务互相覆盖
	tmpDir := filepath.Join(dir, fmt.Sprintf(".staging-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return Staged{}, fmt.Errorf("无法创建暂存目录: %w", err)
	}
	defer os.RemoveAll(tmpDir) // 成败都清理，不留下半成品

	zipPath := filepath.Join(tmpDir, "download.zip")
	got, size, err := c.download(ctx, plan.AssetURL, zipPath, opt.Progress)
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
		return Staged{}, fmt.Errorf(
			"校验和与清单不符，已丢弃下载的包\n  期望 %s\n  实际 %s", expected, got)
	}

	// 真实性：配了信任根就必须有签名清单，且必须与下载物逐项对上。
	// 没有信任根时下载仍然允许（方便本地联调），但记录不会标记 Signed，
	// 应用步骤会因此拒绝——那正是「未配置生产公钥时应用更新保持禁用」。
	signed := false
	if c.Trust.Configured() {
		if plan.ManifestURL == "" || plan.SignatureURL == "" {
			return Staged{}, fmt.Errorf("已配置发布签名公钥，但这次发布没有 manifest.json / manifest.sig，拒绝继续")
		}
		mraw, err := c.fetchBytes(ctx, plan.ManifestURL, 1<<20)
		if err != nil {
			return Staged{}, err
		}
		sraw, err := c.fetchBytes(ctx, plan.SignatureURL, 8<<10)
		if err != nil {
			return Staged{}, err
		}
		sig, err := DecodeSignature(sraw)
		if err != nil {
			return Staged{}, err
		}
		m, err := VerifyManifest(mraw, sig, c.Trust)
		if err != nil {
			return Staged{}, err
		}
		if err := m.MatchAsset(name, size, got); err != nil {
			return Staged{}, fmt.Errorf("签名清单与下载物不符: %w", err)
		}
		if Compare(m.Version, plan.Version) != 0 {
			return Staged{}, fmt.Errorf("签名清单版本（%s）与更新目标（%s）不一致", m.Version, plan.Version)
		}
		signed = true
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := os.MkdirAll(extractDir, 0o700); err != nil {
		return Staged{}, err
	}
	exePath, exeHash, err := extractExe(zipPath, extractDir)
	if err != nil {
		return Staged{}, err
	}
	if err := verifyExecutable(exePath, arch); err != nil {
		return Staged{}, fmt.Errorf("更新包里的程序不可用: %w", err)
	}

	// 到这里新产物已确认可用，才允许动旧的版本目录。
	dest := filepath.Join(dir, plan.Version)
	if err := replaceDir(extractDir, dest); err != nil {
		return Staged{}, err
	}

	finalExe := filepath.Join(dest, filepath.Base(exePath))
	rec := StagedRecord{
		Version:   plan.Version,
		AssetName: name,
		SHA256:    got,
		ExePath:   finalExe,
		ExeSHA256: exeHash,
		Size:      size,
		Verified:  true,
		Signed:    signed,
		CreatedAt: time.Now(),
	}
	if err := WriteRecord(dest, rec); err != nil {
		return Staged{}, fmt.Errorf("写入下载记录失败: %w", err)
	}

	return Staged{Version: plan.Version, Dir: dest, Exe: finalExe, Record: rec}, nil
}

// replaceDir 用 src 替换 dst。先删 dst 再改名；调用方必须确保 src 已验证可用。
func replaceDir(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return fmt.Errorf("无法清理旧的版本目录: %w", err)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("无法把新版本放到最终位置: %w", err)
	}
	return nil
}

// fetchBytes 取一个有大小上限的小文件（清单、签名）。
func (c *Checker) fetchBytes(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.apiClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取 %s 失败: %w", filepath.Base(url), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取 %s 失败: HTTP %d", filepath.Base(url), resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s 超过大小上限", filepath.Base(url))
	}
	return b, nil
}

// fetchChecksums 读取 "sha256  filename" 形式的清单。
func (c *Checker) fetchChecksums(ctx context.Context, url string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := c.apiClient().Do(req)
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

// downloadClients 返回下载尝试顺序：直连优先，其次（仅当用户启用了 Windows
// 系统代理时）走系统代理的 client。注入的 Client 只尝试一次。
//
// 实测两种网络都存在：有时 github.com 直连不可达而代理可用，有时直连正常、
// 代理极慢且中途断连。所以不在列表里死选一条，而是失败后换路。
func (c *Checker) downloadClients() []*http.Client {
	if c.Client != nil {
		return []*http.Client{c.Client}
	}
	out := []*http.Client{{Transport: directTransport()}}
	if systemProxyURL() != nil {
		out = append(out, &http.Client{Transport: updateTransport()})
	}
	return out
}

// download 把 url 下到本地文件，返回 sha256 与字节数。
//
// 使用下载专用 client：它没有总超时（大文件必然超过任何固定值），
// 由调用方的 ctx 控制整体时长，另设连接与响应头超时防止卡死。
// 只在传输层失败（连不上、握手超时、半途断开）时换下一条路；HTTP 4xx 不重试。
func (c *Checker) download(ctx context.Context, url, dest string, progress func(int64, int64)) (string, int64, error) {
	clients := c.downloadClients()
	var lastErr error
	for i, cl := range clients {
		sum, n, retry, err := c.downloadOnce(ctx, cl, url, dest, progress)
		if err == nil {
			return sum, n, nil
		}
		_ = os.Remove(dest)
		lastErr = err
		if !retry || ctx.Err() != nil {
			return "", 0, err
		}
		if i == len(clients)-1 {
			return "", 0, err
		}
	}
	return "", 0, lastErr
}

func (c *Checker) downloadOnce(ctx context.Context, cl *http.Client, url, dest string, progress func(int64, int64)) (string, int64, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", 0, false, err
	}
	req.Header.Set("User-Agent", "silver-wolf-launcher/"+c.Current)

	resp, err := cl.Do(req)
	if err != nil {
		return "", 0, true, fmt.Errorf("下载更新包失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, resp.StatusCode >= 500, fmt.Errorf("下载更新包失败: HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	if total > maxAssetBytes {
		return "", 0, false, fmt.Errorf("更新包声明大小超过上限（%d 字节）", total)
	}

	f, err := os.Create(dest)
	if err != nil {
		return "", 0, false, err
	}

	h := sha256.New()
	var writer io.Writer = io.MultiWriter(f, h)
	if progress != nil {
		writer = io.MultiWriter(f, h, &progressWriter{fn: progress, total: total})
	}

	n, copyErr := io.Copy(writer, io.LimitReader(resp.Body, maxAssetBytes+1))
	if copyErr != nil {
		_ = f.Close()
		return "", 0, true, fmt.Errorf("下载更新包失败: %w", copyErr)
	}
	if n > maxAssetBytes {
		_ = f.Close()
		return "", 0, false, fmt.Errorf("更新包超过 %d 字节上限", maxAssetBytes)
	}
	// 声明长度与实际不一致：按不完整处理，换下一条路重试。
	if total >= 0 && n != total {
		_ = f.Close()
		return "", 0, true, fmt.Errorf("下载不完整：声明 %d 字节，实际 %d 字节", total, n)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", 0, false, err
	}
	if err := f.Close(); err != nil {
		return "", 0, false, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, false, nil
}

type progressWriter struct {
	fn    func(done, total int64)
	total int64
	done  int64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	p.fn(p.done, p.total)
	return len(b), nil
}

// extractExe 从 zip 里取出可执行文件，返回路径与自身 sha256。
func extractExe(zipPath, dest string) (string, string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", "", fmt.Errorf("更新包不是合法 zip: %w", err)
	}
	defer r.Close()

	var target *zip.File
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if strings.EqualFold(base, "SilverWolf.exe") {
			if target != nil {
				return "", "", fmt.Errorf("更新包里有多个 SilverWolf.exe，拒绝猜测")
			}
			target = f
		}
	}
	if target == nil {
		return "", "", fmt.Errorf("更新包里没有 SilverWolf.exe")
	}
	if target.UncompressedSize64 > maxExtractedBytes {
		return "", "", fmt.Errorf("包内程序解压后超过上限（%d 字节）", target.UncompressedSize64)
	}

	out := filepath.Join(dest, "SilverWolf.exe")
	rc, err := target.Open()
	if err != nil {
		return "", "", err
	}
	defer rc.Close()

	f, err := os.Create(out)
	if err != nil {
		return "", "", err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(rc, maxExtractedBytes+1))
	if err != nil {
		return "", "", err
	}
	if n > maxExtractedBytes {
		return "", "", fmt.Errorf("包内程序超过解压上限")
	}
	if err := f.Sync(); err != nil {
		return "", "", err
	}
	return out, hex.EncodeToString(h.Sum(nil)), nil
}
