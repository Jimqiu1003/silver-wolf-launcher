package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.7.1", "0.7.0", 1},
		{"0.7.0", "0.7.1", -1},
		{"0.7.1", "0.7.1", 0},
		{"v0.8.0", "0.7.9", 1},
		{"1.0.0", "0.99.99", 1},
		{"0.7", "0.7.0", 0},       // 缺位按 0
		{"0.7.10", "0.7.9", 1},    // 数值比较，不是字典序
		{"0.7.1-rc1", "0.7.1", 0}, // 预发布后缀忽略
		{"", "0.0.1", -1},
		{"1.2.beta", "1.2.0", 0}, // 非数字段按 0
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func newTestChecker(t *testing.T, handler http.HandlerFunc) (*Checker, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	dir := t.TempDir()
	return &Checker{
		Repo:    "owner/repo",
		Current: "0.7.1",
		Cache:   filepath.Join(dir, "update.json"),
		TTL:     time.Hour,
		Client:  srv.Client(),
		APIBase: srv.URL,
	}, srv
}

func TestRefreshFindsNewerVersion(t *testing.T) {
	c, srv := newTestChecker(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases/latest" {
			t.Errorf("路径不对: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v0.8.0",
			HTMLURL: "https://example.com/rel",
			Body:    "# 标题\n\n- 改动一\n- 改动二",
		})
	})
	defer srv.Close()

	st := c.Refresh(context.Background())
	if st.Error != "" {
		t.Fatalf("不应有错误: %s", st.Error)
	}
	if st.Latest != "0.8.0" {
		t.Fatalf("Latest = %q", st.Latest)
	}
	if !st.Available {
		t.Fatal("0.8.0 应判定为可更新")
	}
	if st.URL != "https://example.com/rel" {
		t.Fatalf("URL = %q", st.URL)
	}
}

func TestRefreshSameVersionNotAvailable(t *testing.T) {
	c, srv := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{TagName: "v0.7.1"})
	})
	defer srv.Close()

	st := c.Refresh(context.Background())
	if st.Available {
		t.Fatal("同版本不应判定为可更新")
	}
}

// 没有 Release 对象但这仓库有 git tag：不该报错，退到 tags 取版本号。
func TestNoReleaseFallsBackToTags(t *testing.T) {
	c, srv := newTestChecker(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/owner/repo/releases/latest":
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/repos/owner/repo/tags":
			_ = json.NewEncoder(w).Encode([]map[string]string{
				{"name": "v0.7.0"}, {"name": "v0.8.0"}, {"name": "v0.6.4"},
			})
		default:
			t.Errorf("意外的路径: %s", r.URL.Path)
		}
	})
	defer srv.Close()

	st := c.Refresh(context.Background())
	if st.Error != "" {
		t.Fatalf("有 tag 时不应报错: %s", st.Error)
	}
	if st.Latest != "0.8.0" {
		t.Fatalf("应取最高 tag 0.8.0，实际 %q", st.Latest)
	}
	if !st.Available {
		t.Fatal("0.8.0 应判定为可更新")
	}
}

// 两处都 404：仓库私有或不存在。必须明确报错，
// 不能静默当成「没有新版」——那会让用户以为检查在正常工作。
func TestPrivateRepoReportsClearError(t *testing.T) {
	c, srv := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer srv.Close()

	st := c.Refresh(context.Background())
	if st.Error == "" {
		t.Fatal("两处 404 应报错")
	}
	if !strings.Contains(st.Error, "无法匿名访问") {
		t.Fatalf("错误信息应说明是访问问题，实际: %s", st.Error)
	}
}

// 网络失败时保留上一次的成功结论，只把错误记下来。
func TestRefreshKeepsPreviousResultOnFailure(t *testing.T) {
	c, srv := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{TagName: "v0.9.0"})
	})
	st := c.Refresh(context.Background())
	if !st.Available {
		t.Fatal("第一次应成功")
	}
	srv.Close() // 之后所有请求都会失败

	st2 := c.Refresh(context.Background())
	if st2.Error == "" {
		t.Fatal("应记录错误")
	}
	if st2.Latest != "0.9.0" {
		t.Fatalf("应保留上次结论，实际 Latest=%q", st2.Latest)
	}
}

func TestCachedDoesNotHitNetwork(t *testing.T) {
	hits := 0
	c, srv := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_ = json.NewEncoder(w).Encode(Release{TagName: "v0.8.0"})
	})
	defer srv.Close()

	// 从未检查过时，Cached 不应发请求
	if st := c.Cached(); hits != 0 {
		t.Fatalf("Cached 不应发起请求，hits=%d", hits)
	} else if st.Error != "" && st.Latest != "" {
		t.Fatal("无缓存时应返回空结论")
	}

	c.Refresh(context.Background())
	if hits != 1 {
		t.Fatalf("Refresh 应只请求一次，hits=%d", hits)
	}

	// 再取缓存，仍然不请求
	if st := c.Cached(); st.Latest != "0.8.0" {
		t.Fatalf("缓存内容不对: %+v", st)
	}
	if hits != 1 {
		t.Fatalf("Cached 又发了请求，hits=%d", hits)
	}
}

func TestStatusUsesCacheWithinTTL(t *testing.T) {
	hits := 0
	c, srv := newTestChecker(t, func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_ = json.NewEncoder(w).Encode(Release{TagName: "v0.8.0"})
	})
	defer srv.Close()

	c.Status(context.Background())
	c.Status(context.Background())
	if hits != 1 {
		t.Fatalf("TTL 内应复用缓存，hits=%d", hits)
	}

	// TTL 设为 0 之后每次都刷新
	c.TTL = time.Nanosecond
	time.Sleep(2 * time.Millisecond)
	c.Status(context.Background())
	if hits != 2 {
		t.Fatalf("超过 TTL 应重新请求，hits=%d", hits)
	}
}

func TestCacheSurvivesCorruption(t *testing.T) {
	dir := t.TempDir()
	c := &Checker{Repo: "o/r", Current: "0.7.1", Cache: filepath.Join(dir, "u.json")}
	if err := os.WriteFile(c.Cache, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := c.Cached(); st.Latest != "" && st.Error != "" {
		t.Fatal("损坏缓存应被当作无缓存")
	}
}

// 真实 API 验证：需要 SW_UPDATE_REAL=1，默认跳过。
//
// 这条用例会真的打 GitHub，用于确认「字段名有没有变、鉴权头要不要」这类
// 只能靠真实响应才暴露的问题。单测用 httptest 覆盖不到这些。
func TestRefreshAgainstRealGitHub(t *testing.T) {
	if os.Getenv("SW_UPDATE_REAL") != "1" {
		t.Skip("未设置 SW_UPDATE_REAL")
	}
	c := &Checker{
		Repo:    "Jimqiu1003/silver-wolf-launcher",
		Current: "0.7.1",
		Cache:   filepath.Join(t.TempDir(), "u.json"),
	}
	st := c.Refresh(context.Background())
	// 仓库私有或不存在时会给出明确的「无法匿名访问」，那也是正确结果；
	// 这里只要求「要么拿到版本号，要么错误信息说清楚原因」。
	if st.Error != "" && !strings.Contains(st.Error, "无法匿名访问") {
		t.Fatalf("真实查询失败: %s", st.Error)
	}
	t.Logf("上游最新=%q 本地=%q 可更新=%v 错误=%q url=%s",
		st.Latest, st.Current, st.Available, st.Error, st.URL)
}

// newTestServer 起一个 httptest 服务器，供 latest_test 使用。
func newTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(handler)
}
