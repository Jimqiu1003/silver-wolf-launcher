package mods

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mod(dirName string) Mod {
	return Mod{
		Name:    DisplayName(dirName),
		DirName: dirName,
		RelPath: dirName,
		Enabled: IsEnabledName(dirName),
		ModTime: time.Now(),
	}
}

// 一个启用、一个禁用的同名副本 → 冲突（启用后者就会双载）。
func TestConflictDuplicateNameEnabledDisabledPair(t *testing.T) {
	list := []Mod{mod("Evanescia"), mod("DISABLEDEvanescia")}

	got := DetectConflicts(list)
	if len(got) != 1 {
		t.Fatalf("应检出 1 处冲突，实际 %d: %+v", len(got), got)
	}
	if got[0].Kind != ConflictDuplicateName {
		t.Fatalf("冲突类型应为 duplicate-name，实际 %s", got[0].Kind)
	}
	if len(got[0].Names) != 2 {
		t.Fatalf("应涉及 2 个目录: %+v", got[0].Names)
	}
	if got[0].Reason == "" {
		t.Fatal("应给出可展示的原因")
	}
}

// 仅大小写不同 → case-collision。
func TestConflictCaseCollision(t *testing.T) {
	list := []Mod{mod("Evanescia"), mod("evanescia")}

	got := DetectConflicts(list)
	if len(got) != 1 {
		t.Fatalf("应检出 1 处冲突，实际 %d", len(got))
	}
	if got[0].Kind != ConflictCaseCollision {
		t.Fatalf("冲突类型应为 case-collision，实际 %s", got[0].Kind)
	}
}

// 名字完全不同的多个 MOD → 无冲突。
func TestNoConflictDistinctMods(t *testing.T) {
	list := []Mod{mod("A"), mod("B"), mod("DISABLEDC")}
	if got := DetectConflicts(list); len(got) != 0 {
		t.Fatalf("不应有冲突: %+v", got)
	}
	if !ConflictFree(list) {
		t.Fatal("ConflictFree 应为 true")
	}
}

// 空列表与单个 MOD 都不应有冲突。
func TestNoConflictTrivial(t *testing.T) {
	if got := DetectConflicts(nil); len(got) != 0 {
		t.Fatalf("空列表不应有冲突: %+v", got)
	}
	if got := DetectConflicts([]Mod{mod("Only")}); len(got) != 0 {
		t.Fatalf("单个 MOD 不应有冲突: %+v", got)
	}
}

// 名字恰好是前缀 → 保留名冲突（无法在界面恢复原名）。
func TestConflictReservedName(t *testing.T) {
	list := []Mod{mod(DisabledPrefix)}

	got := DetectConflicts(list)
	if len(got) != 1 || got[0].Kind != ConflictReservedName {
		t.Fatalf("应检出保留名冲突，实际 %+v", got)
	}
}

// 三个同名副本一次报一条，不重复报。
func TestConflictMultipleCopiesReportedOnce(t *testing.T) {
	list := []Mod{mod("Skin"), mod("DISABLEDSkin"), mod("DISABLEDSKIN")}

	dup := 0
	for _, c := range DetectConflicts(list) {
		if c.Kind == ConflictDuplicateName {
			dup++
		}
	}
	if dup > 1 {
		t.Fatalf("同一组应只报一次，实际 %d 次", dup)
	}
}

// DetectConflicts 不修改输入。
func TestDetectConflictsDoesNotMutate(t *testing.T) {
	list := []Mod{mod("A"), mod("DISABLEDA")}
	before := len(list)
	_ = DetectConflicts(list)
	if len(list) != before {
		t.Fatal("输入被修改")
	}
}

// 用真实 Mods 目录跑一遍冲突检测（存在时）。
func TestConflictOnRealModsIfPresent(t *testing.T) {
	dir := `D:\06_Game-Lab\XXMI-Launcher\SRMI\Mods`
	if _, err := os.Stat(dir); err != nil {
		t.Skip("本机没有 SRMI Mods 目录，跳过")
	}
	list, err := New(dir).Scan()
	if err != nil {
		t.Fatal(err)
	}
	conflicts := DetectConflicts(list)
	t.Logf("真实目录 %d 个 MOD，%d 处名字冲突", len(list), len(conflicts))
	for _, c := range conflicts {
		t.Logf("  [%s] %v", c.Kind, c.Names)
	}
}

// 真实目录往返：禁用再启用，扫描结果与冲突检测都保持一致。
func TestRealDirDisableEnableCycle(t *testing.T) {
	root := t.TempDir()
	modsDir := filepath.Join(root, "Mods")
	if err := os.MkdirAll(filepath.Join(modsDir, "Probe"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := New(modsDir)

	if _, err := s.Disable("Probe"); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Scan()
	if len(list) != 1 || list[0].Enabled {
		t.Fatalf("禁用后状态不对: %+v", list)
	}
	// 禁用后单独一个不应有冲突
	if got := DetectConflicts(list); len(got) != 0 {
		t.Fatalf("单个禁用 MOD 不应冲突: %+v", got)
	}

	if _, err := s.Enable(DisabledPrefix + "Probe"); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Scan()
	if len(list) != 1 || !list[0].Enabled {
		t.Fatalf("启用后状态不对: %+v", list)
	}
}
