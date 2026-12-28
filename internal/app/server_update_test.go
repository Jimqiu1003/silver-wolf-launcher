package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/update"
)

// closeSharedLauncherStoreForTest 关掉进程内共享数据库句柄并在测试结束前再关一次：
// 否则记录活动历史时打开的临时库会锁住临时目录，Windows 上 RemoveAll 会失败。
func closeSharedLauncherStoreForTest(t *testing.T) {
	t.Helper()
	storeMu.Lock()
	if sharedStore != nil {
		_ = sharedStore.Close()
		sharedStore = nil
	}
	storeMu.Unlock()
	t.Cleanup(func() {
		storeMu.Lock()
		if sharedStore != nil {
			_ = sharedStore.Close()
			sharedStore = nil
		}
		storeMu.Unlock()
	})
}

func serverZipFixture(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"March7thHoney.exe":   "MZ fake server",
		"Config/Resource.bin": "resource-cache",
		"Config/Json/a.json":  `{"a":1}`,
	} {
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

// 检查 → 下载 → 校验 → 解压 → 切换，再验证切回旧版本后点更新只切换不重下。
func TestServerUpdateCheckInstallAndSwitchBack(t *testing.T) {
	cfgDir := useTempConfigDir(t)
	closeSharedLauncherStoreForTest(t)
	sandbox := t.TempDir()
	oldDir := filepath.Join(sandbox, "March7thHoney-4.7.0")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "March7thHoney.exe"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := configLike()
	cfg.ServerPath = oldDir
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	payload := serverZipFixture(t)
	sum := sha256.Sum256(payload)
	digest := "sha256:" + hex.EncodeToString(sum[:])
	var downloads atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/Mar7thDev/March7thHoney/releases", func(w http.ResponseWriter, r *http.Request) {
		host := "http://" + r.Host
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"tag_name":     "prod-4.8.0",
			"html_url":     "https://github.com/Mar7thDev/March7thHoney/releases/tag/prod-4.8.0",
			"body":         "4.8.0 正式服",
			"published_at": "2026-12-23T08:36:43Z",
			"assets": []map[string]any{{
				"name":                 "win-x64.zip",
				"browser_download_url": host + "/releases/download/prod-4.8.0/win-x64.zip",
				"size":                 len(payload),
				"digest":               digest,
			}},
		}})
	})
	mux.HandleFunc("/releases/download/prod-4.8.0/win-x64.zip", func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		_, _ = w.Write(payload)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	oldGate := serverUpdateGate
	serverUpdateGate = func() error { return nil }
	defer func() { serverUpdateGate = oldGate }()

	l := &Launcher{srvAPIBase: srv.URL}

	st, err := l.CheckServerUpdate()
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	if st.Latest != "4.8.0" || st.Tag != "prod-4.8.0" || st.Current != "4.7.0" || !st.Available || st.Installed || st.Error != "" {
		t.Fatalf("检查结果不对: %+v", st)
	}
	if st.AssetURL == "" || st.SHA256 != strings.TrimPrefix(digest, "sha256:") || st.Size != int64(len(payload)) {
		t.Fatalf("缓存里缺取件信息: %+v", st)
	}

	// 快照路径只读缓存，不联网；状态与检查结果一致。
	snapStatus := l.serverUpdateStatus()
	if snapStatus.Latest != "4.8.0" || !snapStatus.Available || snapStatus.Current != "4.7.0" {
		t.Fatalf("只读状态不对: %+v", snapStatus)
	}

	prog, err := l.InstallServerUpdate()
	if err != nil {
		t.Fatalf("安装失败: %v", err)
	}
	if prog.Stage != "done" || prog.Version != "4.8.0" {
		t.Fatalf("安装结果不对: %+v", prog)
	}

	newDir := filepath.Join(sandbox, "March7thHoney-4.8.0")
	for _, name := range []string{"March7thHoney.exe", "Config/Resource.bin"} {
		if _, err := os.Stat(filepath.Join(newDir, name)); err != nil {
			t.Fatalf("新版本缺少 %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(oldDir, "March7thHoney.exe")); err != nil {
		t.Fatalf("旧版本目录应保留: %v", err)
	}
	gotCfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if gotCfg.ServerPath != newDir {
		t.Fatalf("配置应切到新目录 %s，实际 %s", newDir, gotCfg.ServerPath)
	}
	// 下载暂存 zip 应清理掉，Sandbox 里不留解压临时目录。
	if entries, _ := os.ReadDir(sandbox); len(entries) != 2 {
		t.Fatalf("Sandbox 应只有新旧两个版本目录，实际 %d 项", len(entries))
	}
	updDir := filepath.Join(cfgDir, "server-updates")
	if entries, err := os.ReadDir(updDir); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".zip") {
				t.Fatalf("更新暂存 zip 未清理: %s", e.Name())
			}
		}
	}

	after := l.serverUpdateStatus()
	if after.Current != "4.8.0" || after.Available || !after.Installed {
		t.Fatalf("安装后的状态不对: %+v", after)
	}
	if _, err := l.InstallServerUpdate(); err == nil || !strings.Contains(err.Error(), "已是最新") {
		t.Fatalf("已是最新时应明确报错，实际: %v", err)
	}

	// 切回 4.7.0：再次检查/安装应识别 4.8.0 已安装，只切换、不重复下载。
	gotCfg.ServerPath = oldDir
	if err := gotCfg.Save(); err != nil {
		t.Fatal(err)
	}
	back := l.serverUpdateStatus()
	if !back.Available || !back.Installed || back.Current != "4.7.0" {
		t.Fatalf("切回旧版后状态不对: %+v", back)
	}
	before := downloads.Load()
	if _, err := l.InstallServerUpdate(); err != nil {
		t.Fatalf("已安装时切换失败: %v", err)
	}
	if downloads.Load() != before {
		t.Fatal("目标版本已安装时不应重复下载")
	}
	if gotCfg, _ := config.Load(); gotCfg.ServerPath != newDir {
		t.Fatalf("应切回 4.8.0，实际 %s", gotCfg.ServerPath)
	}
}

