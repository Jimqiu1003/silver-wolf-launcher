package app

import (
	"strings"
	"testing"

	"silver-wolf-launcher/internal/update"
)

// 服务端行比较的是声明支持的游戏版本与 prod-* 正式服版本（都是 4.x）。
func TestApplyComponentLatestServerComparesProdVersion(t *testing.T) {
	rows := []ComponentRow{
		{ID: "server", LocalVersion: "4.7.0", Status: "ok"},
	}
	cc := update.ComponentCache{
		ByRepo: map[string]update.Latest{
			"Mar7thDev/March7thHoney": {Repo: "Mar7thDev/March7thHoney", Tag: "4.8.0"},
		},
		Errors: map[string]string{},
	}
	applyComponentLatest(rows, map[string]string{"server": "Mar7thDev/March7thHoney"}, cc)

	if rows[0].Status != "update" {
		t.Fatalf("本地 4.7.0、上游正式服 4.8.0 应判定可更新，实际 %q", rows[0].Status)
	}
	if rows[0].LatestVersion != "4.8.0" {
		t.Fatalf("上游版本应展示，实际 %q", rows[0].LatestVersion)
	}
	if !strings.Contains(rows[0].Message, "4.8.0") {
		t.Fatalf("说明里应写出上游版本，实际 %q", rows[0].Message)
	}
}

// 本地已是最新正式服时不能反向提示更新。
func TestApplyComponentLatestServerAlreadyLatest(t *testing.T) {
	rows := []ComponentRow{
		{ID: "server", LocalVersion: "4.8.0", Status: "ok"},
	}
	cc := update.ComponentCache{
		ByRepo: map[string]update.Latest{
			"Mar7thDev/March7thHoney": {Repo: "Mar7thDev/March7thHoney", Tag: "4.8.0"},
		},
		Errors: map[string]string{},
	}
	applyComponentLatest(rows, map[string]string{"server": "Mar7thDev/March7thHoney"}, cc)

	if rows[0].Status == "update" {
		t.Fatal("同版本不应判定为可更新")
	}
	if !strings.Contains(rows[0].Message, "已是最新") {
		t.Fatalf("应说明已是最新，实际 %q", rows[0].Message)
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
