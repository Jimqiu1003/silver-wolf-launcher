// Package xxmi 只读地解析 XXMI Launcher 的配置。
//
// 许可边界：XXMI Launcher 是 GPL-3.0，本项目**不复制其实现**。
// 这里做的是"读一个 JSON 配置文件"，属于行为对接，不构成衍生作品。
// 我们不链接它的代码、不修改它的安装目录（写入路径由 ADR-012 的受控流程单独约束）。
//
// 决策依据：docs/adr/ADR-012-xxmi-importer-authority.md
package xxmi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrConfigMissing 表示 XXMI 配置文件不存在。
//
// 与"配置损坏"分开：前者是用户没装 XXMI（可选状态），
// 后者是需要用户干预的故障。两者都不允许回退到缓存，但措辞不同。
var ErrConfigMissing = errors.New("未找到 XXMI Launcher 配置")

// ErrConfigCorrupt 表示配置文件存在但无法解析。
var ErrConfigCorrupt = errors.New("XXMI Launcher 配置无法解析")

// ErrImporterMissing 表示配置里没有指定的 importer。
var ErrImporterMissing = errors.New("XXMI 配置中没有该 importer")

// ErrPathInvalid 表示解析出的目录不可用。
var ErrPathInvalid = errors.New("XXMI importer 目录不可用")

// rawConfig 是配置文件里我们关心的部分。
//
// 只声明用到的字段：XXMI 有 9 个包、每个 importer 几十项设置，
// 全部建模既无必要也会随上游更新而失效。
type ImporterProfile struct {
	ImporterFolder string `json:"importer_folder"`
	GameFolder     string `json:"game_folder"`
	Game           string `json:"game"`
	Launch         string `json:"game_launch"`
	ProcessTimeout int    `json:"process_timeout"`
	Custom         string `json:"custom_launch"`
	PreEnabled     bool   `json:"run_pre_launch_enabled"`
	PreLaunch      string `json:"run_pre_launch"`
	PostEnabled    bool   `json:"run_post_load_enabled"`
	ExtraEnabled   bool   `json:"extra_libraries_enabled"`
	Extra          string `json:"extra_libraries"`
	UseOptions     bool   `json:"use_launch_options"`
	Options        string `json:"launch_options"`
}

type importerEntry struct {
	Importer ImporterProfile `json:"Importer"`
	Migoto   json.RawMessage `json:"Migoto"`
}

// Display-only options may differ across XXMI versions. Ignore an unrecognised
// value rather than making the entire preset unusable or exposing raw text.
type DisplayOptions struct {
	Input        *bool  `json:"input"`
	Mute         *bool  `json:"mute_warnings"`
	ClearUnknown *bool  `json:"clear_unknown_settings"`
	Managed      *bool  `json:"manage_xxmi_dll_config"`
	InputMode    string `json:"input_disable_mode"`
	LogLevel     string `json:"log_level"`
}

func displayOptions(data json.RawMessage) *DisplayOptions {
	var v *DisplayOptions
	if len(data) == 0 || json.Unmarshal(data, &v) != nil || v == nil {
		return nil
	}
	switch v.InputMode {
	case "MODS", "ALL":
	default:
		v.InputMode = ""
	}
	switch v.LogLevel {
	case "DISABLED", "ERROR", "WARNING", "INFO", "DEBUG":
	default:
		v.LogLevel = ""
	}
	return v
}

type rawConfig struct {
	Packages struct {
		Packages map[string]struct {
			DeployedVersion string `json:"deployed_version"`
			LatestVersion   string `json:"latest_version"`
			// SkippedVersion 是「用户主动跳过的那一版」。
			// XXMI 每个包都写这个字段（实测 Launcher / XXMI / SRMI / GIMI /
			// ZZMI / Updater 均有），本项目此前没解析它，于是包页的
			// 「已跳过」状态永远显示不出来。
			SkippedVersion string `json:"skipped_version"`
		} `json:"packages"`
	} `json:"Packages"`
	Importers map[string]importerEntry `json:"Importers"`
}

// Resolved 是解析结果。
//
// 这是**运行时唯一权威**：每次启动都从配置文件重新解析，
// 缓存只用于展示上一次的值与排障，不参与决策（ADR-012 §决策 4、7）。
type Resolved struct {
	// Available only for local validation, never return launch commands to the UI.
	Profile ImporterProfile `json:"-"`
	Display *DisplayOptions `json:"-"`
	// ConfigPath 配置文件完整路径。
	ConfigPath string
	// LauncherRoot 配置文件所在目录，即 importer_folder 的相对基准。
	LauncherRoot string
	// ImporterRoot importer 根目录（SRMI 的根）。
	ImporterRoot string
	// ModsDir 由 ImporterRoot 派生，不单独维护。
	ModsDir string
	// GameFolder 配置里记录的游戏目录（可能与 Silver Wolf 自己的不同）。
	GameFolder string
	// Version 该 importer 包已部署的版本。
	Version string
	// Fingerprint 配置文件内容的 SHA-256，用于判断"配置是否变过"。
	Fingerprint string
	// ModsMissing 为 true 表示 importer 存在但没有 Mods 子目录。
	//
	// 这是**正常状态**（尚未装任何 MOD），不是错误。
	ModsMissing bool
}

