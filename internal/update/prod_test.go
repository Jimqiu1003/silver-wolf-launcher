package update

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLatestProdSkipsDraftAndNonProdChannels(t *testing.T) {
	goodDigest := "sha256:" + strings.Repeat("a", 64)
	payload := map[string]any{
		"tag_name":     "",
		"html_url":     "https://github.com/o/r/releases/tag/x",
		"body":         "notes",
		"published_at": "2026-12-23T08:36:43Z",
		"assets": []map[string]any{
			{
				"name":                 "win-x64.zip",
				"browser_download_url": "https://github.com/o/r/releases/download/x/win-x64.zip",
				"size":                 100,
				"digest":               goodDigest,
			},
		},
	}
	mk := func(tag string, draft bool, modify func(m map[string]any)) map[string]any {
		m := map[string]any{"tag_name": tag, "html_url": "https://github.com/o/r/releases/tag/" + tag, "body": "notes", "draft": draft, "assets": []map[string]any{}}
		for k, v := range payload {
			m[k] = v
		}
		m["tag_name"] = tag
		m["html_url"] = "https://github.com/o/r/releases/tag/" + tag
		if modify != nil {
			modify(m)
		}
		return m
	}

	releases := []map[string]any{
		mk("prod-4.9.0", true, nil), // 草稿不选
		mk("v1.3.2", false, nil),    // 测试服稳定通道不是正式服
		mk("prod-4.7.0", false, nil),
		mk("prod-4.8.0", false, func(m map[string]any) {
			m["assets"] = []map[string]any{{
				"name":                 "win-x64.zip",
				"browser_download_url": "https://github.com/o/r/releases/download/prod-4.8.0/win-x64.zip",
				"size":                 79724371,
				"digest":               goodDigest,
			}}
		}),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()

	c := &Checker{Repo: "o/r", APIBase: srv.URL, Client: srv.Client()}
	rel, err := c.LatestProd(context.Background(), "o/r")
	if err != nil {
		t.Fatalf("应选中 prod 最高版本: %v", err)
	}
	if rel.Version != "4.8.0" || rel.Tag != "prod-4.8.0" {
		t.Fatalf("选中版本不对: %+v", rel)
	}
	if rel.AssetName != "win-x64.zip" || rel.Size != 79724371 || rel.SHA256 != strings.Repeat("a", 64) {
		t.Fatalf("资产信息不对: %+v", rel)
	}
	if rel.AssetURL != "https://github.com/o/r/releases/download/prod-4.8.0/win-x64.zip" {
		t.Fatalf("下载地址不对: %s", rel.AssetURL)
	}
}

func TestLatestProdRejectsMissingDigestOrUntrustedHost(t *testing.T) {
	serve := func(t *testing.T, asset map[string]any) *Checker {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"tag_name": "prod-4.8.0",
				"html_url": "https://github.com/o/r/releases/tag/prod-4.8.0",
				"assets":   []map[string]any{asset},
			}})
		}))
		t.Cleanup(srv.Close)
		return &Checker{Repo: "o/r", APIBase: srv.URL, Client: srv.Client()}
	}

	noDigest := serve(t, map[string]any{
		"name": "win-x64.zip", "browser_download_url": "https://github.com/o/r/releases/download/prod-4.8.0/win-x64.zip", "size": 10, "digest": "",
	})
	if _, err := noDigest.LatestProd(context.Background(), "o/r"); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("缺摘要应拒绝，实际: %v", err)
	}

	evilHost := serve(t, map[string]any{
		"name": "win-x64.zip", "browser_download_url": "https://evil.example/o/r/releases/download/prod-4.8.0/win-x64.zip", "size": 10,
		"digest": "sha256:" + strings.Repeat("a", 64),
	})
	if _, err := evilHost.LatestProd(context.Background(), "o/r"); err == nil || !strings.Contains(err.Error(), "不可信") {
		t.Fatalf("非 github.com 地址应拒绝，实际: %v", err)
	}

	wrongRepo := serve(t, map[string]any{
		"name": "win-x64.zip", "browser_download_url": "https://github.com/other/repo/releases/download/prod-4.8.0/win-x64.zip", "size": 10,
		"digest": "sha256:" + strings.Repeat("a", 64),
	})
	if _, err := wrongRepo.LatestProd(context.Background(), "o/r"); err == nil || !strings.Contains(err.Error(), "不属于") {
		t.Fatalf("别的仓库地址应拒绝，实际: %v", err)
	}
}

func TestDownloadProdReleaseVerifiesDigestAndSize(t *testing.T) {
	body := zipBytes(t, map[string]string{"March7thHoney.exe": "MZ fake"})
	sum := sha256Hex(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	c := &Checker{Client: srv.Client()}
	dir := t.TempDir()
	rel := ProdRelease{Version: "4.8.0", AssetURL: srv.URL + "/win-x64.zip", Size: int64(len(body)), SHA256: sum}

	var lastDone, lastTotal int64
	zipPath, err := c.DownloadProdRelease(context.Background(), rel, dir, func(done, total int64) {
		lastDone, lastTotal = done, total
	})
	if err != nil {
		t.Fatalf("下载应成功: %v", err)
	}
	if lastDone != int64(len(body)) || lastTotal != int64(len(body)) {
		t.Fatalf("进度回调不对: done=%d total=%d", lastDone, lastTotal)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("下载文件应保留: %v", err)
	}

	bad := rel
	bad.SHA256 = strings.Repeat("0", 64)
	if _, err := c.DownloadProdRelease(context.Background(), bad, dir, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("摘要不符应拒绝，实际: %v", err)
	}
	badSize := rel
	badSize.Size = rel.Size + 1
	if _, err := c.DownloadProdRelease(context.Background(), badSize, dir, nil); err == nil || !strings.Contains(err.Error(), "大小不符") {
		t.Fatalf("大小不符应拒绝，实际: %v", err)
	}
	// 两次失败都不应留下 zip（只剩第一次成功的那一份）。
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("失败下载应清理半成品，目录里应只剩成功的一份，实际 %d 份", len(entries))
	}
}

