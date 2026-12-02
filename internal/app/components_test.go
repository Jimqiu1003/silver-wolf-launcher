package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"silver-wolf-launcher/internal/uiview"
	"silver-wolf-launcher/internal/version"
)

// Components() 是首屏数据源，必须「不联网 + 快」。
//
// 这条测试是**耗时闸门**而不是性能基准：它挡的是「以后有人把
// CheckComponents 塞回首屏路径」这类回归——那条路径带 25 秒超时。
// 2 秒的阈值远高于本机实测（几十毫秒），只有真的发起网络查询才会破。
func TestComponentsIsFastAndOffline(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	writeAppConfig(t, dir, "") // SRMIDir 空：模拟「什么都没配」的干净环境

	l := &Launcher{}

	start := time.Now()
	v := l.Components()
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("Components() 耗时 %v，首屏路径不允许联网查询（CheckComponents 才是慢操作）", elapsed)
	}
	t.Logf("Components() 耗时 %v", elapsed)

	if v.State != uiview.OK {
		t.Fatalf("登记表是内置的，应始终能列出组件；实际 %s（%s）", v.State, v.Message)
	}
	if len(v.Value) == 0 {
		t.Fatal("组件行不应为空")
	}
}

// 行内容：每个组件都要有 id / name / kind / status，本程序那一行要带版本号。
func TestComponentsRowsCarryLocalState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	writeAppConfig(t, dir, "")

	v := (&Launcher{}).Components()
	if v.State != uiview.OK {
		t.Fatalf("应可用，实际 %s（%s）", v.State, v.Message)
	}

	byID := make(map[string]uiview.ComponentView, len(v.Value))
	for _, row := range v.Value {
		if row.ID == "" || row.Name == "" || row.Kind == "" || row.Status == "" {
			t.Errorf("行的关键字段缺失: %+v", row)
		}
		byID[row.ID] = row
	}

	self, ok := byID["launcher"]
	if !ok {
		t.Fatalf("应包含 launcher 行，实际 %v", byID)
	}
	if self.LocalVersion != version.Version {
		t.Errorf("本程序版本应为 %q，实际 %q", version.Version, self.LocalVersion)
	}
	if self.Status != "ok" {
		t.Errorf("本程序状态应为 ok，实际 %q", self.Status)
	}

	// 没配 SRMI 的行：状态必须是 missing 且有人话说明，
	// 不能是「ok + 空版本」——那等于把「没装」说成「正常」。
	if row, ok := byID["srmi"]; ok {
		if row.Status == "ok" && row.LocalVersion == "" {
			t.Errorf("未配置的组件不该报 ok 且无版本: %+v", row)
		}
		if row.Message == "" {
			t.Errorf("缺失组件必须说明原因: %+v", row)
		}
	}
}

// 上游版本没查过时 latestVersion 为空——这是正常状态，不是错误。
func TestComponentsLatestVersionEmptyBeforeCheck(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	writeAppConfig(t, dir, "")

	v := (&Launcher{}).Components()
	if v.State != uiview.OK {
		t.Fatalf("应可用，实际 %s", v.State)
	}
	for _, row := range v.Value {
		// 只有一种情况会非空：别的测试往共享缓存里写过组件查询结果。
		if row.LatestVersion != "" {
			// 仍然允许，但不能因此把状态改成 error
			if row.Status == "error" {
				t.Errorf("未检查上游不应产生 error 状态: %+v", row)
			}
		}
	}
}

// 配置读不出来 → Error 且带原文，而不是渲染成空列表。
func TestComponentsConfigError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)

	cfgDir := filepath.Join(dir, "SilverWolfLauncher")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "silverwolf.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	v := (&Launcher{}).Components()
	if v.State != uiview.Error {
		t.Fatalf("应为 Error，实际 %s", v.State)
	}
	if v.Message == "" {
		t.Fatal("错误态必须带原因")
	}
}
