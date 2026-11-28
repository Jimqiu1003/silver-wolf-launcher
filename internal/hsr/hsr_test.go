package hsr

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMajor(t *testing.T) {
	cases := map[string]string{
		"4.7.0":    "4.7",
		"4.7.51":   "4.7",
		"4.6":      "4.6",
		"":         "",
		"garbage":  "garbage",
		"CNPROD":   "CNPROD",
	}
	for in, want := range cases {
		if got := Major(in); got != want {
			t.Errorf("Major(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestCompatible(t *testing.T) {
	cases := []struct {
		client, server string
		want           bool
	}{
		{"4.7.0", "4.7.0", true},
		{"4.7.0", "4.7.51", true},
		{"4.7.0", "4.6.0", false},
		{"", "4.7.0", false},
		{"4.7.0", "", false},
	}
	for _, c := range cases {
		if got := Compatible(c.client, c.server); got != c.want {
			t.Errorf("Compatible(%q,%q) = %v，期望 %v", c.client, c.server, got, c.want)
		}
	}
}

func TestParseProdVersion(t *testing.T) {
	cases := []struct {
		key  string
		want string
		ok   bool
	}{
		{"CNPRODWin4.7.0", "4.7.0", true},
		{"OSPRODWin4.6.0", "4.6.0", true},
		{"CNBETAWin4.7.51", "", false},
		{"CNPRODWin", "", false},
		{"garbage", "", false},
		{"CNPRODWin4.7.0x", "", false},
	}
	for _, c := range cases {
		got, ok := parseProdVersion(c.key)
		if ok != c.ok || got != c.want {
			t.Errorf("parseProdVersion(%q) = (%q,%v)，期望 (%q,%v)", c.key, got, ok, c.want, c.ok)
		}
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"4.7.0", "4.6.0", 1},
		{"4.6.0", "4.7.0", -1},
		{"4.7.0", "4.7.0", 0},
		{"4.7.1", "4.7", 1},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q,%q) = %d，期望 %d", c.a, c.b, got, c.want)
		}
	}
}

func TestDeclaredVersionFallsBackToDirName(t *testing.T) {
	dir := t.TempDir()
	s := Server{Dir: dir, Name: "March7thHoney-4.7.0"}
	if got := s.DeclaredVersion(); got != "4.7.0" {
		t.Fatalf("无 Hotfix.json 时应回退目录名，得到 %q", got)
	}
}

func TestDeclaredVersionFromHotfix(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"HotfixData":{"CNPRODWin4.7.0":{"AssetBundleUrl":""},"CNBETAWin4.7.51":{}}}`
	if err := os.WriteFile(filepath.Join(dir, "Config", "Hotfix.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Server{Dir: dir, Name: "March7thHoney-4.6"}
	if got := s.DeclaredVersion(); got != "4.7.0" {
		t.Fatalf("应优先使用 Hotfix 里的 PROD 版本，得到 %q", got)
	}
}

func TestClientVersionParsing(t *testing.T) {
	dir := t.TempDir()
	ini := "[General]\ngame_version=4.7.0\nchannel=1\n"
	if err := os.WriteFile(filepath.Join(dir, "config.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ClientVersion(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != "4.7.0" {
		t.Fatalf("得到 %q，期望 4.7.0", got)
	}
}

func TestClientVersionMissing(t *testing.T) {
	if _, err := ClientVersion(t.TempDir()); err == nil {
		t.Fatal("缺少 config.ini 时应报错")
	}
}
