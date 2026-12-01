package app

import (
	"os"
	"testing"

	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// Features 是界面启动时第一件事要问的东西：它必须能立刻回答。
func TestFeaturesListsAppFeatures(t *testing.T) {
	l := &Launcher{}
	v := l.Features()

	if !v.IsUsable() {
		t.Fatalf("就绪度视图应可用: %s", v.Message)
	}
	if len(v.Value) == 0 {
		t.Fatal("应至少登记一个应用级功能")
	}

	byFeature := make(map[uiview.AppFeature]uiview.FeatureStatus, len(v.Value))
	for _, s := range v.Value {
		byFeature[s.Feature] = s
	}

	// 已实现的功能：界面要照常放入口
	for _, f := range []uiview.AppFeature{
		uiview.FeatureLibrary, uiview.FeatureDownloads, uiview.FeatureUpdates,
		uiview.FeatureActivity, uiview.FeatureLogs, uiview.FeatureSettings,
		uiview.FeatureComponents, uiview.FeaturePackages,
	} {
		s, ok := byFeature[f]
		if !ok {
			t.Errorf("缺少功能 %q 的就绪度", f)
			continue
		}
		if s.Readiness != uiview.ReadySupported {
			t.Errorf("功能 %q 应为 supported，实际 %q（%s）", f, s.Readiness, s.Message)
		}
		if !s.Navigable() {
			t.Errorf("已实现的功能 %q 应出现在导航里", f)
		}
	}

	// 唯一没实现的：搜索。入口必须隐藏，不能灰掉。
	s, ok := byFeature[uiview.FeatureSearch]
	if !ok {
		t.Fatal("缺少 search 的就绪度")
	}
	if s.Readiness != uiview.ReadyNotImplemented {
		t.Fatalf("search 应为 not-implemented，实际 %q", s.Readiness)
	}
	if s.Navigable() {
		t.Fatal("未实现的功能不得出现在导航里")
	}
	if s.Message == "" {
		t.Fatal("未实现的功能必须说明原因，否则界面只能说「不可用」")
	}
}

// 就绪度必须是纯查询：不发网络请求、不打开数据库。
//
// 界面启动时数据库可能还没初始化（下载队列是延迟打开的），
// 这条路若依赖数据库，启动首帧就拿不到导航信息。
func TestFeaturesDoesNotOpenDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)

	prevOpen := openLauncherStore
	openLauncherStore = func() (*store.Repository, error) {
		t.Fatal("Features 不应打开数据库")
		return nil, nil
	}

	storeMu.Lock()
	prevShared := sharedStore
	sharedStore = nil
	storeMu.Unlock()

	t.Cleanup(func() {
		openLauncherStore = prevOpen
		storeMu.Lock()
		sharedStore = prevShared
		storeMu.Unlock()
	})

	l := &Launcher{}
	if v := l.Features(); !v.IsUsable() {
		t.Fatalf("就绪度视图应可用: %s", v.Message)
	}

	// 真实配置目录也不该被创建
	if _, err := os.Stat(dir + "/SilverWolfLauncher"); !os.IsNotExist(err) {
		t.Fatalf("查询就绪度不应创建配置/数据目录: %v", err)
	}
}
