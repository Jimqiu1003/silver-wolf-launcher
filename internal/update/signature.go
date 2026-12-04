package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// 更新产物可信边界。
//
// 必须把三件事分开，它们在旧文档里被混为一谈：
//
//	Integrity     —— 文件与某个摘要一致。SHA-256 只能证明这个。
//	Authenticity  —— 这份摘要是谁写的。只有签名能证明。
//	Authorization —— 用户是否允许这次更新。由界面与后端共同决定。
//
// SHA-256 本身不能证明发布者身份：摘要来自同一个不可信通道时，
// 攻击者改包之后把摘要一起改掉即可。所以需要一份**用离线私钥签名的清单**，
// 而验证用的公钥固定在二进制里，不随下载内容变化。

// ManifestSchema 是清单格式版本。字段含义变化时才递增。
const ManifestSchema = 1

// ProductID 是本产品的固定标识，防止把别的项目的清单拿来用。
const ProductID = "silver-wolf-launcher"

// Manifest 是发布方签名的清单。
//
// 签名覆盖的是这份结构体的规范 JSON 字节。字段顺序由结构体定义固定，
// 不依赖 map 的遍历顺序。
type Manifest struct {
	Schema    int    `json:"schema"`
	Product   string `json:"product"`
	Version   string `json:"version"`
	Platform  string `json:"platform"`
	Arch      string `json:"arch"`
	AssetName string `json:"assetName"`
	AssetSize int64  `json:"assetSize"`
	SHA256    string `json:"sha256"`
}

// ErrNoTrustRoot 表示没有配置生产签名公钥。
//
// 这不是「跳过校验」，而是「整个应用更新功能不可用」：
// 没有可信的公钥，任何签名检查都没有意义。
var ErrNoTrustRoot = errors.New("未配置发布签名公钥：应用更新已禁用")

// Trust 描述当前的信任根。
type Trust struct {
	// Keys 是允许的发布者公钥。为空表示未配置。
	Keys []ed25519.PublicKey
	// Note 说明来源（生产固定公钥 / 测试夹具），用于错误信息。
	Note string
}

// Configured 报告是否具备可用的信任根。
func (t Trust) Configured() bool { return len(t.Keys) > 0 }

// productionPublicKeyHex 是生产发布公钥（ed25519，32 字节十六进制）。
//
// 对应私钥只在发布机与 GitHub Actions secret（SW_ED25519_PRIVATE_KEY）里，
// 不进入本仓库、不进构建产物、不被运行时接触。
//
// 改动这把钥匙等于换信任根：已发布的旧版本无法验证新钥签名的清单，
// 因此轮换必须「新版本先内置新旧两把，过渡一个版本后再删旧钥」，
// 见 docs/UPDATE-TRUST.md。
const productionPublicKeyHex = "d9bf9bdda5d2ea327f509e35ee336842952e0ccf111db239c8bc7edf0d2a13fd"

// DefaultTrust 返回编译期确定的信任根。
func DefaultTrust() Trust {
	return trustFromHex(productionPublicKeyHex, "生产公钥")
}

// trustFromHex 解析十六进制公钥。抽出来是为了能测「空」「格式非法」两条路径：
// 配错了必须变成「没有信任根」，而不是悄悄退化成不做校验。
func trustFromHex(raw, source string) Trust {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Trust{Note: "未配置生产签名公钥"}
	}
	b, err := hex.DecodeString(raw)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return Trust{Note: "生产签名公钥格式非法"}
	}
	return Trust{Keys: []ed25519.PublicKey{ed25519.PublicKey(b)}, Note: source}
}

// CanonicalJSON 返回用于签名的规范字节。
func CanonicalJSON(m Manifest) ([]byte, error) {
	return json.Marshal(m)
}

// SignManifest 用私钥签名清单。仅用于发布工具，不在应用运行时调用。
func SignManifest(m Manifest, priv ed25519.PrivateKey) ([]byte, error) {
	raw, err := CanonicalJSON(m)
	if err != nil {
		return nil, err
	}
	return ed25519.Sign(priv, raw), nil
}