func TestInstallServerZipExtractsAndIsIdempotent(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "server.zip")
	payload := zipBytes(t, map[string]string{
		"March7thHoney.exe":     "exe",
		"Config/Resource.bin":   "resource",
		"Config/Json/data.json": "{}",
	})
	if err := os.WriteFile(zipPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	sandbox := t.TempDir()

	dir, err := InstallServerZip(zipPath, sandbox, "4.8.0")
	if err != nil {
		t.Fatalf("安装应成功: %v", err)
	}
	if dir != filepath.Join(sandbox, "March7thHoney-4.8.0") {
		t.Fatalf("目标目录不对: %s", dir)
	}
	for name, want := range map[string]string{"March7thHoney.exe": "exe", "Config/Resource.bin": "resource"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s 内容不对: %q err=%v", name, got, err)
		}
	}
	// 临时解压目录必须清理掉。
	entries, _ := os.ReadDir(sandbox)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".march7honey-install-") {
			t.Fatalf("临时解压目录未清理: %s", e.Name())
		}
	}

	// 已存在的版本目录不覆盖（里面可能有用户的 Config.json）。
	marker := filepath.Join(dir, "Config.json")
	if err := os.WriteFile(marker, []byte(`{"keep":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := InstallServerZip(zipPath, sandbox, "4.8.0")
	if err != nil || again != dir {
		t.Fatalf("重复安装应直接返回已有目录: %q err=%v", again, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("重复安装不应覆盖已有目录里的文件")
	}
}

func TestInstallServerZipRejectsZipSlip(t *testing.T) {
	cases := []struct {
		name  string
		entry string
	}{
		{"parent", "../evil.txt"},
		{"nested parent", "Config/../../evil.txt"},
		{"absolute", "/evil.txt"},
		{"backslash parent", `..\evil.txt`},
		{"drive", "C:/evil.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			zipPath := filepath.Join(t.TempDir(), "bad.zip")
			payload := zipBytes(t, map[string]string{
				"March7thHoney.exe": "exe",
				tc.entry:            "pwned",
			})
			if err := os.WriteFile(zipPath, payload, 0o600); err != nil {
				t.Fatal(err)
			}
			outer := t.TempDir()
			sandbox := filepath.Join(outer, "Sandbox")
			if err := os.MkdirAll(sandbox, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := InstallServerZip(zipPath, sandbox, "4.9.0"); err == nil {
				t.Fatalf("路径穿越条目 %q 应被拒绝", tc.entry)
			}
			if _, err := os.Stat(filepath.Join(outer, "evil.txt")); err == nil {
				t.Fatal("不得把文件写到 Sandbox 外")
			}
			if _, err := os.Stat(filepath.Join(sandbox, "March7thHoney-4.9.0")); err == nil {
				t.Fatal("失败时不得留下目标目录")
			}
		})
	}
}

func TestInstallServerZipRequiresExe(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "nope.zip")
	if err := os.WriteFile(zipPath, zipBytes(t, map[string]string{"readme.txt": "x"}), 0o600); err != nil {
		t.Fatal(err)
	}
	sandbox := t.TempDir()
	if _, err := InstallServerZip(zipPath, sandbox, "4.8.0"); err == nil || !strings.Contains(err.Error(), "March7thHoney.exe") {
		t.Fatalf("缺 exe 应拒绝，实际: %v", err)
	}
	entries, _ := os.ReadDir(sandbox)
	if len(entries) != 0 {
		t.Fatalf("失败后 Sandbox 应为空，实际 %v", entries)
	}
}

func TestInstallServerZipRejectsExistingInvalidDir(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "s.zip")
	if err := os.WriteFile(zipPath, zipBytes(t, map[string]string{"March7thHoney.exe": "exe"}), 0o600); err != nil {
		t.Fatal(err)
	}
	sandbox := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sandbox, "March7thHoney-4.8.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallServerZip(zipPath, sandbox, "4.8.0"); err == nil || !strings.Contains(err.Error(), "缺少") {
		t.Fatalf("目标目录存在但无 exe 时应拒绝覆盖，实际: %v", err)
	}
}

// 真实上游检查：需 SW_UPDATE_REAL=1。
func TestLatestProdRealUpstream(t *testing.T) {
	if os.Getenv("SW_UPDATE_REAL") != "1" {
		t.Skip("未设置 SW_UPDATE_REAL")
	}
	c := &Checker{Current: "0.11.0"}
	rel, err := c.LatestProd(context.Background(), "Mar7thDev/March7thHoney")
	if err != nil {
		t.Fatalf("真实查询失败: %v", err)
	}
	if !strings.HasPrefix(rel.Tag, "prod-") || rel.AssetName != "win-x64.zip" || rel.Size <= 0 || rel.SHA256 == "" {
		t.Fatalf("真实查询结果不完整: %+v", rel)
	}
	t.Logf("latest prod: %s size=%d sha256=%s", rel.Tag, rel.Size, rel.SHA256)
	if rel.Version < "4.8.0" {
		t.Fatalf("应至少发现 4.8.0，实际 %s", rel.Version)
	}
}
