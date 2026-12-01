package uiview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/adapters/fake"
	"silver-wolf-launcher/internal/core"
	"silver-wolf-launcher/internal/packages"
)

// ── Field 的语义 ──────────────────────────────────────

// 零值不等于可用：状态空白的 Field 必须被当成 Unknown。
func TestZeroFieldIsNotUsable(t *testing.T) {
	var f Field[string]
	if f.IsUsable() {
		t.Fatal("零值 Field 不应可用")
	}
	if f.CanExecute() {
		t.Fatal("零值 Field 不应允许执行")
	}

	n := f.Normalize()
	if n.State != Unknown {
		t.Fatalf("Normalize 后应为 Unknown，实际 %q", n.State)
	}
	if n.Message == "" {
		t.Fatal("Normalize 应补上原因")
	}
}

func TestFieldConstructors(t *testing.T) {
	if f := NewOK(42); !f.IsUsable() || f.Value != 42 {
		t.Fatal("NewOK 应可用且带值")
	}
	if f := NewUnknown[int]("读不到"); f.IsUsable() || f.Message != "读不到" {
		t.Fatal("NewUnknown 不应可用")
	}
	if f := NewUnavailable[int]("未安装"); f.IsUsable() {
		t.Fatal("NewUnavailable 不应可用")
	}
	if f := NewError[int]("炸了"); f.IsUsable() {
		t.Fatal("NewError 不应可用")
	}
}

// 只有 OK 能执行——Unknown 不给"含糊放行"的口子。
func TestOnlyOKCanExecute(t *testing.T) {
	for _, s := range []State{Unknown, Unavailable, Error, ""} {
		f := Field[int]{State: s}
		if f.CanExecute() {
			t.Errorf("状态 %q 不应允许执行", s)
		}
	}
	if !(Field[int]{State: OK}).CanExecute() {
		t.Fatal("OK 应允许执行")
	}
}

// ── 游戏视图 ──────────────────────────────────────────

func TestBuildGamesNoRegistry(t *testing.T) {
	v := BuildGames(context.Background(), nil, nil)
	if v.IsUsable() {
		t.Fatal("没有注册表时应 Unavailable")
	}
	if v.State != Unavailable {
		t.Fatalf("应为 Unavailable，实际 %s", v.State)
	}
}

func TestBuildGamesWithInstall(t *testing.T) {
	a := fake.NewMinimal("mock", "模拟游戏")
	a.Caps = []core.Capability{core.CapProfile}
	a.Installs = []core.Installation{
		{ID: "m1", GameID: "mock", Root: `D:\Game`, Executable: `D:\Game\game.exe`, Version: "1.2.3"},
	}
	reg, err := core.NewRegistry(a)
	if err != nil {
		t.Fatal(err)
	}

	v := BuildGames(context.Background(), reg, nil)
	if !v.IsUsable() {
		t.Fatalf("应可用: %s", v.Message)
	}
	if len(v.Value) != 1 {
		t.Fatalf("应有 1 个游戏，实际 %d", len(v.Value))
	}

	g := v.Value[0]
	if g.ID != "mock" || g.Name != "模拟游戏" {
		t.Fatalf("游戏信息不符: %+v", g)
	}
	if len(g.Installs.Value) != 1 || !g.Installs.IsUsable() {
		t.Fatalf("安装应可用: %+v", g.Installs)
	}
	if g.Installs.Value[0].Version.Value != "1.2.3" {
		t.Fatalf("版本不符: %+v", g.Installs.Value[0].Version)
	}
	// 只声明了 profile，其余应出现在缺失列表里
	if len(g.MissingCapabilities) != 4 {
		t.Fatalf("缺失能力应有 4 个，实际 %v", g.MissingCapabilities)
	}
}

// 探测失败与"没装"必须是两种状态——界面措辞不同。
func TestBuildGamesDistinguishesNoInstallFromError(t *testing.T) {
	// 没装
	empty := fake.NewMinimal("a", "A")
	reg1, _ := core.NewRegistry(empty)
	v1 := BuildGames(context.Background(), reg1, nil)
	if v1.Value[0].Installs.State != Unavailable {
		t.Fatalf("没装应为 Unavailable，实际 %s", v1.Value[0].Installs.State)
	}

	// 探测出错
	broken := fake.NewMinimal("b", "B")
	reg2, _ := core.NewRegistry(broken)
	v2 := BuildGames(context.Background(), reg2, func(context.Context, core.GameAdapter) ([]core.Installation, error) {
		return nil, errors.New("权限不足")
	})
	if v2.Value[0].Installs.State != Error {
		t.Fatalf("探测出错应为 Error，实际 %s", v2.Value[0].Installs.State)
	}
	if !strings.Contains(v2.Value[0].Installs.Message, "权限不足") {
		t.Fatalf("错误原文应透传: %s", v2.Value[0].Installs.Message)
	}
}

