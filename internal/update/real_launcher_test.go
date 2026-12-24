package update

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 真实上游的启动器自更新验收：需 SW_UPDATE_REAL=1。会从 GitHub 下载约 13 MB 的
// 已发布 ZIP，并走完整校验链（checksums.txt + Ed25519 签名清单 + PE 检查）。
// 使用一个比最新发布更低的 Current，让 0.9.12 成为合法目标。
func TestFetchRealLauncherRelease(t *testing.T) {
	if os.Getenv("SW_UPDATE_REAL") != "1" {
		t.Skip("未设置 SW_UPDATE_REAL")
	}
	c := &Checker{
		Repo:    "Jimqiu1003/silver-wolf-launcher",
		Current: "0.9.11",
		Trust:   DefaultTrust(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	rel, err := c.ReleaseDetail(ctx, "0.9.12")
	if err != nil {
		t.Fatalf("取真实发布失败: %v", err)
	}
	plan, err := PlanFrom(rel, "0.9.12")
	if err != nil {
		t.Fatalf("构造更新计划失败: %v", err)
	}
	if plan.ManifestURL == "" || plan.SignatureURL == "" {
		t.Fatal("真实发布缺 manifest.json / manifest.sig")
	}
	staged, err := FetchWith(ctx, c, plan, filepath.Join(t.TempDir(), "updates"), FetchOptions{})
	if err != nil {
		t.Fatalf("真实下载/校验失败: %v", err)
	}
	if staged.Version != "0.9.12" || !staged.Record.Verified || !staged.Record.Signed {
		t.Fatalf("校验结论不对: %+v", staged.Record)
	}
	if _, err := os.Stat(staged.Exe); err != nil {
		t.Fatalf("暂存 exe 不存在: %v", err)
	}
	t.Logf("real launcher staged: version=%s exe=%s zip_sha256=%s", staged.Version, filepath.Base(staged.Exe), staged.Record.SHA256)
}
