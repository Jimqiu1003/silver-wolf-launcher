package xxmi

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 造一个真实形状的 XXMI 配置（只含我们关心的段，其余字段故意多留几个，
// 用来验证写入时不会把未知字段丢掉）。
func writeConfig(t *testing.T, dir, importerFolder string, extra map[string]any) string {
	t.Helper()
	cfg := map[string]any{
		"Launcher": map[string]any{
			"auto_update":    true,
			"update_channel": "ZIP",
			"locale":         "CN",
		},
		"Packages": map[string]any{
			"packages": map[string]any{
				"SRMI": map[string]any{
					"deployed_version": "2.4.3",
					"latest_version":   "2.4.4",
				},
			},
		},
		"Importers": map[string]any{
			"SRMI": map[string]any{
				"Importer": map[string]any{
					"importer_folder": importerFolder,
					"game_folder":     `D:\Game\Star Rail Game`,
					"game":            "HONKAI_STAR_RAIL",
				},
				"Migoto": map[string]any{
					"enforce_rendering": true,
					"input":             true,
				},
			},
		},
	}
	for k, v := range extra {
		cfg[k] = v
	}
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "XXMI Launcher Config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mkImporter(t *testing.T, dir, rel string) string {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Join(p, "Mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// 相对 importer_folder 以配置文件所在目录为基准。
func TestResolveRelativeFolder(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)

	res, err := Resolve(cfg, "SRMI")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if res.ImporterRoot != filepath.Join(dir, "SRMI") {
		t.Fatalf("ImporterRoot 不符: %s", res.ImporterRoot)
	}
	if res.ModsDir != filepath.Join(dir, "SRMI", "Mods") {
		t.Fatalf("ModsDir 应为派生值: %s", res.ModsDir)
	}
	if res.ModsMissing {
		t.Fatal("Mods 目录存在时不应标记缺失")
	}
	if res.Version != "2.4.3" {
		t.Fatalf("版本不符: %q", res.Version)
	}
	if len(res.Fingerprint) != 64 {
		t.Fatalf("指纹应是 SHA-256 十六进制: %q", res.Fingerprint)
	}
}

// 绝对 importer_folder 直接使用，不拼基准目录。
func TestResolveAbsoluteFolder(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	mkImporter(t, other, "SRMI")
	cfg := writeConfig(t, dir, filepath.ToSlash(filepath.Join(other, "SRMI")), nil)

	res, err := Resolve(cfg, "SRMI")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if res.ImporterRoot != filepath.Join(other, "SRMI") {
		t.Fatalf("绝对路径未被直接使用: %s", res.ImporterRoot)
	}
}

// importer 目录存在但没有 Mods 子目录：正常状态，不是错误。
func TestResolveModsMissingIsNotError(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "SRMI"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := writeConfig(t, dir, "SRMI/", nil)

	res, err := Resolve(cfg, "SRMI")
	if err != nil {
		t.Fatalf("没有 Mods 目录不应报错: %v", err)
	}
	if !res.ModsMissing {
		t.Fatal("应标记 Mods 缺失")
	}
}

// importer 目录根本不存在 → ErrPathInvalid，不猜测、不回退。
func TestResolveMissingImporterDir(t *testing.T) {
	dir := t.TempDir()
	cfg := writeConfig(t, dir, "SRMI/", nil)

	_, err := Resolve(cfg, "SRMI")
	if !errors.Is(err, ErrPathInvalid) {
		t.Fatalf("应返回 ErrPathInvalid，实际 %v", err)
	}
}

// 配置文件不存在 → ErrConfigMissing（与损坏区分）。
func TestResolveConfigMissing(t *testing.T) {
	_, err := Resolve(filepath.Join(t.TempDir(), "nope.json"), "SRMI")
	if !errors.Is(err, ErrConfigMissing) {
		t.Fatalf("应返回 ErrConfigMissing，实际 %v", err)
	}
}

// 配置损坏 → ErrConfigCorrupt。
func TestResolveConfigCorrupt(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "XXMI Launcher Config.json")
	if err := os.WriteFile(cfg, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Resolve(cfg, "SRMI")
	if !errors.Is(err, ErrConfigCorrupt) {
		t.Fatalf("应返回 ErrConfigCorrupt，实际 %v", err)
	}
}

// importer 名大小写不敏感。
func TestResolveImporterCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)

	if _, err := Resolve(cfg, "srmi"); err != nil {
		t.Fatalf("小写 importer 名应可解析: %v", err)
	}
}

// 配置里没有该 importer → ErrImporterMissing。
func TestResolveUnknownImporter(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)

	_, err := Resolve(cfg, "NOPE")
	if !errors.Is(err, ErrImporterMissing) {
		t.Fatalf("应返回 ErrImporterMissing，实际 %v", err)
	}
}

// importer_folder 为空 → ErrPathInvalid。
func TestResolveEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "", nil)

	_, err := Resolve(cfg, "SRMI")
	if !errors.Is(err, ErrPathInvalid) {
		t.Fatalf("空 importer_folder 应返回 ErrPathInvalid，实际 %v", err)
	}
}

