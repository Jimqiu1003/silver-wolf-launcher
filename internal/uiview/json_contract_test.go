package uiview

import (
	"encoding/json"
	"strings"
	"testing"
)

// 序列化契约测试。
//
// 起因是一个真实缺陷：uiview 的结构体原先没有 json tag，
// 于是 Field 序列化成 {"State":..,"Value":..}（大写），
// 而 internal/app.State 带小写 tag。前端照 TS 类型写 view.state 恒为 undefined，
// 界面会把「有数据」渲染成「读不到」。
//
// 这不是某一次写错，而是**契约没有测试**。下面几条把线上格式钉死：
// 以后再有人加字段忘了 tag，或者把字段改名，这里立刻红。

// wire 把任意结构体序列化成 map，方便按 key 断言。
func wire(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	return m
}

func TestFieldWireFormatIsLowerCamel(t *testing.T) {
	m := wire(t, NewOK(42))

	for _, want := range []string{"state", "value", "message"} {
		if _, ok := m[want]; !ok {
			t.Errorf("缺少小写键 %q，实际键: %v", want, keysOf(m))
		}
	}
	// 大写键一个都不能有
	for _, bad := range []string{"State", "Value", "Message"} {
		if _, ok := m[bad]; ok {
			t.Errorf("出现了大写键 %q —— 前端按 TS 类型读会拿到 undefined", bad)
		}
	}
}

func TestGamesViewWireFormat(t *testing.T) {
	v := GamesView{Field: NewOK([]GameEntry{{
		ID:                  "hsr",
		Name:                "崩坏：星穹铁道",
		Capabilities:        []string{"profile"},
		MissingCapabilities: []string{"component"},
		Installs:            NewOK([]InstallView{{ID: "i1", Root: `D:\g`, Valid: true}}),
	}})}

	m := wire(t, v)
	if m["state"] != "ok" {
		t.Fatalf("state 应为小写键的 ok，实际 %v", m["state"])
	}

	entries, ok := m["value"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("value 结构不符: %v", m["value"])
	}
	entry, _ := entries[0].(map[string]any)

	for _, want := range []string{
		"id", "name", "capabilities", "missingCapabilities", "installs",
	} {
		if _, ok := entry[want]; !ok {
			t.Errorf("GameEntry 缺少小写键 %q，实际: %v", want, keysOf(entry))
		}
	}
	if _, bad := entry["MissingCapabilities"]; bad {
		t.Error("GameEntry.MissingCapabilities 未加 tag")
	}
}

func TestArtworkAndReadinessWireFormat(t *testing.T) {
	av := wire(t, ArtworkView{
		GameID: "hsr",
		Hero:   NewOK(ArtworkImage{URI: "data:x", Width: 16, Height: 9, IsDefault: true}),
		Card:   NewUnknown[ArtworkImage]("读不到"),
	})
	for _, want := range []string{"gameId", "hero", "card"} {
		if _, ok := av[want]; !ok {
			t.Errorf("ArtworkView 缺少 %q，实际: %v", want, keysOf(av))
		}
	}
	img, _ := av["hero"].(map[string]any)["value"].(map[string]any)
	for _, want := range []string{"uri", "width", "height", "isDefault"} {
		if _, ok := img[want]; !ok {
			t.Errorf("ArtworkImage 缺少 %q，实际: %v", want, keysOf(img))
		}
	}

	fv := wire(t, BuildFeatures([]FeatureStatus{
		{Feature: FeatureSearch, Readiness: ReadyNotImplemented, Message: "未实现"},
	}))
	list, _ := fv["value"].([]any)
	st, _ := list[0].(map[string]any)
	for _, want := range []string{"feature", "readiness", "message"} {
		if _, ok := st[want]; !ok {
			t.Errorf("FeatureStatus 缺少 %q，实际: %v", want, keysOf(st))
		}
	}
}

// 兜底：任何出现在 JSON 里的键都不得以大写字母开头。
//
// 这条比逐字段断言更耐改：新增结构体时自动被覆盖，不需要同步维护清单。
func TestNoPascalCaseKeysAnywhere(t *testing.T) {
	samples := []any{
		NewOK(1),
		GamesView{Field: NewOK([]GameEntry{{ID: "x", Installs: NewOK([]InstallView{{ID: "i"}})}})},
		ModsView{Field: NewOK(ModsData{
			Items:     []ModView{{Name: "m"}},
			Conflicts: []ConflictView{{Kind: "k", Names: []string{"a"}}},
		})},
		PackagesView{Field: NewOK([]PackageView{{Key: "k"}})},
		ComponentsView{Field: NewOK([]ComponentView{{ID: "c", LatestVersion: ""}})},
		ProfilesView{Field: NewOK(ProfilesData{
			Profiles: []ProfileView{{ID: "p"}}, Active: NewUnavailable[ProfileView]("x"),
		})},
		DownloadsView{Field: NewOK(DownloadsData{Tasks: []DownloadView{{ID: "d"}}})},
		ActivityView{Field: NewOK([]ActivityEntry{{ID: "a"}})},
		ArtworkView{GameID: "g", Hero: NewOK(ArtworkImage{URI: "u"})},
		FeaturesView{Field: NewOK([]FeatureStatus{{Feature: FeatureLogs}})},
	}

	for _, s := range samples {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("序列化 %T 失败: %v", s, err)
		}
		for _, bad := range findPascalKeys(string(b)) {
			t.Errorf("%T 的 JSON 里有 PascalCase 键 %q（缺 json tag）", s, bad)
		}
	}
}

// findPascalKeys 粗扫 JSON 文本里的 "Xxx" 键名。
// 只用于测试，不追求完整 JSON 解析。
func findPascalKeys(s string) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}
		j := strings.IndexByte(s[i+1:], '"')
		if j < 0 {
			break
		}
		token := s[i+1 : i+1+j]
		// 键的特征：引号后紧跟冒号
		rest := s[i+1+j+1:]
		isKey := len(rest) > 0 && rest[0] == ':'
		if isKey && len(token) > 0 && token[0] >= 'A' && token[0] <= 'Z' && !seen[token] {
			seen[token] = true
			out = append(out, token)
		}
		i += j + 1
	}
	return out
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
