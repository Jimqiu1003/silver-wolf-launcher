package srmi

import (
	"os"
	"path/filepath"
	"testing"
)

// 造一个最小可用的 SRMI 目录。
func fakePackage(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "SRMI")
	must(t, os.MkdirAll(filepath.Join(dir, ModsDir, "March7th"), 0o755))
	must(t, os.MkdirAll(filepath.Join(dir, ModsDir, "Firefly"), 0o755))
	must(t, os.MkdirAll(filepath.Join(dir, FixesDir), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, FixesDir, "fix.ini"), []byte(";x"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, DLLName), []byte("MZ"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, IniName), []byte(`
[Loader]
; 注释要跳过
target = StarRail.exe
loader = XXMI Launcher.exe

[Logging]
calls = 0
`), 0o644))
	return dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestLocateValidates(t *testing.T) {
	dir := fakePackage(t, t.TempDir())

	pkg, err := Locate(dir)
	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	if pkg.DLLPath() != filepath.Join(dir, DLLName) {
		t.Fatalf("DLLPath = %s", pkg.DLLPath())
	}

	// 缺 d3d11.dll
	os.Remove(filepath.Join(dir, DLLName))
	if _, err := Locate(dir); err == nil {
		t.Fatal("缺 d3d11.dll 应当报错")
	}
}

func TestLocateRejectsRelativePath(t *testing.T) {
	if _, err := Locate("SRMI"); err == nil {
		t.Fatal("相对路径应当被拒绝")
	}
}

func TestIniLoader(t *testing.T) {
	dir := fakePackage(t, t.TempDir())
	pkg, err := Locate(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 必须跳过注释行，只取真正生效的 loader=
	if got := pkg.IniLoader(); got != "XXMI Launcher.exe" {
		t.Fatalf("IniLoader = %q", got)
	}
}

func TestModsAndShaderFixes(t *testing.T) {
	dir := fakePackage(t, t.TempDir())
	pkg, _ := Locate(dir)

	mods, err := pkg.Mods()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Firefly", "March7th"}
	if len(mods) != 2 || mods[0] != want[0] || mods[1] != want[1] {
		t.Fatalf("Mods = %v, want %v（需按名字排序）", mods, want)
	}

	fixes, err := pkg.ShaderFixes()
	if err != nil {
		t.Fatal(err)
	}
	if len(fixes) != 1 || fixes[0] != "fix.ini" {
		t.Fatalf("ShaderFixes = %v", fixes)
	}
}

// 目录不存在时返回空集而不是报错：没有 mods 是正常状态。
func TestModsOnMissingDir(t *testing.T) {
	dir := fakePackage(t, t.TempDir())
	os.RemoveAll(filepath.Join(dir, ModsDir))
	pkg, _ := Locate(dir)

	mods, err := pkg.Mods()
	if err != nil {
		t.Fatalf("Mods 目录不存在不应报错: %v", err)
	}
	if len(mods) != 0 {
		t.Fatalf("应为空, got %v", mods)
	}
}

func TestLogSizeGrows(t *testing.T) {
	dir := fakePackage(t, t.TempDir())
	pkg, _ := Locate(dir)

	if pkg.LogSize() != 0 {
		t.Fatal("日志不存在时应为 0")
	}
	content := []byte("D3D11 DLL starting init")
	must(t, os.WriteFile(pkg.LogPath(), content, 0o644))
	if got := pkg.LogSize(); got != int64(len(content)) {
		t.Fatalf("LogSize = %d, want %d", got, len(content))
	}
}

func TestFromXXMIConfig(t *testing.T) {
	root := t.TempDir()
	fakePackage(t, root)

	cfgPath := filepath.Join(root, "XXMI Launcher Config.json")
	must(t, os.WriteFile(cfgPath, []byte(`{
  "Importers": {
    "SRMI": {
      "Importer": {
        "game_folder": "D:\\02_Game\\miHoYo Launcher\\games\\Star Rail Game",
        "importer_folder": "SRMI/"
      }
    },
    "GIMI": { "Importer": { "game_folder": "x", "importer_folder": "GIMI/" } }
  }
}`), 0o644))

	pkg, err := FromXXMIConfig(cfgPath)
	if err != nil {
		t.Fatalf("FromXXMIConfig: %v", err)
	}
	if pkg.Dir != filepath.Join(root, "SRMI") {
		t.Fatalf("Dir = %s", pkg.Dir)
	}
	if pkg.GameFolder == "" || filepath.Base(pkg.GameFolder) != "Star Rail Game" {
		t.Fatalf("GameFolder = %s", pkg.GameFolder)
	}
	if err := pkg.Validate(); err != nil {
		t.Fatalf("解析结果应可用: %v", err)
	}
}

func TestFromXXMIConfigWithoutSRMI(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "XXMI Launcher Config.json")
	must(t, os.WriteFile(cfgPath, []byte(`{"Importers":{"GIMI":{"Importer":{}}}}`), 0o644))

	if _, err := FromXXMIConfig(cfgPath); err == nil {
		t.Fatal("没有 SRMI importer 时应报错")
	}
}