// ReadConfig 读取并解析配置文件，返回原始字节的指纹。
func ReadConfig(configPath string) (rawConfig, string, error) {
	data, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return rawConfig{}, "", fmt.Errorf("%w: %s", ErrConfigMissing, configPath)
	}
	if err != nil {
		return rawConfig{}, "", fmt.Errorf("%w: 读取失败: %v", ErrConfigCorrupt, err)
	}

	sum := sha256.Sum256(data)
	fp := hex.EncodeToString(sum[:])

	var rc rawConfig
	if err := json.Unmarshal(data, &rc); err != nil {
		return rawConfig{}, fp, fmt.Errorf("%w: %v", ErrConfigCorrupt, err)
	}
	if len(rc.Importers) == 0 {
		return rawConfig{}, fp, fmt.Errorf("%w: 配置里没有任何 importer", ErrConfigCorrupt)
	}
	return rc, fp, nil
}

// Resolve 从 XXMI 配置解析出 importer 根目录与 MOD 目录。
//
// 规则（ADR-012）：
//   - importer_folder 是相对路径时，以配置文件所在目录为基准
//   - importer_folder 是绝对路径时直接使用
//   - 目录不存在 → ErrPathInvalid（**不回退、不猜测**）
//   - Mods 子目录不存在 → ModsMissing=true（正常，不是错误）
func Resolve(configPath, importerKey string) (Resolved, error) {
	if strings.TrimSpace(importerKey) == "" {
		return Resolved{}, fmt.Errorf("%w: importer 名为空", ErrImporterMissing)
	}

	absConfig, err := filepath.Abs(configPath)
	if err != nil {
		return Resolved{}, fmt.Errorf("%w: 配置路径无效: %v", ErrConfigCorrupt, err)
	}

	rc, fp, err := ReadConfig(absConfig)
	if err != nil {
		return Resolved{}, err
	}

	// importer 名大小写不敏感：配置里是 SRMI，调用方可能传 srmi
	var entry importerEntry
	found := false
	for k, v := range rc.Importers {
		if strings.EqualFold(k, importerKey) {
			entry = v
			found = true
			break
		}
	}
	if !found {
		return Resolved{}, fmt.Errorf("%w: %s", ErrImporterMissing, importerKey)
	}

	folder := strings.TrimSpace(entry.Importer.ImporterFolder)
	if folder == "" {
		return Resolved{}, fmt.Errorf("%w: %s 的 importer_folder 为空", ErrPathInvalid, importerKey)
	}

	root := filepath.FromSlash(folder)
	if !filepath.IsAbs(root) {
		root = filepath.Join(filepath.Dir(absConfig), root)
	}
	root = filepath.Clean(root)

	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return Resolved{}, fmt.Errorf("%w: 目录不存在或不是目录: %s", ErrPathInvalid, root)
	}

	res := Resolved{
		Profile:      entry.Importer,
		Display:      displayOptions(entry.Migoto),
		ConfigPath:   absConfig,
		LauncherRoot: filepath.Dir(absConfig),
		ImporterRoot: root,
		ModsDir:      filepath.Join(root, "Mods"),
		GameFolder:   strings.TrimSpace(entry.Importer.GameFolder),
		Fingerprint:  fp,
	}

	if pkg, ok := rc.Packages.Packages[importerKey]; ok {
		res.Version = pkg.DeployedVersion
	}

	if st, err := os.Stat(res.ModsDir); err != nil || !st.IsDir() {
		res.ModsMissing = true
	}
	return res, nil
}

// Package 是一个包在 XXMI 配置里的三个版本值。
//
// 命名与 internal/packages.State 一致（latest / skipped / deployed）：
// 判决逻辑在 packages 包，这里只负责把配置文件里的原值读出来。
type Package struct {
	Latest   string
	Skipped  string
	Deployed string
}

// Packages 读取配置 Packages 段里所有包的版本值（键是 XXMI 的包名，如 SRMI）。
//
// 只读，不发起网络请求。配置不存在或损坏时返回错误——调用方据此表达
// 「跳过信息不可知」，而不是把它当成「没有跳过」。
func Packages(configPath string) (map[string]Package, error) {
	rc, _, err := ReadConfig(configPath)
	if err != nil {
		return nil, err
	}

	out := make(map[string]Package, len(rc.Packages.Packages))
	for key, p := range rc.Packages.Packages {
		out[key] = Package{
			Latest:   strings.TrimSpace(p.LatestVersion),
			Skipped:  strings.TrimSpace(p.SkippedVersion),
			Deployed: strings.TrimSpace(p.DeployedVersion),
		}
	}
	return out, nil
}

// FindConfig 在常见位置找 XXMI 配置文件。
//
// 找不到返回空字符串与 nil：没装 XXMI 不是错误。
func FindConfig(candidates []string) (string, error) {
	for _, c := range candidates {
		if strings.TrimSpace(c) == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", nil
}