// 版本读不到 → Unknown，不是空字符串、也不是"可用"。
func TestBuildGamesUnknownVersion(t *testing.T) {
	a := fake.NewMinimal("c", "C")
	a.Installs = []core.Installation{{ID: "i", GameID: "c", Root: `D:\G`, Executable: `D:\G\g.exe`}}
	reg, _ := core.NewRegistry(a)

	v := BuildGames(context.Background(), reg, nil)
	ver := v.Value[0].Installs.Value[0].Version
	if ver.State != Unknown {
		t.Fatalf("无版本应为 Unknown，实际 %s", ver.State)
	}
	if ver.IsUsable() {
		t.Fatal("Unknown 版本不应可用")
	}
}

// ── MOD 视图 ──────────────────────────────────────────

func TestBuildModsNoDir(t *testing.T) {
	v := BuildMods("")
	if v.State != Unavailable {
		t.Fatalf("空目录应为 Unavailable，实际 %s", v.State)
	}
	if v.Message == "" {
		t.Fatal("应说明原因（ADR-012 规则 7 的界面侧）")
	}
}

func TestBuildModsScanError(t *testing.T) {
	// 把文件当目录用，触发读取错误
	f := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := BuildMods(f)
	if v.State != Error {
		t.Fatalf("应报错，实际 %s", v.State)
	}
}

func TestBuildModsWithConflicts(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"Skin", "DISABLEDSkin", "Other"} {
		if err := os.MkdirAll(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	v := BuildMods(dir)
	if !v.IsUsable() {
		t.Fatalf("应可用: %s", v.Message)
	}
	if len(v.Value.Items) != 3 {
		t.Fatalf("应有 3 个 MOD，实际 %d", len(v.Value.Items))
	}
	if len(v.Value.Conflicts) != 1 {
		t.Fatalf("应检出 1 处冲突，实际 %d", len(v.Value.Conflicts))
	}
	if v.Value.Conflicts[0].Reason == "" {
		t.Fatal("冲突应带可展示原因")
	}

	// 启用项在前
	if !v.Value.Items[0].Enabled {
		t.Fatal("启用的 MOD 应排在前面")
	}
}

// 保留名 MOD 不可切换，且给出原因。
func TestBuildModsReservedNameNotToggleable(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "DISABLED"), 0o755); err != nil {
		t.Fatal(err)
	}
	v := BuildMods(dir)
	if !v.IsUsable() {
		t.Fatal(v.Message)
	}
	if v.Value.Items[0].CanToggle {
		t.Fatal("保留名不应可切换")
	}
	if v.Value.Items[0].Reason == "" {
		t.Fatal("不可切换必须给原因")
	}
}

// ── 包视图 ────────────────────────────────────────────

func TestBuildPackagesCarriesVerdict(t *testing.T) {
	views := BuildPackages([]PackageInput{
		{Key: "srmi", Name: "SRMI", State: packages.State{Latest: "2.4.4", Deployed: "2.4.3"}},
		{Key: "xxmi", Name: "XXMI", State: packages.State{}},
	})

	if !views.IsUsable() {
		t.Fatal(views.Message)
	}
	byKey := map[string]PackageView{}
	for _, p := range views.Value {
		byKey[p.Key] = p
	}

	if byKey["srmi"].Verdict != string(packages.UpdateAvailable) {
		t.Fatalf("srmi 应为可更新，实际 %s", byKey["srmi"].Verdict)
	}
	if !byKey["srmi"].Prompt {
		t.Fatal("可更新应提示")
	}
	if byKey["xxmi"].Verdict != string(packages.Unknown) {
		t.Fatalf("信息不足应为 unknown，实际 %s", byKey["xxmi"].Verdict)
	}
	if byKey["xxmi"].Prompt {
		t.Fatal("unknown 不应提示更新")
	}
}
