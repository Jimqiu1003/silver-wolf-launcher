package uiview

import (
	"strings"
	"testing"
)

// 登记表必须诚实：唯一没实现的功能是搜索，其余都按代码现状标 supported。
//
// 这条测试的作用不是"锁死实现"，而是逼后续改动显式面对清单——
// 想加一个功能，就得在这里登记就绪度；想声称完成了搜索，
// 就得把这行从 not-implemented 改掉（同时有人会问"实现在哪"）。
func TestDefaultFeatureStatusesReflectsImplementation(t *testing.T) {
	got := DefaultFeatureStatuses()

	all := map[AppFeature]Readiness{
		FeatureLibrary:    ReadySupported,
		FeatureDownloads:  ReadySupported,
		FeatureUpdates:    ReadySupported,
		FeatureActivity:   ReadySupported,
		FeatureSearch:     ReadyNotImplemented,
		FeatureLogs:       ReadySupported,
		FeatureSettings:   ReadySupported,
		FeatureComponents: ReadySupported,
		FeaturePackages:   ReadySupported,
	}
	if len(got) != len(all) {
		t.Fatalf("应登记 %d 个功能，实际 %d: %+v", len(all), len(got), got)
	}

	seen := make(map[AppFeature]bool, len(got))
	for _, s := range got {
		want, ok := all[s.Feature]
		if !ok {
			t.Errorf("登记了未定义的功能 %q", s.Feature)
			continue
		}
		if seen[s.Feature] {
			t.Errorf("功能 %q 重复登记", s.Feature)
		}
		seen[s.Feature] = true
		if s.Readiness != want {
			t.Errorf("功能 %q 就绪度应为 %q，实际 %q（%s）",
				s.Feature, want, s.Readiness, s.Message)
		}
		if s.Message == "" {
			t.Errorf("功能 %q 缺少可展示的说明", s.Feature)
		}
	}
}

// 搜索没有实现：既不能出现在导航里，也不能被当成"没配置"。
func TestSearchIsNotImplementedAndNotNavigable(t *testing.T) {
	for _, s := range DefaultFeatureStatuses() {
		if s.Feature != FeatureSearch {
			continue
		}
		if s.Readiness != ReadyNotImplemented {
			t.Fatalf("搜索应为 not-implemented，实际 %q", s.Readiness)
		}
		if s.Navigable() {
			t.Fatal("未实现的功能不得出现在导航里（不是灰掉）")
		}
		return
	}
	t.Fatal("登记表里应有 search")
}

// 未配置 / 环境不满足要留入口：那两个页面是行动指引，藏起来等于把问题藏起来。
func TestOnlyNotImplementedIsHidden(t *testing.T) {
	for _, r := range []Readiness{ReadySupported, ReadyNotConfigured, ReadyUnavailable, ReadyUnsupported} {
		if !(FeatureStatus{Feature: FeatureLogs, Readiness: r}).Navigable() {
			t.Errorf("就绪度 %q 不应隐藏入口", r)
		}
	}
}

// packages 的说明必须交代「已跳过版本」这件事，不能安静地少一个结论。
//
// 历史：skipped 曾经在 views.go 里被写死成空串，那时这条断言的意思是
// "把缺口写在说明里"。现在 skipped 已接 XXMI 配置的 skipped_version，
// 断言保留但含义变了——说明里仍要说清这项信息从哪来、哪些组件没有。
func TestPackagesMessageExplainsSkipped(t *testing.T) {
	for _, s := range DefaultFeatureStatuses() {
		if s.Feature != FeaturePackages {
			continue
		}
		if !strings.Contains(s.Message, "跳过") {
			t.Fatalf("说明应交代「已跳过版本」的来源，实际 %q", s.Message)
		}
		return
	}
	t.Fatal("登记表里应有 packages")
}

// 空登记表是"调用方走错了路"，不是"当前没有功能"。
func TestBuildFeaturesEmptyIsUnavailable(t *testing.T) {
	v := BuildFeatures(nil)
	if v.IsUsable() {
		t.Fatal("空登记表不应是可用视图")
	}
	if v.State != Unavailable {
		t.Fatalf("应为 Unavailable，实际 %s", v.State)
	}
}

// 漏填就绪度按"还没做"处理，不能乐观地当成可用。
func TestBuildFeaturesNormalizesEmptyReadiness(t *testing.T) {
	v := BuildFeatures([]FeatureStatus{{Feature: FeatureSearch}})
	if !v.IsUsable() {
		t.Fatalf("视图应可用: %s", v.Message)
	}
	got := v.Value[0]
	if got.Readiness != ReadyNotImplemented {
		t.Fatalf("空就绪度应收敛为 not-implemented，实际 %q", got.Readiness)
	}
	if got.Message == "" {
		t.Fatal("应收敛出一条说明，而不是留空")
	}
}

// 视图保序：界面的导航顺序按登记顺序走。
func TestBuildFeaturesPreservesOrder(t *testing.T) {
	in := []FeatureStatus{
		{Feature: FeatureLibrary, Readiness: ReadySupported, Message: "a"},
		{Feature: FeatureSearch, Readiness: ReadyNotImplemented, Message: "b"},
	}
	v := BuildFeatures(in)
	if !v.IsUsable() {
		t.Fatalf("视图应可用: %s", v.Message)
	}
	if len(v.Value) != 2 || v.Value[0].Feature != FeatureLibrary || v.Value[1].Feature != FeatureSearch {
		t.Fatalf("顺序不符: %+v", v.Value)
	}
}
