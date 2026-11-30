package update

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func newLatestChecker(t *testing.T, handler http.HandlerFunc) (*Checker, func()) {
	t.Helper()
	srv := newTestServer(t, handler)
	return &Checker{
		Current: "0.7.1",
		Cache:   filepath.Join(t.TempDir(), "update.json"),
		Client:  srv.Client(),
		APIBase: srv.URL,
	}, srv.Close
}

func TestLatestReleaseFromRelease(t *testing.T) {
	c, done := newLatestChecker(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases/latest" {
			t.Errorf("路径: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(releaseJSON{
			TagName: "v1.3.3", TargetCommitish: "abc123", HTMLURL: "https://example.com/r",
		})
	})
	defer done()

	lt, err := c.LatestRelease(context.Background(), "owner/repo")
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if lt.Tag != "1.3.3" {
		t.Fatalf("Tag = %q", lt.Tag)
	}
	if lt.Commit != "abc123" {
		t.Fatalf("Commit = %q", lt.Commit)
	}
}

func TestLatestReleaseFallsBackToTags(t *testing.T) {
	c, done := newLatestChecker(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo/releases/latest":
			w.WriteHeader(http.StatusNotFound)
		case "/repos/owner/repo/tags":
			_ = json.NewEncoder(w).Encode([]tagJSON{{Name: "v1.2.0"}, {Name: "v1.3.0"}, {Name: "v1.1.9"}})
		}
	})
	defer done()

	lt, err := c.LatestRelease(context.Background(), "owner/repo")
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if lt.Tag != "1.3.0" {
		t.Fatalf("应取最高 tag，实际 %q", lt.Tag)
	}
}

func TestLatestReleasePrivateRepo(t *testing.T) {
	c, done := newLatestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer done()

	if _, err := c.LatestRelease(context.Background(), "owner/private"); err == nil {
		t.Fatal("两处 404 应报错")
	}
}

// 单个仓库失败不影响其他仓库，错误按仓库记录。
func TestRefreshComponentsIsolatesFailures(t *testing.T) {
	c, done := newLatestChecker(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/ok/repo/releases/latest" {
			_ = json.NewEncoder(w).Encode(releaseJSON{TagName: "v2.0.0"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	defer done()

	cc := c.RefreshComponents(context.Background(), []string{"ok/repo", "bad/repo", ""})
	if lt, ok := cc.ByRepo["ok/repo"]; !ok || lt.Tag != "2.0.0" {
		t.Fatalf("成功仓库应有结果: %+v", cc.ByRepo)
	}
	if _, bad := cc.Errors["bad/repo"]; !bad {
		t.Fatal("失败仓库应记录错误")
	}
	if len(cc.ByRepo)+len(cc.Errors) != 2 {
		t.Fatalf("空仓库名应被跳过: %+v", cc)
	}
}

func TestComponentCacheRoundTrip(t *testing.T) {
	c, done := newLatestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(releaseJSON{TagName: "v3.0.0"})
	})
	defer done()

	c.RefreshComponents(context.Background(), []string{"a/b"})

	// 重新建一个 Checker，只读缓存——模拟界面刷新
	c2 := &Checker{Cache: c.Cache}
	cc := c2.ReadComponentCache()
	if lt, ok := cc.ByRepo["a/b"]; !ok || lt.Tag != "3.0.0" {
		t.Fatalf("缓存内容不对: %+v", cc)
	}
	if cc.CheckedAt.IsZero() {
		t.Fatal("应记录检查时间")
	}
}

// 真实查询外部组件的上游：M7H 与 XXMI 都是公开仓。
func TestLatestReleaseRealPublicRepos(t *testing.T) {
	if os.Getenv("SW_UPDATE_REAL") != "1" {
		t.Skip("未设置 SW_UPDATE_REAL")
	}
	c := &Checker{Current: "0.7.1", Cache: filepath.Join(t.TempDir(), "u.json")}
	for _, repo := range []string{"Mar7thDev/March7thHoney", "SpectrumQT/XXMI-Launcher"} {
		lt, err := c.LatestRelease(context.Background(), repo)
		if err != nil {
			t.Errorf("%s: %v", repo, err)
			continue
		}
		t.Logf("%s → tag=%q commit=%.8s url=%s", repo, lt.Tag, lt.Commit, lt.URL)
	}
}
