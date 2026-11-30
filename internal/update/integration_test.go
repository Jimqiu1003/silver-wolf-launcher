package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"testing"
)

// 把整条链路串起来跑一遍：
//
//	releases/tags/<tag>  →  ReleaseDetail
//	                     →  PlanFrom（挑 zip 与 checksums.txt）
//	zip + checksums.txt  →  Fetch（下载、校验、解压）
//	                     →  Staged（可替换的 exe）
//
// 这是 Launcher.DownloadUpdate 实际做的事，只是把 GitHub 换成了本地服务。
// 覆盖不到的唯一一环是「私有仓库的资产认证」。
func TestFullDownloadChain(t *testing.T) {
	exeBody := []byte("MZ staged launcher binary")
	zipBody := buildZip(t, exeBody)
	sums := sha256Hex(zipBody) + "  SilverWolfLauncher-0.8.0-win-x64.zip\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/owner/repo/releases/tags/0.8.0", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v0.8.0",
			HTMLURL: "https://example.com/rel",
			Assets: []Asset{
				{Name: "checksums.txt", URL: "ASSET_SUMS"},
				{Name: "SilverWolfLauncher-0.8.0-win-x64.zip", URL: "ASSET_ZIP"},
			},
		})
	})
	mux.HandleFunc("/sums", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc("/pkg", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(zipBody) })

	srv := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		// 把占位地址换成本服务的真实地址，避免在 JSON 里写死端口
		switch r.URL.Path {
		case "/repos/owner/repo/releases/tags/0.8.0":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v0.8.0",
				Assets: []Asset{
					{Name: "checksums.txt", URL: srvURL(r) + "/sums"},
					{Name: "SilverWolfLauncher-0.8.0-win-x64.zip", URL: srvURL(r) + "/pkg"},
				},
			})
		default:
			mux.ServeHTTP(w, r)
		}
	})
	defer srv.Close()

	c := &Checker{Repo: "owner/repo", Current: "0.7.1", Client: srv.Client(), APIBase: srv.URL}

	rel, err := c.ReleaseDetail(context.Background(), "0.8.0")
	if err != nil {
		t.Fatalf("取发布信息失败: %v", err)
	}
	plan, err := PlanFrom(rel, "0.8.0")
	if err != nil {
		t.Fatalf("构造更新计划失败: %v", err)
	}
	if plan.AssetName != "SilverWolfLauncher-0.8.0-win-x64.zip" {
		t.Fatalf("挑错包: %s", plan.AssetName)
	}

	staged, err := Fetch(context.Background(), c, plan, t.TempDir())
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	got, err := os.ReadFile(staged.Exe)
	if err != nil {
		t.Fatalf("解出的程序读不到: %v", err)
	}
	if !bytes.Equal(got, exeBody) {
		t.Fatalf("内容不符: %q", got)
	}
}

// 同一条链路，但上游没给 checksums.txt —— 必须在下载前就拒绝。
func TestFullChainRefusesWithoutChecksums(t *testing.T) {
	mux := http.NewServeMux()
	srv := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v0.8.0",
			Assets:  []Asset{{Name: "SilverWolfLauncher-0.8.0-win-x64.zip", URL: srvURL(r) + "/pkg"}},
		})
	})
	defer srv.Close()
	_ = mux

	c := &Checker{Repo: "owner/repo", Client: srv.Client(), APIBase: srv.URL}
	rel, err := c.ReleaseDetail(context.Background(), "0.8.0")
	if err != nil {
		t.Fatalf("取发布信息失败: %v", err)
	}
	if _, err := PlanFrom(rel, "0.8.0"); err == nil {
		t.Fatal("缺 checksums.txt 应拒绝")
	}
}

func srvURL(r *http.Request) string {
	return "http://" + r.Host
}

func buildZip(t *testing.T, exeBody []byte) []byte {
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

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
