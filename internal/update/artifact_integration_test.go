package update

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 这一段刻意**不用手工构造的 zip 与哈希**。
//
// 手工构造只能证明「如果产物长这样，更新器就能用」；而 R6-01 的缺陷恰恰是
// 「打包脚本产出的东西长成另一个样子」。所以这里直接拿 dist/ 里真实的产物跑。
//
// 定位顺序：SW_PACKAGE_DIR → 从当前目录向上找 dist/。找不到就跳过并说明原因，
// 不假装通过。
func findDist(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("SW_PACKAGE_DIR"); dir != "" {
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
		t.Fatalf("SW_PACKAGE_DIR 指向的目录不存在: %s", dir)
	}

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, "dist")
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate
		}
		// Never inspect a parent checkout's artifacts from a nested worktree.
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Skip("没有找到 dist/，先执行 scripts/package.ps1 再跑这条集成测试")
	return ""
}

// artifactSet 是一套真实发布产物。
type artifactSet struct {
	zipPath  string
	zipName  string
	zipBytes []byte
	sumsBody string
	sumsPath string
}

func loadArtifacts(t *testing.T) artifactSet {
	t.Helper()
	dist := findDist(t)

	entries, err := os.ReadDir(dist)
	if err != nil {
		t.Fatal(err)
	}

	var zips []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
			zips = append(zips, e.Name())
		}
	}
	if len(zips) != 1 {
		t.Fatalf("dist/ 里应恰好一个 zip，实际 %d 个：%v（先清理旧产物）", len(zips), zips)
	}

	sumsPath := filepath.Join(dist, "checksums.txt")
	sumsBytes, err := os.ReadFile(sumsPath)
	if err != nil {
		t.Fatalf("dist/checksums.txt 读不到: %v", err)
	}

	zipPath := filepath.Join(dist, zips[0])
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}

	return artifactSet{
		zipPath:  zipPath,
		zipName:  zips[0],
		zipBytes: zipBytes,
		sumsBody: string(sumsBytes),
		sumsPath: sumsPath,
	}
}

// serveArtifacts 把真实产物通过本地 HTTP 提供出去，模拟一个发布源。
func serveArtifacts(t *testing.T, a artifactSet, mutate func(zip []byte, sums string) ([]byte, string)) (*Checker, *Release, func()) {
	t.Helper()
	zipBody, sumsBody := a.zipBytes, a.sumsBody
	if mutate != nil {
		zipBody, sumsBody = mutate(a.zipBytes, a.sumsBody)
	}

	var srvURL string
	srv := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/pkg.zip"):
			_, _ = w.Write(zipBody)
		case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
			_, _ = w.Write([]byte(sumsBody))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	srvURL = srv.URL

	rel := &Release{
		TagName: "v-real",
		Assets: []Asset{
			{Name: a.zipName, URL: srvURL + "/pkg.zip", Size: int64(len(zipBody))},
			{Name: "checksums.txt", URL: srvURL + "/checksums.txt"},
		},
	}
	c := &Checker{Current: "0.8.0", Client: srv.Client()}
	return c, rel, srv.Close
}

// 真实产物必须能通过：选包 → 下载 → 校验和 → 解压。
func TestRealArtifactPassesVerification(t *testing.T) {
	a := loadArtifacts(t)
	c, rel, done := serveArtifacts(t, a, nil)
	defer done()

	plan, err := PlanFrom(*rel, "0.8.0")
	if err != nil {
		t.Fatalf("从真实发布挑包失败: %v", err)
	}
	if plan.AssetName != a.zipName {
		t.Fatalf("挑错包: %q，期望 %q", plan.AssetName, a.zipName)
	}

	staged, err := Fetch(context.Background(), c, plan, t.TempDir())
	if err != nil {
		t.Fatalf("真实产物未通过校验: %v", err)
	}
	info, err := os.Stat(staged.Exe)
	if err != nil {
		t.Fatalf("解出的程序不存在: %v", err)
	}
	if info.Size() <= 0 {
		t.Fatal("解出的程序为空")
	}
	head := make([]byte, 2)
	f, _ := os.Open(staged.Exe)
	_, _ = f.Read(head)
	f.Close()
	if head[0] != 'M' || head[1] != 'Z' {
		t.Fatalf("解出的不是 PE 文件: %v", head)
	}
}