// 配置改动后指纹必须变化（"需要重新识别"的判据）。
func TestFingerprintChangesWithConfig(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	mkImporter(t, dir, "SRMI2")

	cfg := writeConfig(t, dir, "SRMI/", nil)
	r1, err := Resolve(cfg, "SRMI")
	if err != nil {
		t.Fatal(err)
	}

	cfg2 := writeConfig(t, dir, "SRMI2/", nil)
	r2, err := Resolve(cfg2, "SRMI")
	if err != nil {
		t.Fatal(err)
	}

	if r1.Fingerprint == r2.Fingerprint {
		t.Fatal("配置内容变化后指纹应不同")
	}
	if r2.ImporterRoot == r1.ImporterRoot {
		t.Fatal("配置指向变化后解析结果应不同")
	}
}

// ── 缓存行为（规则 4、5、7）─────────────────────────

type memCache struct{ m map[string]string }

func newMemCache() *memCache { return &memCache{m: map[string]string{}} }

func (c *memCache) GetSetting(k string) (string, bool, error) {
	v, ok := c.m[k]
	return v, ok, nil
}
func (c *memCache) SetSetting(k, v string) error { c.m[k] = v; return nil }

// 首次解析写入缓存。
func TestResolveWritesCache(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)
	c := newMemCache()

	res, err := ResolveWithCache(c, cfg, "SRMI")
	if err != nil {
		t.Fatal(err)
	}

	cached, ok, err := ReadCache(c)
	if err != nil || !ok {
		t.Fatalf("应写入缓存: ok=%v err=%v", ok, err)
	}
	if cached.ImporterRoot != res.ImporterRoot {
		t.Fatalf("缓存路径不符: %s", cached.ImporterRoot)
	}
	if cached.Fingerprint != res.Fingerprint {
		t.Fatal("缓存指纹不符")
	}
	if cached.DetectedAt == "" {
		t.Fatal("缓存应记录检测时间")
	}
}

// 规则 7 的核心：配置坏了**不得**用缓存顶上。
func TestConfigCorruptDoesNotFallBackToCache(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)
	c := newMemCache()

	// 先成功一次，让缓存里有值
	if _, err := ResolveWithCache(c, cfg, "SRMI"); err != nil {
		t.Fatal(err)
	}

	// 破坏配置
	if err := os.WriteFile(cfg, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := ResolveWithCache(c, cfg, "SRMI")
	if err == nil {
		t.Fatal("配置损坏时必须报错，不得静默使用缓存")
	}
	if !errors.Is(err, ErrConfigCorrupt) {
		t.Fatalf("错误类型应为 ErrConfigCorrupt，实际 %v", err)
	}
}

// 配置文件被删除同样不得回退缓存。
func TestConfigDeletedDoesNotFallBackToCache(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)
	c := newMemCache()

	if _, err := ResolveWithCache(c, cfg, "SRMI"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}

	if _, err := ResolveWithCache(c, cfg, "SRMI"); !errors.Is(err, ErrConfigMissing) {
		t.Fatalf("配置消失应返回 ErrConfigMissing，实际 %v", err)
	}
}

// 目录被移走（配置还指向旧位置）→ 报错，不用缓存。
func TestImporterMovedDoesNotFallBackToCache(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)
	c := newMemCache()

	if _, err := ResolveWithCache(c, cfg, "SRMI"); err != nil {
		t.Fatal(err)
	}
	// 移走 importer 目录
	if err := os.RemoveAll(filepath.Join(dir, "SRMI")); err != nil {
		t.Fatal(err)
	}

	if _, err := ResolveWithCache(c, cfg, "SRMI"); !errors.Is(err, ErrPathInvalid) {
		t.Fatalf("目录消失应返回 ErrPathInvalid，实际 %v", err)
	}
}

// 配置变化后缓存必须被刷新（规则 5）。
func TestCacheRefreshedWhenConfigChanges(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	mkImporter(t, dir, "SRMI2")
	c := newMemCache()

	cfg := writeConfig(t, dir, "SRMI/", nil)
	if _, err := ResolveWithCache(c, cfg, "SRMI"); err != nil {
		t.Fatal(err)
	}
	old, _, _ := ReadCache(c)

	cfg2 := writeConfig(t, dir, "SRMI2/", nil)
	if _, err := ResolveWithCache(c, cfg2, "SRMI"); err != nil {
		t.Fatal(err)
	}
	now, _, _ := ReadCache(c)

	if now.Fingerprint == old.Fingerprint {
		t.Fatal("配置变化后缓存指纹应更新")
	}
	if now.ImporterRoot == old.ImporterRoot {
		t.Fatal("配置变化后缓存路径应更新")
	}
}

// NeedsRecheck 在配置变化时返回 true。
func TestNeedsRecheck(t *testing.T) {
	c := newMemCache()
	need, err := NeedsRecheck(c, "abc")
	if err != nil || !need {
		t.Fatalf("无缓存时应需要识别: need=%v err=%v", need, err)
	}
	_ = WriteCache(c, Resolved{ImporterRoot: "x", ModsDir: "x/Mods", Fingerprint: "abc"})

	need, _ = NeedsRecheck(c, "abc")
	if need {
		t.Fatal("指纹一致时不应需要重新识别")
	}
	need, _ = NeedsRecheck(c, "def")
	if !need {
		t.Fatal("指纹不同时应需要重新识别")
	}
}

