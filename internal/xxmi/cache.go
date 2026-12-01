package xxmi

import (
	"errors"
	"fmt"
	"time"
)

// 缓存键。缓存只用于展示"上次解析到什么"与排障，
// **永远不参与是否可用的判定**（ADR-012 §决策 4、7）。
const (
	settingImporterRoot = "xxmi.importerRoot"
	settingModsDir      = "xxmi.modsDir"
	settingFingerprint  = "xxmi.configFingerprint"
	settingDetectedAt   = "xxmi.detectedAt"
)

// Cache 是缓存后端（由 store.Repository 满足）。
type Cache interface {
	GetSetting(key string) (string, bool, error)
	SetSetting(key, value string) error
}

// Cached 是一条历史解析结果。
type Cached struct {
	ImporterRoot string
	ModsDir      string
	Fingerprint  string
	DetectedAt   string
}

// ReadCache 读取上次解析结果；没有则 ok=false。
func ReadCache(c Cache) (Cached, bool, error) {
	root, ok, err := c.GetSetting(settingImporterRoot)
	if err != nil || !ok {
		return Cached{}, false, err
	}
	mods, _, err := c.GetSetting(settingModsDir)
	if err != nil {
		return Cached{}, false, err
	}
	fp, _, err := c.GetSetting(settingFingerprint)
	if err != nil {
		return Cached{}, false, err
	}
	at, _, err := c.GetSetting(settingDetectedAt)
	if err != nil {
		return Cached{}, false, err
	}
	return Cached{ImporterRoot: root, ModsDir: mods, Fingerprint: fp, DetectedAt: at}, true, nil
}

// ResolveWithCache 解析配置并刷新缓存。
//
// **规则 7 的实现点**：配置缺失、损坏或目录无效时直接返回错误，
// 不去读缓存"顶一下"。缓存存在的意义是让用户看到"上次是什么"，
// 不是让程序在配置坏掉时假装一切正常。
func ResolveWithCache(c Cache, configPath, importerKey string) (Resolved, error) {
	res, err := Resolve(configPath, importerKey)
	if err != nil {
		return Resolved{}, err
	}
	if err := WriteCache(c, res); err != nil {
		// 缓存写失败不影响本次使用：权威来源是配置，解析结果已经拿到。
		return res, fmt.Errorf("解析成功但缓存写入失败（不影响使用）: %w", err)
	}
	return res, nil
}

// WriteCache 记录本次解析结果。
func WriteCache(c Cache, res Resolved) error {
	now := time.Now().UTC().Format(time.RFC3339)
	for k, v := range map[string]string{
		settingImporterRoot: res.ImporterRoot,
		settingModsDir:      res.ModsDir,
		settingFingerprint:  res.Fingerprint,
		settingDetectedAt:   now,
	} {
		if err := c.SetSetting(k, v); err != nil {
			return fmt.Errorf("写入缓存 %s 失败: %w", k, err)
		}
	}
	return nil
}

// NeedsRecheck 判断配置是否与缓存不一致（即"需要重新识别"）。
//
// 仅用于决定是否要在界面上提示"配置已变化"，
// 不作为是否重新解析的依据——每次启动都会重新解析。
func NeedsRecheck(c Cache, currentFingerprint string) (bool, error) {
	cached, ok, err := ReadCache(c)
	if err != nil {
		return false, err
	}
	if !ok {
		return true, nil
	}
	return cached.Fingerprint != currentFingerprint, nil
}

// IsMissingConfig 判断错误是否属于"XXMI 未安装"这一类。
func IsMissingConfig(err error) bool { return errors.Is(err, ErrConfigMissing) }

// IsCorruptConfig 判断错误是否属于"配置坏了"这一类。
func IsCorruptConfig(err error) bool { return errors.Is(err, ErrConfigCorrupt) }

// IsPathInvalid 判断错误是否属于"配置解析出来但目录不可用"。
func IsPathInvalid(err error) bool { return errors.Is(err, ErrPathInvalid) }
