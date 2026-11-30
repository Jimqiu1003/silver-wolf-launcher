package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestParseChecksums(t *testing.T) {
	body := `# 由 scripts/package.ps1 生成
30b911a1983040079d5e4ddce3c8088617332c6cd932592f73f5f7c9e0e9ceaf  LICENSE
28c446265f78c87a953304e3e3f672ad2030bf1f2f5be2ad6a190f93f2f7bb54 *SilverWolf.exe

这一行乱七八糟
deadbeef  short.txt
`
	m := ParseChecksums(body)

	if len(m) != 2 {
		t.Fatalf("应只解析出 2 条合法条目，实际 %d: %v", len(m), m)
	}
	if m["LICENSE"] != "30b911a1983040079d5e4ddce3c8088617332c6cd932592f73f5f7c9e0e9ceaf" {
		t.Errorf("LICENSE 校验和不对: %q", m["LICENSE"])
	}
	// 二进制模式的 * 前缀要剥掉
	if m["SilverWolf.exe"] != "28c446265f78c87a953304e3e3f672ad2030bf1f2f5be2ad6a190f93f2f7bb54" {
		t.Errorf("SilverWolf.exe 校验和不对: %q", m["SilverWolf.exe"])
	}
}

// makeZip 造一个含 SilverWolf.exe 的 zip，内容以 MZ 开头。
func makeZip(t *testing.T, exeBody []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("SilverWolf.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(exeBody); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha256hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// newFetchServer 起一个同时提供 zip 与 checksums.txt 的服务。
func newFetchServer(t *testing.T, zipBody []byte, sums string) (*Checker, *Plan, func()) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(zipBody)
	})
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sums))
	})
	srv := newTestServer(t, mux.ServeHTTP)
	c := &Checker{Current: "0.7.1", Client: srv.Client()}
	plan := &Plan{
		Version:      "0.8.0",
		AssetURL:     srv.URL + "/pkg.zip",
		AssetName:    "SilverWolfLauncher-0.8.0-win-x64.zip",
		ChecksumsURL: srv.URL + "/checksums.txt",
	}
	return c, plan, srv.Close
}

func TestFetchStagesVerifiedPackage(t *testing.T) {
	exe := []byte("MZ fake executable payload")
	zipBody := makeZip(t, exe)
	sums := sha256hex(zipBody) + "  SilverWolfLauncher-0.8.0-win-x64.zip\n"
	c, plan, done := newFetchServer(t, zipBody, sums)
	defer done()

	dir := t.TempDir()
	staged, err := Fetch(context.Background(), c, *plan, dir)
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}
	if staged.Version != "0.8.0" {
		t.Fatalf("版本 = %q", staged.Version)
	}
	got, err := os.ReadFile(staged.Exe)
	if err != nil {
		t.Fatalf("新程序未解出: %v", err)
	}
	if !bytes.Equal(got, exe) {
		t.Fatal("解出的内容与包内不符")
	}
	// 下载的 zip 是中间产物，不该留下
	if _, err := os.Stat(filepath.Join(dir, "download.zip")); err == nil {
		t.Fatal("校验通过后应删掉下载的 zip")
	}
}

// 校验和不符必须拒绝，并丢弃下载物。
func TestFetchRejectsChecksumMismatch(t *testing.T) {
	zipBody := makeZip(t, []byte("MZ real"))
	sums := sha256hex([]byte("something else")) + "  SilverWolfLauncher-0.8.0-win-x64.zip\n"
	c, plan, done := newFetchServer(t, zipBody, sums)
	defer done()

	dir := t.TempDir()
	if _, err := Fetch(context.Background(), c, *plan, dir); err == nil {
		t.Fatal("校验和不符应报错")
	}
	if _, err := os.Stat(filepath.Join(dir, "download.zip")); err == nil {
		t.Fatal("被拒绝的下载物应删除")
	}
	if _, err := os.Stat(filepath.Join(dir, "0.8.0", "SilverWolf.exe")); err == nil {
		t.Fatal("校验失败不得解压")
	}
}

// 清单里没有对应条目也是拒绝——「找不到」不等于「不需要校验」。
func TestFetchRejectsMissingEntry(t *testing.T) {
	zipBody := makeZip(t, []byte("MZ real"))
	sums := sha256hex(zipBody) + "  other-file.zip\n"
	c, plan, done := newFetchServer(t, zipBody, sums)
	defer done()

	if _, err := Fetch(context.Background(), c, *plan, t.TempDir()); err == nil {
		t.Fatal("清单缺条目应报错")
	}
}

// 没有校验和地址直接拒绝，不去尝试下载。
func TestFetchRequiresChecksumsURL(t *testing.T) {
	c := &Checker{Current: "0.7.1"}
	p := Plan{Version: "0.8.0", AssetURL: "http://example.com/a.zip"}
	if _, err := Fetch(context.Background(), c, p, t.TempDir()); err == nil {
		t.Fatal("缺校验和地址应报错")
	}
}

// 包里没有 SilverWolf.exe 时不能当成功——否则会把一个空目录当成新版本。
func TestFetchRejectsZipWithoutExe(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("README.md")
	_, _ = f.Write([]byte("not a program"))
	_ = w.Close()
	zipBody := buf.Bytes()

	sums := sha256hex(zipBody) + "  SilverWolfLauncher-0.8.0-win-x64.zip\n"
	c, plan, done := newFetchServer(t, zipBody, sums)
	defer done()

	if _, err := Fetch(context.Background(), c, *plan, t.TempDir()); err == nil {
		t.Fatal("包里没有可执行文件应报错")
	}
}

// 不是 PE 文件也要拒绝：防止把 HTML 错误页当成新程序换上去。
func TestFetchRejectsNonPE(t *testing.T) {
	zipBody := makeZip(t, []byte("<html>404</html>"))
	sums := sha256hex(zipBody) + "  SilverWolfLauncher-0.8.0-win-x64.zip\n"
	c, plan, done := newFetchServer(t, zipBody, sums)
	defer done()

	if _, err := Fetch(context.Background(), c, *plan, t.TempDir()); err == nil {
		t.Fatal("非 PE 文件应报错")
	}
}

func TestPlanFrom(t *testing.T) {
	ok := Release{Assets: []Asset{
		{Name: "checksums.txt", URL: "https://e/sums"},
		{Name: "SilverWolfLauncher-0.8.0-win-x64.zip", URL: "https://e/pkg"},
	}}
	p, err := PlanFrom(ok, "0.8.0")
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}
	if p.AssetURL != "https://e/pkg" || p.ChecksumsURL != "https://e/sums" {
		t.Fatalf("挑错了附件: %+v", p)
	}

	noZip := Release{Assets: []Asset{{Name: "checksums.txt", URL: "u"}}}
	if _, err := PlanFrom(noZip, "0.8.0"); err == nil {
		t.Error("没有 zip 应报错")
	}

	noSums := Release{Assets: []Asset{{Name: "a.zip", URL: "u"}}}
	if _, err := PlanFrom(noSums, "0.8.0"); err == nil {
		t.Error("没有 checksums.txt 应报错")
	}
}
