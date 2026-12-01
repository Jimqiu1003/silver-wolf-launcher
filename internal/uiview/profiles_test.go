package uiview

import (
	"strings"
	"testing"
)

// 空列表是正常状态（还没创建 Profile），但激活项必须说明"还没有激活"。
func TestBuildProfilesEmpty(t *testing.T) {
	v := BuildProfiles(nil)

	if !v.IsUsable() {
		t.Fatalf("空列表不应是错误: state=%s msg=%s", v.State, v.Message)
	}
	if len(v.Value.Profiles) != 0 {
		t.Fatalf("不应有 Profile: %+v", v.Value.Profiles)
	}
	if v.Value.Active.State != Unavailable {
		t.Fatalf("无激活项应为 Unavailable，实际 %s", v.Value.Active.State)
	}
	if !strings.Contains(v.Value.Active.Message, "尚未创建") {
		t.Fatalf("说明应指出还没创建: %s", v.Value.Active.Message)
	}
}

// 有记录但没有激活项：列表 OK，激活项 Unavailable 且措辞不同。
func TestBuildProfilesNoActive(t *testing.T) {
	v := BuildProfiles([]ProfileInput{
		{ID: "hsr:profile:a", Name: "日常", CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "hsr:profile:b", Name: "性能", CreatedAt: "2026-01-02T00:00:00Z"},
	})

	if !v.IsUsable() {
		t.Fatalf("应可用: %s", v.Message)
	}
	if len(v.Value.Profiles) != 2 {
		t.Fatalf("应有 2 条，实际 %d", len(v.Value.Profiles))
	}
	if v.Value.Active.State != Unavailable {
		t.Fatalf("无激活项应为 Unavailable，实际 %s", v.Value.Active.State)
	}
	if !strings.Contains(v.Value.Active.Message, "尚未激活") {
		t.Fatalf("说明应指出还没激活: %s", v.Value.Active.Message)
	}
	// 有记录时不应说"尚未创建"
	if strings.Contains(v.Value.Active.Message, "尚未创建") {
		t.Fatalf("有记录时措辞不应说未创建: %s", v.Value.Active.Message)
	}
}

// 激活项取的是 IsActive 那一条，字段必须完整映射。
func TestBuildProfilesWithActive(t *testing.T) {
	v := BuildProfiles([]ProfileInput{
		{ID: "hsr:profile:a", Name: "日常", CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "hsr:profile:b", Name: "性能", IsActive: true, CreatedAt: "2026-01-02T00:00:00Z"},
	})

	if !v.IsUsable() {
		t.Fatalf("应可用: %s", v.Message)
	}
	if !v.Value.Active.IsUsable() {
		t.Fatalf("激活项应可用: state=%s msg=%s", v.Value.Active.State, v.Value.Active.Message)
	}
	got := v.Value.Active.Value
	if got.ID != "hsr:profile:b" || got.Name != "性能" {
		t.Fatalf("激活项不符: %+v", got)
	}
	if got.CreatedAt != "2026-01-02T00:00:00Z" {
		t.Fatalf("创建时间未透传: %+v", got)
	}
	if !got.IsActive {
		t.Fatal("激活项应标记 IsActive")
	}
}

// 任何情况下状态都不能是零值——零值会被界面当成"没问题"。
func TestBuildProfilesNeverLeavesZeroState(t *testing.T) {
	cases := [][]ProfileInput{
		nil,
		{{ID: "x", Name: "x"}},
		{{ID: "x", Name: "x", IsActive: true}},
	}
	for _, in := range cases {
		v := BuildProfiles(in)
		if v.State == "" {
			t.Fatalf("列表状态未初始化: %+v", in)
		}
		if v.Value.Active.State == "" {
			t.Fatalf("激活项状态未初始化: %+v", in)
		}
	}
}
