package uiview

import (
	"strings"
	"testing"
)

// 空输入必须是 Unavailable 且给出下一步，**不是** OK + 空数组。
//
// 这是本项目踩过两次的坑：把「读不到」渲染成「没有」。
// 空数组在界面上等于「本程序没有组件」，而真相是「还没配置到能看见组件的地方」。
func TestBuildComponentsEmptyIsUnavailable(t *testing.T) {
	v := BuildComponents(nil)

	if v.State != Unavailable {
		t.Fatalf("空输入应为 Unavailable，实际 %s", v.State)
	}
	if v.IsUsable() {
		t.Fatal("空输入的视图不得可用（否则界面会渲染成空列表）")
	}
	// 说明必须可行动：指出去哪儿配
	for _, want := range []string{"设置", "XXMI"} {
		if !strings.Contains(v.Message, want) {
			t.Errorf("说明应含 %q，实际 %q", want, v.Message)
		}
	}
}

// 有组件时逐字段搬运，不改写任何值。
func TestBuildComponentsCarriesFields(t *testing.T) {
	v := BuildComponents([]ComponentInput{{
		ID:            "srmi",
		Name:          "SRMI / 3DMigoto",
		Kind:          "external",
		Source:        "github:SpectrumQT/XXMI-Launcher",
		Check:         "release",
		LocalVersion:  "1.3.3.0",
		LocalPath:     `D:\XXMI\SRMI\d3d11.dll`,
		Status:        "ok",
		Message:       "",
		Note:          "模型注入用 d3d11.dll",
		LatestVersion: "",
		LatestURL:     "",
	}})

	if v.State != OK {
		t.Fatalf("应为 OK，实际 %s（%s）", v.State, v.Message)
	}
	if len(v.Value) != 1 {
		t.Fatalf("应有 1 行，实际 %d", len(v.Value))
	}

	row := v.Value[0]
	if row.ID != "srmi" || row.Name != "SRMI / 3DMigoto" {
		t.Errorf("标识字段错误: %+v", row)
	}
	if row.Kind != "external" || row.Check != "release" {
		t.Errorf("分组/检查方式错误: %+v", row)
	}
	// 路径必须原样保留：界面要截断展示，但数据不能提前被截
	if row.LocalPath != `D:\XXMI\SRMI\d3d11.dll` {
		t.Errorf("路径被改写: %q", row.LocalPath)
	}
	if row.Status != "ok" {
		t.Errorf("状态被改写: %q", row.Status)
	}
	// 还没查过上游 → 空值是正常状态，不是错误
	if row.LatestVersion != "" {
		t.Errorf("未检查时 latestVersion 应为空，实际 %q", row.LatestVersion)
	}
}

// 多行顺序必须与输入一致：分组展示依赖稳定顺序，
// 排序属于界面的事（按 Kind 分组后组内保持后端给的顺序）。
func TestBuildComponentsKeepsOrder(t *testing.T) {
	v := BuildComponents([]ComponentInput{
		{ID: "launcher", Kind: "self"},
		{ID: "ca", Kind: "generated"},
		{ID: "server", Kind: "external"},
	})
	if v.State != OK {
		t.Fatalf("应为 OK，实际 %s", v.State)
	}
	want := []string{"launcher", "ca", "server"}
	for i, id := range want {
		if v.Value[i].ID != id {
			t.Errorf("第 %d 行应为 %s，实际 %s", i, id, v.Value[i].ID)
		}
	}
}