// 清单缺失：必须在下载前拒绝。
func TestRealArtifactRejectsMissingChecksums(t *testing.T) {
	a := loadArtifacts(t)
	_, rel, done := serveArtifacts(t, a, nil)
	defer done()

	// 去掉 checksums 资产
	rel.Assets = []Asset{{Name: a.zipName, URL: rel.Assets[0].URL}}
	if _, err := PlanFrom(*rel, "0.8.0"); err == nil {
		t.Fatal("缺 checksums.txt 应拒绝")
	}
}

// 清单里的文件名与资产名不一致：拒绝。
func TestRealArtifactRejectsNameMismatch(t *testing.T) {
	a := loadArtifacts(t)
	c, rel, done := serveArtifacts(t, a, func(zip []byte, sums string) ([]byte, string) {
		// 把清单里的文件名换成别的
		lines := strings.Split(strings.TrimSpace(sums), "\n")
		parts := strings.Fields(lines[0])
		return zip, parts[0] + "  some-other-file.zip\n"
	})
	defer done()

	plan, err := PlanFrom(*rel, "0.8.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(), c, plan, t.TempDir()); err == nil {
		t.Fatal("文件名不符应拒绝")
	}
}

// ZIP 被改了一个字节：摘要对不上，拒绝。
func TestRealArtifactRejectsTamperedZip(t *testing.T) {
	a := loadArtifacts(t)
	c, rel, done := serveArtifacts(t, a, func(zip []byte, sums string) ([]byte, string) {
		tampered := make([]byte, len(zip))
		copy(tampered, zip)
		tampered[len(tampered)/2] ^= 0xFF
		return tampered, sums
	})
	defer done()

	plan, _ := PlanFrom(*rel, "0.8.0")
	if _, err := Fetch(context.Background(), c, plan, t.TempDir()); err == nil {
		t.Fatal("被篡改的 ZIP 应被拒绝")
	}
}

// 摘要被改成别的：同样拒绝。
func TestRealArtifactRejectsWrongDigest(t *testing.T) {
	a := loadArtifacts(t)
	c, rel, done := serveArtifacts(t, a, func(zip []byte, sums string) ([]byte, string) {
		fake := strings.Repeat("a", 64)
		return zip, fake + "  " + a.zipName + "\n"
	})
	defer done()

	plan, _ := PlanFrom(*rel, "0.8.0")
	if _, err := Fetch(context.Background(), c, plan, t.TempDir()); err == nil {
		t.Fatal("摘要不符应拒绝")
	}
}

// 发布里同时有旧版本 zip 时，必须挑当前版本那个。
func TestRealArtifactPrefersCurrentVersion(t *testing.T) {
	a := loadArtifacts(t)
	_, rel, done := serveArtifacts(t, a, nil)
	defer done()

	// 版本号从真实产物名解析，避免把某一版的数字写死在测试里
	version := versionFromAssetName(a.zipName)
	if version == "" {
		t.Fatalf("无法从 %q 解析版本", a.zipName)
	}

	rel.Assets = append([]Asset{
		{Name: "SilverWolfLauncher-0.0.1-win-x64.zip", URL: "http://example.invalid/old.zip"},
	}, rel.Assets...)

	plan, err := PlanFrom(*rel, version)
	if err != nil {
		t.Fatal(err)
	}
	if plan.AssetName != a.zipName {
		t.Fatalf("混入旧版本后挑错包: %q，期望 %q", plan.AssetName, a.zipName)
	}
}

// versionFromAssetName 从 SilverWolfLauncher-<ver>-win-x64.zip 里取版本。
func versionFromAssetName(name string) string {
	parts := strings.Split(strings.TrimSuffix(name, ".zip"), "-")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}
