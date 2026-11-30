package components

import "testing"

func TestDefaultManifestValid(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatalf("嵌入的登记表应可解析: %v", err)
	}
	if len(m.Components) < 4 {
		t.Fatalf("组件数量可疑: %d", len(m.Components))
	}
	ids := map[string]bool{}
	for _, c := range m.Components {
		ids[c.ID] = true
	}
	for _, want := range []string{"launcher", "ca", "cyrenehook", "srmi", "server"} {
		if !ids[want] {
			t.Errorf("缺少组件 %s", want)
		}
	}
}

func TestValidateRejectsBadManifest(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"schema 不支持", `{"schema":2,"components":[{"id":"a","name":"A","kind":"self","check":"none"}]}`},
		{"空表", `{"schema":1,"components":[]}`},
		{"缺 id", `{"schema":1,"components":[{"name":"A","kind":"self","check":"none"}]}`},
		{"id 重复", `{"schema":1,"components":[{"id":"a","name":"A","kind":"self","check":"none"},{"id":"a","name":"B","kind":"self","check":"none"}]}`},
		{"kind 未知", `{"schema":1,"components":[{"id":"a","name":"A","kind":"weird","check":"none"}]}`},
		{"check 未知", `{"schema":1,"components":[{"id":"a","name":"A","kind":"self","check":"weird"}]}`},
		{"release 缺 source", `{"schema":1,"components":[{"id":"a","name":"A","kind":"self","check":"release"}]}`},
	}
	for _, c := range cases {
		if _, err := Load([]byte(c.data)); err == nil {
			t.Errorf("%s: 应报错", c.name)
		}
	}
}

func TestSourceRepo(t *testing.T) {
	c := Component{Source: "github:owner/repo"}
	if got, ok := c.SourceRepo(); !ok || got != "owner/repo" {
		t.Fatalf("解析失败: %q %v", got, ok)
	}
	if _, ok := (Component{Source: "本地生成"}).SourceRepo(); ok {
		t.Fatal("非 github 源不应解析出 repo")
	}
}
