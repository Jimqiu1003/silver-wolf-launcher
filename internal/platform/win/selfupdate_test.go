//go:build windows

package win

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败: %v", path, err)
	}
	return string(b)
}

// 替换的核心保证：换上去之后旧文件仍在，能回退。
func TestSwapInKeepsOldFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app.exe")
	newExe := filepath.Join(dir, "staged.exe")
	writeFile(t, target, "old binary")
	writeFile(t, newExe, "new binary")

	if err := SwapIn(target, newExe); err != nil {
		t.Fatalf("替换失败: %v", err)
	}
	if got := read(t, target); got != "new binary" {
		t.Fatalf("目标文件内容 = %q", got)
	}
	if got := read(t, target+".old"); got != "old binary" {
		t.Fatalf(".old 备份 = %q", got)
	}
	// 暂存的 exe 不被消耗：更新程序本身就运行在它上面
	if got := read(t, newExe); got != "new binary" {
		t.Fatalf("暂存文件被改动: %q", got)
	}
}

func TestRollbackRestoresOld(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app.exe")
	newExe := filepath.Join(dir, "staged.exe")
	writeFile(t, target, "old binary")
	writeFile(t, newExe, "new binary")

	if err := SwapIn(target, newExe); err != nil {
		t.Fatal(err)
	}
	if err := Rollback(target); err != nil {
		t.Fatalf("回退失败: %v", err)
	}
	if got := read(t, target); got != "old binary" {
		t.Fatalf("回退后内容 = %q", got)
	}
	// 出问题的版本留一份，便于事后确认是哪一版
	if got := read(t, target+".bad"); got != "new binary" {
		t.Fatalf(".bad 应为被换下的版本，实际 %q", got)
	}
}

// 没有备份时回退要给明确错误，而不是把程序弄坏。
func TestRollbackWithoutBackupFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app.exe")
	writeFile(t, target, "current")

	if err := Rollback(target); err == nil {
		t.Fatal("没有 .old 时应报错")
	}
	if got := read(t, target); got != "current" {
		t.Fatalf("失败时不得改动目标文件，实际 %q", got)
	}
}

// 暂存文件不存在时，目标文件必须原样保留。
func TestSwapInMissingSourceKeepsTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app.exe")
	writeFile(t, target, "current")

	if err := SwapIn(target, filepath.Join(dir, "nope.exe")); err == nil {
		t.Fatal("源文件不存在应报错")
	}
	if got := read(t, target); got != "current" {
		t.Fatalf("目标文件被破坏: %q", got)
	}
	if _, err := os.Stat(target + ".old"); err == nil {
		t.Fatal("没换成功就不该留下 .old")
	}
}
