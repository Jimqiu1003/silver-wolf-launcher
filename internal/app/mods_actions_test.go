package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/mods"
)

// modsScenario 造一个"配置指向 importer 根目录、Mods 在其下"的临时环境。
//
// 复用 views_test.go 的 writeAppConfig：MOD 目录解析必须走同一条真实路径
// （l.modsDir()），否则测的是另一套逻辑。
func modsScenario(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("AppData", dir)

	srmi := filepath.Join(dir, "standalone-srmi")
	modsDir := filepath.Join(srmi, "Mods")
	if err := os.MkdirAll(modsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeAppConfig(t, dir, srmi)
	return modsDir
}

func TestToggleModDisable(t *testing.T) {
	useTempStore(t) // 启停成功会写活动历史，把数据库指到临时目录
	modsDir := modsScenario(t)
	if err := os.MkdirAll(filepath.Join(modsDir, "SkinA"), 0o755); err != nil {
		t.Fatal(err)
	}

	l := &Launcher{}
	msg, err := l.ToggleMod("SkinA", false)
	if err != nil {
		t.Fatalf("禁用失败: %v", err)
	}
	if !strings.Contains(msg, "已禁用") || !strings.Contains(msg, "SkinA") {
		t.Fatalf("消息应说明禁用了哪个: %q", msg)
	}

	if _, err := os.Stat(filepath.Join(modsDir, "DISABLEDSkinA")); err != nil {
		t.Fatalf("目录应被重命名: %v", err)
	}
	// 原名不应再存在——禁用是重命名，不是复制或标记
	if _, err := os.Stat(filepath.Join(modsDir, "SkinA")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("原目录名应已消失: %v", err)
	}
}

func TestToggleModEnable(t *testing.T) {
	useTempStore(t) // 同上：成功的启停会写活动历史
	modsDir := modsScenario(t)
	if err := os.MkdirAll(filepath.Join(modsDir, "DISABLEDSkinB"), 0o755); err != nil {
		t.Fatal(err)
	}

	l := &Launcher{}
	msg, err := l.ToggleMod("DISABLEDSkinB", true)
	if err != nil {
		t.Fatalf("启用失败: %v", err)
	}
	// 展示名去前缀
	if !strings.Contains(msg, "已启用") || !strings.Contains(msg, "SkinB") {
		t.Fatalf("消息不符: %q", msg)
	}

	if _, err := os.Stat(filepath.Join(modsDir, "SkinB")); err != nil {
		t.Fatalf("目录应恢复原名: %v", err)
	}
}

// 路径逃逸必须原样透传 ErrUnsafePath，不能被吞成通用错误。
func TestToggleModRejectsPathEscape(t *testing.T) {
	modsScenario(t)

	l := &Launcher{}
	cases := []string{"../Windows", `..\Windows`, "Sub/Dir", `Sub\Dir`}
	for _, in := range cases {
		_, err := l.ToggleMod(in, false)
		if !errors.Is(err, mods.ErrUnsafePath) {
			t.Errorf("输入 %q 应返回 ErrUnsafePath，实际 %v", in, err)
		}
	}
}

// 目标已存在：绝不覆盖，错误原样透传。
func TestToggleModConflictIsPassedThrough(t *testing.T) {
	modsDir := modsScenario(t)
	// 启用 DISABLEDX 会撞上已存在的 X
	for _, name := range []string{"X", "DISABLEDX"} {
		if err := os.MkdirAll(filepath.Join(modsDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	l := &Launcher{}
	_, err := l.ToggleMod("DISABLEDX", true)
	if !errors.Is(err, mods.ErrConflict) {
		t.Fatalf("应返回 ErrConflict，实际 %v", err)
	}
	// 两个目录都还在
	for _, name := range []string{"X", "DISABLEDX"} {
		if _, statErr := os.Stat(filepath.Join(modsDir, name)); statErr != nil {
			t.Fatalf("冲突时不应动目录 %s: %v", name, statErr)
		}
	}
}

// 不存在的 MOD：ErrNotExist 透传。
func TestToggleModMissing(t *testing.T) {
	modsScenario(t)

	l := &Launcher{}
	if _, err := l.ToggleMod("不存在", true); !errors.Is(err, mods.ErrNotExist) {
		t.Fatalf("应返回 ErrNotExist，实际 %v", err)
	}
}

// 状态已一致时透传 ErrAlreadyDisabled / ErrNotDisabled，让前端刷新而不是假装成功。
func TestToggleModAlreadyInState(t *testing.T) {
	modsDir := modsScenario(t)
	if err := os.MkdirAll(filepath.Join(modsDir, "On"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(modsDir, "DISABLEDOff"), 0o755); err != nil {
		t.Fatal(err)
	}

	l := &Launcher{}
	if _, err := l.ToggleMod("DISABLEDOff", false); !errors.Is(err, mods.ErrAlreadyDisabled) {
		t.Fatalf("已禁用再禁用应返回 ErrAlreadyDisabled，实际 %v", err)
	}
	if _, err := l.ToggleMod("On", true); !errors.Is(err, mods.ErrNotDisabled) {
		t.Fatalf("已启用再启用应返回 ErrNotDisabled，实际 %v", err)
	}
}

// 未配置 SRMI：返回可行动的说明，而不是把路径解析错误原样丢给界面。
func TestToggleModWithoutSRMI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	writeAppConfig(t, dir, "") // 显式空值，压过真机探测默认值

	l := &Launcher{}
	msg, err := l.ToggleMod("Any", false)
	if err == nil {
		t.Fatal("未配置 SRMI 时应报错")
	}
	if msg != "" {
		t.Fatalf("失败时不应返回消息: %q", msg)
	}
	if !strings.Contains(err.Error(), "SRMI") {
		t.Fatalf("说明应指出缺 SRMI 配置: %v", err)
	}
}
