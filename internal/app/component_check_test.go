package app

import (
	"testing"

	"silver-wolf-launcher/internal/update"
)

// 真实上游的 target_commitish 是 "main"，不是 commit hash。
// 拿它和本地构建哈希比对会得出「有更新」——这是假阳性，必须挡住。
func TestApplyComponentLatestNoFalsePositiveOnBranchName(t *testing.T) {
	rows := []ComponentRow{
		{ID: "server", LocalVersion: "1.0.0+d729daba9604e1e183e52519d0bc5590cb6f2bef", Status: "ok"},
	}
	cc := update.ComponentCache{
		ByRepo: map[string]update.Latest{
			"Mar7thDev/March7thHoney": {Repo: "Mar7thDev/March7thHoney", Tag: "1.3.2", Commit: "main"},
		},
		Errors: map[string]string{},
	}
	applyComponentLatest(rows, map[string]string{"server": "Mar7thDev/March7thHoney"}, cc)

	if rows[0].Status == "update" {
		t.Fatal("不得因为 target_commitish=main 就判定有更新")
	}
	if rows[0].LatestVersion != "1.3.2" {
		t.Fatalf("上游版本应展示，实际 %q", rows[0].LatestVersion)
	}
	if rows[0].Message == "" {
		t.Fatal("应说明为什么没有自动判断")
	}
}

// SRMI 的本地版本是 3DMigoto DLL 版本，上游是 XXMI 启动器版本，不同源。
func TestApplyComponentLatestSRMIHasNoComparison(t *testing.T) {
	rows := []ComponentRow{{ID: "srmi", LocalVersion: "1.3.3.0", Status: "ok"}}
	cc := update.ComponentCache{
		ByRepo: map[string]update.Latest{
			"SpectrumQT/XXMI-Launcher": {Repo: "SpectrumQT/XXMI-Launcher", Tag: "2.5.0"},
		},
		Errors: map[string]string{},
	}
	applyComponentLatest(rows, map[string]string{"srmi": "SpectrumQT/XXMI-Launcher"}, cc)

	if rows[0].Status == "update" {
		t.Fatal("不同源的版本号不得判定为可更新")
	}
	if rows[0].LatestVersion != "2.5.0" {
		t.Fatalf("上游版本应展示，实际 %q", rows[0].LatestVersion)
	}
}

// 查询失败时说明原因，不能默默留空。
func TestApplyComponentLatestReportsError(t *testing.T) {
	rows := []ComponentRow{{ID: "srmi", LocalVersion: "1.3.3.0", Status: "ok"}}
	cc := update.ComponentCache{
		ByRepo: map[string]update.Latest{},
		Errors: map[string]string{"a/b": "查询失败: HTTP 403"},
	}
	applyComponentLatest(rows, map[string]string{"srmi": "a/b"}, cc)

	if rows[0].Status != "unknown" {
		t.Fatalf("失败应标为 unknown，实际 %q", rows[0].Status)
	}
	if rows[0].Status == "update" {
		t.Fatal("失败不得判定为可更新")
	}
}