// ── 受控写入（规则 6）────────────────────────────────

// 成功写入：配置被更新，且能解析到新目录。
func TestSetImporterFolderSuccess(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	mkImporter(t, dir, "SRMI2")
	cfg := writeConfig(t, dir, "SRMI/", nil)

	if err := SetImporterFolder(cfg, "SRMI", "SRMI2/"); err != nil {
		t.Fatalf("受控写入失败: %v", err)
	}

	res, err := Resolve(cfg, "SRMI")
	if err != nil {
		t.Fatal(err)
	}
	if res.ImporterRoot != filepath.Join(dir, "SRMI2") {
		t.Fatalf("写入后解析到 %s", res.ImporterRoot)
	}

	// 备份存在
	if _, err := os.Stat(cfg + ".silverwolf.bak"); err != nil {
		t.Fatal("应保留原配置备份")
	}
}

// 写入时不得丢掉配置里的未知字段。
func TestSetImporterFolderPreservesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	mkImporter(t, dir, "SRMI2")
	cfg := writeConfig(t, dir, "SRMI/", map[string]any{
		"Security": map[string]any{"user_signature": "MGUCMQ"},
		"Future":   map[string]any{"unknown_key": 42},
	})

	if err := SetImporterFolder(cfg, "SRMI", "SRMI2/"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["Security"]; !ok {
		t.Fatal("Security 段被丢掉了")
	}
	if _, ok := doc["Future"]; !ok {
		t.Fatal("未知字段被丢掉了")
	}
	// Migoto 子段也要在
	imps := doc["Importers"].(map[string]any)
	srmi := imps["SRMI"].(map[string]any)
	if _, ok := srmi["Migoto"]; !ok {
		t.Fatal("Migoto 子段被丢掉了")
	}
}

// 验证失败必须还原原文件。
func TestSetImporterFolderRestoresOnValidationFailure(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)

	before, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}

	// 指向一个不存在的目录 → 写入后验证必然失败
	if err := SetImporterFolder(cfg, "SRMI", "DOES-NOT-EXIST/"); err == nil {
		t.Fatal("目标目录不存在时应失败")
	}

	after, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("验证失败后必须还原原配置")
	}
}

// 未知 importer → 不动文件。
func TestSetImporterFolderUnknownImporter(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	cfg := writeConfig(t, dir, "SRMI/", nil)
	before, _ := os.ReadFile(cfg)

	err := SetImporterFolder(cfg, "NOPE", "SRMI/")
	if !errors.Is(err, ErrImporterMissing) {
		t.Fatalf("应返回 ErrImporterMissing，实际 %v", err)
	}
	after, _ := os.ReadFile(cfg)
	if string(before) != string(after) {
		t.Fatal("失败时不得改动配置")
	}
}

// 坏配置 → 拒绝写入（不能把一个坏文件"修"成另一个坏文件）。
func TestSetImporterFolderRefusesCorruptConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "XXMI Launcher Config.json")
	if err := os.WriteFile(cfg, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetImporterFolder(cfg, "SRMI", "SRMI/"); !errors.Is(err, ErrConfigCorrupt) {
		t.Fatalf("坏配置应返回 ErrConfigCorrupt，实际 %v", err)
	}
}

// 成功写入后指纹应变化（缓存据此刷新）。
func TestSetImporterFolderChangesFingerprint(t *testing.T) {
	dir := t.TempDir()
	mkImporter(t, dir, "SRMI")
	mkImporter(t, dir, "SRMI2")
	cfg := writeConfig(t, dir, "SRMI/", nil)

	before, _ := Resolve(cfg, "SRMI")
	if err := SetImporterFolder(cfg, "SRMI", "SRMI2/"); err != nil {
		t.Fatal(err)
	}
	after, _ := Resolve(cfg, "SRMI")

	if before.Fingerprint == after.Fingerprint {
		t.Fatal("写入后指纹应变化")
	}
}

// 真实本机配置可解析（存在时）。用于确认字段名与真实上游一致。
func TestResolveRealConfigIfPresent(t *testing.T) {
	candidates := []string{
		`D:\06_Game-Lab\XXMI-Launcher\XXMI Launcher Config.json`,
	}
	cfg, err := FindConfig(candidates)
	if err != nil {
		t.Fatal(err)
	}
	if cfg == "" {
		t.Skip("本机没有 XXMI 配置，跳过")
	}

	res, err := Resolve(cfg, "SRMI")
	if err != nil {
		t.Fatalf("真实配置解析失败: %v", err)
	}
	if !strings.HasSuffix(res.ImporterRoot, "SRMI") {
		t.Fatalf("解析出的 importer 根目录异常: %s", res.ImporterRoot)
	}
	t.Logf("importer=%s mods=%s version=%s", res.ImporterRoot, res.ModsDir, res.Version)
}
