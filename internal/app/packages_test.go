package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/uiview"
)

// 「用户跳过了某个版本」必须能显示出来。
//
// 这条测试挡的是原始缺陷：views.go 把 Skipped 写死成 ""，于是
// packages.State 里那套 skipped 判决形同虚设——用户跳过之后，
// 界面照样反复提示「可更新」。
//
// 数据来源是 XXMI 配置 Packages 段的 skipped_version（XXMI 自己写的字段）。
func TestPackagesSkippedComesFromXXMIConfig(t *testing.T) {
	appData, srmi := writeXXMIFixture(t, `{
      "Packages": {"packages": {"SRMI": {
        "latest_version": "2.4.4",
        "skipped_version": "2.4.4",
        "deployed_version": "2.4.3"
      }}},
      "Importers": {"SRMI": {"Importer": {"importer_folder": "SRMI/"}}}
    }`)
	t.Setenv("AppData", appData)
	writeAppConfig(t, appData, srmi)

	v := (&Launcher{}).Packages()
	if v.State != uiview.OK {
		t.Fatalf("应可用，实际 %s（%s）", v.State, v.Message)
	}

	row, ok := findPackage(v.Value, "srmi")
	if !ok {
		t.Fatalf("应包含 srmi 行，实际 %+v", v.Value)
	}
	if row.Verdict != "skipped" {
		t.Fatalf("跳过最新版后判决应为 skipped，实际 %q（%s）", row.Verdict, row.Message)
	}
	if row.Skipped != "2.4.4" {
		t.Errorf("skipped 应来自配置，实际 %q", row.Skipped)
	}
	if row.Prompt {
		t.Error("已跳过的版本不应再提示更新")
	}
	if !strings.Contains(row.Message, "跳过") {
		t.Errorf("说明要让用户看出是自己跳过的，实际 %q", row.Message)
	}
}

// 三个版本值都取自 XXMI（同源），否则相等比较永远不成立。
func TestPackagesUsesXXMITripleForSRMI(t *testing.T) {
	appData, srmi := writeXXMIFixture(t, `{
      "Packages": {"packages": {"SRMI": {
        "latest_version": "2.4.3",
        "skipped_version": "",
        "deployed_version": "2.4.3"
      }}},
      "Importers": {"SRMI": {"Importer": {"importer_folder": "SRMI/"}}}
    }`)
	t.Setenv("AppData", appData)
	writeAppConfig(t, appData, srmi)

	v := (&Launcher{}).Packages()
	row, ok := findPackage(v.Value, "srmi")
	if !ok {
		t.Fatalf("应包含 srmi 行，实际 %+v", v.Value)
	}
	if row.Latest != "2.4.3" || row.Deployed != "2.4.3" {
		t.Fatalf("latest/deployed 应取自 XXMI 配置，实际 %+v", row)
	}
	if row.Verdict != "current" {
		t.Errorf("同版本应为 current，实际 %q（%s）", row.Verdict, row.Message)
	}
}

// 没有 XXMI 配置时：跳过信息不可知 → 留空，但行的结论仍要给出。
//
// 这是「不编数据」的边界：宁可不显示跳过，也不要造一个来源。
func TestPackagesWithoutXXMIConfigLeavesSkippedEmpty(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	writeAppConfig(t, dir, filepath.Join(dir, "standalone-srmi"))

	v := (&Launcher{}).Packages()
	if v.State != uiview.OK {
		t.Fatalf("没有 XXMI 配置也应有结论，实际 %s（%s）", v.State, v.Message)
	}
	for _, row := range v.Value {
		if row.Skipped != "" {
			t.Errorf("没有来源时 skipped 必须为空，%s 实际 %q", row.Key, row.Skipped)
		}
	}
}

// XXMI 里没有对应包的组件（ca / cyrenehook / server）不该被硬套一个包名。
func TestPackagesDoesNotInventXXMIPackages(t *testing.T) {
	if _, ok := xxmiPackageKey["launcher"]; ok {
		t.Fatal("launcher 不该映射到 XXMI 的 Launcher 包：那是 XXMI 启动器自己的版本")
	}
	if _, ok := xxmiPackageKey["ca"]; ok {
		t.Fatal("根证书不是 XXMI 包")
	}
	if got := xxmiPackageKey["srmi"]; got != "SRMI" {
		t.Fatalf("srmi 应映射到 SRMI，实际 %q", got)
	}
}

// writeXXMIFixture 造一个 XXMI 布局：<appData>/XXMI-Launcher/XXMI Launcher Config.json
// 与 <appData>/XXMI-Launcher/SRMI。返回 AppData 根目录与 SRMI 目录。
func writeXXMIFixture(t *testing.T, configJSON string) (appData, srmi string) {
	t.Helper()
	appData = t.TempDir()
	root := filepath.Join(appData, "XXMI-Launcher")
	srmi = filepath.Join(root, "SRMI")
	if err := os.MkdirAll(srmi, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "XXMI Launcher Config.json"),
		[]byte(configJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	return appData, srmi
}

func findPackage(rows []uiview.PackageView, key string) (uiview.PackageView, bool) {
	for _, r := range rows {
		if r.Key == key {
			return r, true
		}
	}
	return uiview.PackageView{}, false
}