// 检查失败时保留上次成功结论，只记录错误（网络抖动不应把「有新版」抹掉）。
func TestServerUpdateCheckFailureKeepsLastResult(t *testing.T) {
	useTempConfigDir(t)
	var fail atomic.Bool
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"tag_name": "prod-4.8.0",
			"html_url": "https://github.com/Mar7thDev/March7thHoney/releases/tag/prod-4.8.0",
			"assets": []map[string]any{{
				"name": "win-x64.zip", "size": 1, "digest": "sha256:" + strings.Repeat("b", 64),
				"browser_download_url": "https://github.com/Mar7thDev/March7thHoney/releases/download/prod-4.8.0/win-x64.zip",
			}},
		}})
	}))
	defer srv.Close()

	l := &Launcher{srvAPIBase: srv.URL}
	if _, err := l.CheckServerUpdate(); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	st, err := l.CheckServerUpdate()
	if err != nil {
		t.Fatalf("检查失败应写入状态而不是抛错: %v", err)
	}
	if st.Error == "" || !strings.Contains(st.Error, "500") {
		t.Fatalf("应记录 HTTP 错误: %+v", st)
	}
	if st.Latest != "4.8.0" {
		t.Fatalf("失败不应丢弃上次成功结论: %+v", st)
	}
}

func TestInstalledServerVersionFromHotfixOrDirName(t *testing.T) {
	root := t.TempDir()
	named := filepath.Join(root, "March7thHoney-4.8.0")
	if err := os.MkdirAll(named, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := installedServerVersion(named); got != "4.8.0" {
		t.Fatalf("没启动过的目录按命名取版本，实际 %q", got)
	}

	withHotfix := filepath.Join(root, "custom-dir")
	if err := os.MkdirAll(filepath.Join(withHotfix, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	hotfix := map[string]any{"HotfixData": map[string]any{"CNPRODWin4.9.0": map[string]any{}}}
	raw, _ := json.Marshal(hotfix)
	if err := os.WriteFile(filepath.Join(withHotfix, "Config", "Hotfix.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := installedServerVersion(withHotfix); got != "4.9.0" {
		t.Fatalf("应优先读 Hotfix 声明，实际 %q", got)
	}

	if got := installedServerVersion(filepath.Join(root, "whatever")); got != "" {
		t.Fatalf("认不出时应返回空串，实际 %q", got)
	}
	if got := installedServerVersion(""); got != "" {
		t.Fatalf("空目录应返回空串，实际 %q", got)
	}
}

// 真实上游端到端验收：需 SW_SERVER_REAL=1。会下载约 80 MB 并解压到临时 Sandbox。
func TestServerUpdateRealUpstream(t *testing.T) {
	if os.Getenv("SW_SERVER_REAL") != "1" {
		t.Skip("未设置 SW_SERVER_REAL")
	}
	useTempConfigDir(t)
	closeSharedLauncherStoreForTest(t)
	sandbox := t.TempDir()
	oldDir := filepath.Join(sandbox, "March7thHoney-4.7.0")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "March7thHoney.exe"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := configLike()
	cfg.ServerPath = oldDir
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	oldGate := serverUpdateGate
	serverUpdateGate = func() error { return nil }
	defer func() { serverUpdateGate = oldGate }()

	l := &Launcher{}
	st, err := l.CheckServerUpdate()
	if err != nil {
		t.Fatalf("真实检查失败: %v", err)
	}
	if st.Error != "" {
		t.Fatalf("真实检查报错: %s", st.Error)
	}
	if update.Compare(st.Latest, "4.8.0") < 0 {
		t.Fatalf("应至少发现 4.8.0，实际 %s", st.Latest)
	}
	if st.Current != "4.7.0" || !st.Available || st.Installed {
		t.Fatalf("检查状态不对: %+v", st)
	}
	t.Logf("real check: latest=%s tag=%s size=%d sha256=%s", st.Latest, st.Tag, st.Size, st.SHA256)

	prog, err := l.InstallServerUpdate()
	if err != nil {
		t.Fatalf("真实安装失败: %v", err)
	}
	if prog.Stage != "done" || prog.Version != st.Latest {
		t.Fatalf("安装结果不对: %+v", prog)
	}
	target := filepath.Join(sandbox, "March7thHoney-"+st.Latest)
	for _, name := range []string{"March7thHoney.exe", filepath.Join("Config", "Resource.bin")} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Fatalf("新版本缺少 %s: %v", name, err)
		}
	}
	gotCfg, err := config.Load()
	if err != nil || gotCfg.ServerPath != target {
		t.Fatalf("配置未切换到新目录: err=%v path=%s", err, gotCfg.ServerPath)
	}
	after := l.serverUpdateStatus()
	if after.Current != st.Latest || after.Available || !after.Installed {
		t.Fatalf("安装后状态不对: %+v", after)
	}
	if _, err := l.InstallServerUpdate(); err == nil || !strings.Contains(err.Error(), "已是最新") {
		t.Fatalf("已是最新时应明确报错，实际: %v", err)
	}
}
