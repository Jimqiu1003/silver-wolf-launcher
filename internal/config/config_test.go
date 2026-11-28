package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateGame(t *testing.T) {
	valid := t.TempDir()
	write(t, filepath.Join(valid, "StarRail.exe"), "x")
	mkdir(t, filepath.Join(valid, "StarRail_Data"))

	if err := ValidateGame(valid); err != nil {
		t.Fatalf("合法目录被拒: %v", err)
	}
	if err := ValidateGame(""); err == nil {
		t.Error("空路径应被拒")
	}
	if err := ValidateGame(t.TempDir()); err == nil {
		t.Error("缺 exe 的目录应被拒")
	}
	noData := t.TempDir()
	write(t, filepath.Join(noData, "StarRail.exe"), "x")
	if err := ValidateGame(noData); err == nil {
		t.Error("缺 StarRail_Data 的目录应被拒")
	}
}

func TestValidateServer(t *testing.T) {
	valid := t.TempDir()
	write(t, filepath.Join(valid, "March7thHoney.exe"), "x")
	if err := ValidateServer(valid); err != nil {
		t.Fatalf("合法目录被拒: %v", err)
	}
	if err := ValidateServer(t.TempDir()); err == nil {
		t.Error("缺 exe 的目录应被拒")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.json")

	want := Config{
		GamePath:   `D:\Games\Star Rail Game`,
		ServerPath: `D:\Lab\March7thHoney-4.7.0`,
		HTTPPort:   21000,
		GamePort:   23301,
	}
	if err := saveTo(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := loadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("往返不一致:\n got  %+v\n want %+v", got, want)
	}
}

func TestLoadMissingFillsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "absent.json")
	got, err := loadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.HTTPPort != DefaultHTTPPort || got.GamePort != DefaultGamePort {
		t.Fatalf("缺省端口未填充: %+v", got)
	}
}

func TestLoadZeroPortsNormalized(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.json")
	if err := os.WriteFile(path, []byte(`{"httpPort":0,"gamePort":0}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.HTTPPort != DefaultHTTPPort || got.GamePort != DefaultGamePort {
		t.Fatalf("0 端口应归一为默认值: %+v", got)
	}
}

func TestLoadRejectsBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadFrom(path); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
