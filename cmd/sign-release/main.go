// sign-release 为发布包生成签名清单。
//
// 这是发布流程里唯一需要私钥的环节，刻意做成独立工具：
// 私钥不进仓库、不进构建产物、不被应用运行时接触。
//
// 用法：
//
//	go run ./cmd/sign-release -key <私钥文件> -asset dist/SilverWolfLauncher-0.9.0-win-x64.zip -out dist
//
// 私钥文件格式：ed25519 私钥的十六进制（64 字节 = 128 个十六进制字符）
// 或 base64。工具**不会**生成密钥；生成与保管是项目所有者的责任。
//
// 产物：
//
//	manifest.json  —— 清单，含 schema/产品/版本/平台/架构/资产名/大小/SHA-256
//	manifest.sig   —— 对 manifest.json 规范字节的 ed25519 签名（裸 64 字节）
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"silver-wolf-launcher/internal/update"
)

func main() {
	keyPath := flag.String("key", "", "ed25519 私钥文件（必填，工具不会替你生成）")
	assetPath := flag.String("asset", "", "要签名的发布包（zip）")
	version := flag.String("version", "", "版本号，留空则从文件名解析")
	arch := flag.String("arch", "amd64", "目标架构")
	outDir := flag.String("out", "dist", "清单输出目录")
	flag.Parse()

	if err := run(*keyPath, *assetPath, *version, *arch, *outDir); err != nil {
		fmt.Fprintf(os.Stderr, "签名失败: %v\n", err)
		os.Exit(1)
	}
}

func run(keyPath, assetPath, version, arch, outDir string) error {
	if keyPath == "" {
		return fmt.Errorf("必须用 -key 指定私钥文件；本工具不生成密钥")
	}
	if assetPath == "" {
		return fmt.Errorf("必须用 -asset 指定发布包")
	}

	priv, err := loadPrivateKey(keyPath)
	if err != nil {
		return err
	}

	st, err := os.Stat(assetPath)
	if err != nil {
		return fmt.Errorf("发布包不存在: %w", err)
	}
	if st.Size() <= 0 {
		return fmt.Errorf("发布包为空")
	}

	sum, err := fileSHA256(assetPath)
	if err != nil {
		return err
	}

	name := filepath.Base(assetPath)
	if version == "" {
		version = parseVersionFromName(name)
	}
	if version == "" {
		return fmt.Errorf("无法从文件名解析版本号，请用 -version 指定")
	}

	m := update.Manifest{
		Schema:    update.ManifestSchema,
		Product:   update.ProductID,
		Version:   version,
		Platform:  "windows",
		Arch:      arch,
		AssetName: name,
		AssetSize: st.Size(),
		SHA256:    sum,
	}

	raw, err := update.CanonicalJSON(m)
	if err != nil {
		return err
	}
	sig, err := update.SignManifest(m, priv)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "manifest.json"), raw, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "manifest.sig"), sig, 0o644); err != nil {
		return err
	}

	// 立刻用公钥自检一遍：签错了比没签更糟
	pub := priv.Public().(ed25519.PublicKey)
	if _, err := update.VerifyManifest(raw, sig, update.Trust{Keys: []ed25519.PublicKey{pub}}); err != nil {
		return fmt.Errorf("签名自检失败: %w", err)
	}

	fmt.Printf("已签名 %s\n", name)
	fmt.Printf("  版本   %s (%s/%s)\n", version, m.Platform, m.Arch)
	fmt.Printf("  大小   %d 字节\n", m.AssetSize)
	fmt.Printf("  SHA256 %s\n", m.SHA256)
	fmt.Printf("  公钥   %s\n", hex.EncodeToString(pub))
	fmt.Printf("\n把下面这行填进 internal/update/signature.go 的 productionPublicKeyHex 才会启用应用更新：\n  %s\n", hex.EncodeToString(pub))
	return nil
}

func loadPrivateKey(path string) (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读私钥失败: %w", err)
	}
	s := strings.TrimSpace(string(b))

	if raw, err := hex.DecodeString(s); err == nil {
		if len(raw) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(raw), nil
		}
		if len(raw) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(raw), nil
		}
	}
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		if len(raw) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(raw), nil
		}
		if len(raw) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(raw), nil
		}
	}
	return nil, fmt.Errorf("私钥格式无法识别（需要 %d 字节或 %d 字节种子的 hex/base64）",
		ed25519.PrivateKeySize, ed25519.SeedSize)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// parseVersionFromName 从 SilverWolfLauncher-0.9.0-win-x64.zip 里取版本。
func parseVersionFromName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	parts := strings.Split(base, "-")
	if len(parts) < 2 {
		return ""
	}
	v := parts[1]
	if update.Compare(v, "0.0.0") <= 0 {
		return ""
	}
	return v
}