// VerifyManifest 校验签名并解析清单。
//
// 只做「签名是否有效 + 格式是否可解析」；与具体下载物的对比由
// MatchAsset 完成，避免把两件事混在一个函数里。
func VerifyManifest(raw, sig []byte, trust Trust) (Manifest, error) {
	if !trust.Configured() {
		return Manifest{}, ErrNoTrustRoot
	}
	if len(sig) != ed25519.SignatureSize {
		return Manifest{}, fmt.Errorf("签名长度非法（%d 字节）", len(sig))
	}

	// 任一公钥验证通过即可（支持密钥轮换时同时保留新旧两把）
	ok := false
	for _, pub := range trust.Keys {
		if ed25519.Verify(pub, raw, sig) {
			ok = true
			break
		}
	}
	if !ok {
		return Manifest{}, fmt.Errorf("签名验证失败：清单不是受信任的发布者签发的")
	}

	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("清单不是合法 JSON: %w", err)
	}
	if err := m.validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func (m Manifest) validate() error {
	if m.Schema != ManifestSchema {
		return fmt.Errorf("清单 schema 不支持：%d", m.Schema)
	}
	if m.Product != ProductID {
		return fmt.Errorf("产品标识不符：%q，期望 %q", m.Product, ProductID)
	}
	if m.Platform != "windows" {
		return fmt.Errorf("平台不符：%q", m.Platform)
	}
	if m.Arch != "amd64" {
		return fmt.Errorf("架构不符：%q", m.Arch)
	}
	if Compare(m.Version, "0.0.0") <= 0 {
		return fmt.Errorf("清单里的版本号非法：%q", m.Version)
	}
	if m.AssetName == "" {
		return fmt.Errorf("清单缺少资产名")
	}
	if m.SHA256 == "" || len(m.SHA256) != 64 {
		return fmt.Errorf("清单里的摘要非法")
	}
	if m.AssetSize <= 0 {
		return fmt.Errorf("清单里的资产大小非法：%d", m.AssetSize)
	}
	return nil
}

// MatchAsset 确认清单描述的就是我们下载到的这个东西。
//
// 逐项比对而不是只看摘要：资产名与大小同样能挡住「拿另一个合法发布顶替」的情况。
func (m Manifest) MatchAsset(assetName string, size int64, sha256 string) error {
	if !strings.EqualFold(m.AssetName, assetName) {
		return fmt.Errorf("清单描述的资产名不符：%q vs %q", m.AssetName, assetName)
	}
	if m.AssetSize != size {
		return fmt.Errorf("清单描述的大小不符：%d vs %d", m.AssetSize, size)
	}
	if !strings.EqualFold(m.SHA256, sha256) {
		return fmt.Errorf("清单描述的摘要不符")
	}
	return nil
}

// DecodeSignature 解析签名文件内容：允许裸二进制或 base64。
//
// 必须先判裸长度再 TrimSpace：签名是随机字节，末尾恰好落在空白字节区间
// （0x09-0x0D、0x20）时，先 trim 会把它截短成非法长度。
func DecodeSignature(b []byte) ([]byte, error) {
	if len(b) == ed25519.SignatureSize {
		return b, nil
	}
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil {
		return nil, fmt.Errorf("签名文件既不是 %d 字节裸数据，也不是合法 base64", ed25519.SignatureSize)
	}
	if len(dec) != ed25519.SignatureSize {
		return nil, fmt.Errorf("签名长度非法（%d 字节）", len(dec))
	}
	return dec, nil
}

// ValidateSourceURL 限制更新来源。
//
// 生产渠道必须 HTTPS。允许明文 http 的唯一情形是本机回环——那是给集成测试用的，
// 不属于生产路径。
func ValidateSourceURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("缺少更新来源地址")
	}
	if !strings.HasPrefix(raw, "https://") {
		if strings.HasPrefix(raw, "http://127.0.0.1") || strings.HasPrefix(raw, "http://localhost") || strings.HasPrefix(raw, "http://[::1]") {
			return nil
		}
		return fmt.Errorf("更新来源必须使用 HTTPS：%s", raw)
	}
	return nil
}
