package mods

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkMods(t *testing.T, names ...string) (*Scanner, string) {
	t.Helper()
	dir := t.TempDir()
	modsDir := filepath.Join(dir, "Mods")
	if err := os.MkdirAll(modsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(modsDir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return New(modsDir), modsDir
}

// 扫描：区分启用/禁用，展示名去掉前缀，启用项排在前面。
func TestScanMixedStates(t *testing.T) {
	s, _ := mkMods(t, "Evanescia", "DISABLEDOldSkin", "AnotherMod")

	got, err := s.Scan()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("应有 3 个 MOD，实际 %d", len(got))
	}

	byName := map[string]Mod{}
	for _, m := range got {
		byName[m.DirName] = m
	}

	if !byName["Evanescia"].Enabled {
		t.Error("Evanescia 应为启用")
	}
	if byName["DISABLEDOldSkin"].Enabled {
		t.Error("DISABLEDOldSkin 应为禁用")
	}
	if byName["DISABLEDOldSkin"].Name != "OldSkin" {
		t.Errorf("展示名应去掉前缀，实际 %q", byName["DISABLEDOldSkin"].Name)
	}
	// 启用项必须排在禁用项之前
	if !got[0].Enabled || !got[1].Enabled {
		t.Error("启用的 MOD 应排在前面")
	}
	if got[len(got)-1].Enabled {
		t.Error("禁用的 MOD 应排在最后")
	}
}

// 空的/不存在的 Mods 目录返回空列表，不是错误（ADR-012：还没装 MOD 是正常状态）。
func TestScanEmptyOrMissingDir(t *testing.T) {
	s, _ := mkMods(t)
	got, err := s.Scan()
	if err != nil {
		t.Fatalf("空目录不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应为空: %+v", got)
	}

	missing := New(filepath.Join(t.TempDir(), "nope"))
	got, err = missing.Scan()
	if err != nil {
		t.Fatalf("目录不存在不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应为空: %+v", got)
	}
}

// 禁用 = 加前缀，名字与内容都不动。
func TestDisableAddsPrefix(t *testing.T) {
	s, modsDir := mkMods(t, "Evanescia")
	// 放一个标记文件，确认改名不会动内容
	marker := filepath.Join(modsDir, "Evanescia", "mod.ini")
	if err := os.WriteFile(marker, []byte("[TextureOverride]"), 0o644); err != nil {
		t.Fatal(err)
	}

	newPath, err := s.Disable("Evanescia")
	if err != nil {
		t.Fatalf("禁用失败: %v", err)
	}
	if newPath != DisabledPrefix+"Evanescia" {
		t.Fatalf("新名字应为 %sEvanescia，实际 %s", DisabledPrefix, newPath)
	}

	if _, err := os.Stat(filepath.Join(modsDir, DisabledPrefix+"Evanescia", "mod.ini")); err != nil {
		t.Fatal("改名后内容应完好")
	}
	if _, err := os.Stat(filepath.Join(modsDir, "Evanescia")); !os.IsNotExist(err) {
		t.Fatal("旧目录应已消失")
	}
}

// 启用 = 去前缀，与禁用互为逆操作（round-trip 必须回到原名）。
func TestEnableRemovesPrefixRoundTrip(t *testing.T) {
	s, _ := mkMods(t, "Yae Sakura Sonata (Evanescia)")

	disabled, err := s.Disable("Yae Sakura Sonata (Evanescia)")
	if err != nil {
		t.Fatal(err)
	}
	enabled, err := s.Enable(disabled)
	if err != nil {
		t.Fatalf("启用失败: %v", err)
	}
	if enabled != "Yae Sakura Sonata (Evanescia)" {
		t.Fatalf("往返后名字不符: %s", enabled)
	}

	// 状态回读
	got, _ := s.Scan()
	if len(got) != 1 || !got[0].Enabled {
		t.Fatalf("往返后应为启用: %+v", got)
	}
}

// 重复禁用应明确报错，而不是静默成功。
func TestDisableTwiceFails(t *testing.T) {
	s, _ := mkMods(t, "Mod")
	if _, err := s.Disable("Mod"); err != nil {
		t.Fatal(err)
	}
	_, err := s.Disable(DisabledPrefix + "Mod")
	if !errors.Is(err, ErrAlreadyDisabled) {
		t.Fatalf("应返回 ErrAlreadyDisabled，实际 %v", err)
	}
}

// 对未禁用的 MOD 调用启用应报错。
func TestEnableNotDisabledFails(t *testing.T) {
	s, _ := mkMods(t, "Mod")
	_, err := s.Enable("Mod")
	if !errors.Is(err, ErrNotDisabled) {
		t.Fatalf("应返回 ErrNotDisabled，实际 %v", err)
	}
}

// 目标名已存在时绝不覆盖。
func TestDisableRefusesToOverwrite(t *testing.T) {
	s, modsDir := mkMods(t, "Mod")
	// 先放一个同名的禁用目录，内容是"别的东西"
	existing := filepath.Join(modsDir, DisabledPrefix+"Mod")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(existing, "keep.ini")
	if err := os.WriteFile(keep, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := s.Disable("Mod")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("应返回 ErrConflict，实际 %v", err)
	}

	// 既有目录未被破坏
	data, err := os.ReadFile(keep)
	if err != nil || string(data) != "existing" {
		t.Fatal("既有目录被破坏")
	}
	// 原 MOD 也还在
	if _, err := os.Stat(filepath.Join(modsDir, "Mod")); err != nil {
		t.Fatal("原 MOD 不应被移动")
	}
}

// 路径逃逸必须拒绝（界面传来的 RelPath 不可信）。
func TestRejectsPathTraversal(t *testing.T) {
	s, _ := mkMods(t, "Mod")

	for _, bad := range []string{"..", "../Windows", `..\..\x`, "a/b", `a\b`} {
		if _, err := s.Disable(bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("%q 应返回 ErrUnsafePath，实际 %v", bad, err)
		}
		if _, err := s.Enable(bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("enable %q 应返回 ErrUnsafePath，实际 %v", bad, err)
		}
	}
}

// 不存在的 MOD 明确报错。
func TestMissingMod(t *testing.T) {
	s, _ := mkMods(t)
	if _, err := s.Disable("Ghost"); !errors.Is(err, ErrNotExist) {
		t.Fatalf("应返回 ErrNotExist，实际 %v", err)
	}
}

// 名字恰好是 DISABLED 的目录无法恢复原名，应明确拒绝而不是改成空名。
func TestOnlyDisabledPrefixName(t *testing.T) {
	s, _ := mkMods(t, DisabledPrefix)
	_, err := s.Enable(DisabledPrefix)
	if err == nil {
		t.Fatal("空原名应被拒绝")
	}
}

// 前缀判定必须与 3DMigoto 的 `DISABLED*` glob 一致：
// 任何以 DISABLED 开头的名字都被排除，大小写不敏感（Windows）。
func TestPrefixMatchesMigotoGlob(t *testing.T) {
	disabled := []string{"DISABLEDMod", "DISABLED_Mod", "DISABLED", "disabledmod", "Disabled Mod"}
	for _, n := range disabled {
		if IsEnabledName(n) {
			t.Errorf("%q 应被判为禁用（DISABLED* 匹配）", n)
		}
	}
	enabled := []string{"Mod", "DISABLE", "ModDISABLED", "_DISABLEDMod"}
	for _, n := range enabled {
		if !IsEnabledName(n) {
			t.Errorf("%q 应被判为启用", n)
		}
	}
}

// 用真实 d3dx.ini 校验我们的前缀约定（存在时）。
//
// 这条测试的价值：如果用户升级 SRMI 后上游改了排除规则（例如改成 `_DISABLED*`），
// 我们的禁用操作就会"看起来成功但实际仍在加载"。测试会立刻失败。
func TestPrefixMatchesRealD3dxIni(t *testing.T) {
	ini := `D:\06_Game-Lab\XXMI-Launcher\SRMI\d3dx.ini`
	data, err := os.ReadFile(ini)
	if err != nil {
		t.Skip("本机没有 SRMI d3dx.ini，跳过")
	}

	found := ""
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), "exclude_recursive") {
			if strings.Contains(strings.ToUpper(trimmed), DisabledPrefix) {
				found = trimmed
				break
			}
		}
	}
	if found == "" {
		t.Fatalf("真实 d3dx.ini 里没有与 %s 相关的 exclude_recursive 规则，"+
			"说明上游约定已变化，必须重新核对禁用方式", DisabledPrefix)
	}
	t.Logf("确认真实规则: %s", found)
}

// 真实 Mods 目录可扫描（存在时）。
func TestScanRealModsIfPresent(t *testing.T) {
	dir := `D:\06_Game-Lab\XXMI-Launcher\SRMI\Mods`
	if _, err := os.Stat(dir); err != nil {
		t.Skip("本机没有 SRMI Mods 目录，跳过")
	}
	s := New(dir)
	got, err := s.Scan()
	if err != nil {
		t.Fatalf("扫描真实目录失败: %v", err)
	}
	t.Logf("真实 Mods 目录下有 %d 个 MOD", len(got))
	for _, m := range got {
		t.Logf("  %-40s enabled=%v", m.DirName, m.Enabled)
	}
}
