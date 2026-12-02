package uiview

import (
	"encoding/json"
	"strings"
	"testing"
)

// twoChannels 是一份最小的通道矩阵：国服正式版 4.7.0 与国服测试版 4.7.55。
func twoChannels() []ChannelInput {
	return []ChannelInput{
		{Region: "CN", Channel: "PROD", Platform: "Win", Version: "4.7.0"},
		{Region: "CN", Channel: "BETA", Platform: "Win", Version: "4.7.55"},
	}
}

func clientOK(region, channel, platform, version string) Field[ClientChannelView] {
	return NewOK(ClientChannelView{Region: region, Channel: channel, Platform: platform, Version: version})
}

// 客户端落在正式版：正式版那行标记为当前，且匹配。
func TestBuildServerChannelsCurrentProd(t *testing.T) {
	v := BuildServerChannels(twoChannels(), clientOK("CN", "PROD", "Win", "4.7.0"))
	if !v.IsUsable() {
		t.Fatalf("视图应可用: %s", v.Message)
	}
	data := v.Value
	if len(data.Channels) != 2 {
		t.Fatalf("应有 2 条通道，实际 %d", len(data.Channels))
	}
	if !data.Channels[0].IsCurrent {
		t.Error("正式版应为当前通道")
	}
	if data.Channels[1].IsCurrent {
		t.Error("测试版不应被标成当前通道")
	}
	if !strings.Contains(data.Channels[0].Message, "当前客户端") {
		t.Errorf("当前通道的说明应点出来，实际 %q", data.Channels[0].Message)
	}

	if data.Match.State != OK || !data.Match.Value.Matched {
		t.Fatalf("应匹配，实际 %s / %+v", data.Match.State, data.Match.Value)
	}
	if data.Match.Value.ServerVersion != "4.7.0" {
		t.Errorf("服务端版本应为 4.7.0，实际 %q", data.Match.Value.ServerVersion)
	}
}

// 客户端落在测试版：这正是旧实现看不见的情形。
func TestBuildServerChannelsCurrentBeta(t *testing.T) {
	v := BuildServerChannels(twoChannels(), clientOK("CN", "BETA", "Win", "4.7.55"))
	data := v.Value
	if data.Channels[0].IsCurrent {
		t.Error("正式版不应是当前通道")
	}
	if !data.Channels[1].IsCurrent {
		t.Error("测试版应为当前通道")
	}
	if !data.Match.IsUsable() || !data.Match.Value.Matched {
		t.Fatalf("测试版 4.7.55 应匹配，实际 %s / %+v", data.Match.State, data.Match.Value)
	}
}

// 通道存在但版本号不同：明确不匹配，且说出服务端声明的版本。
func TestBuildServerChannelsVersionMismatch(t *testing.T) {
	v := BuildServerChannels(twoChannels(), clientOK("CN", "BETA", "Win", "4.7.51"))
	m := v.Value.Match
	if m.State != OK {
		t.Fatalf("版本不符仍是「可判定的不匹配」，状态应为 ok，实际 %s", m.State)
	}
	if m.Value.Matched {
		t.Fatal("版本号不同不应算匹配")
	}
	if m.Value.ServerVersion != "4.7.55" {
		t.Errorf("应报出服务端声明的 4.7.55，实际 %q", m.Value.ServerVersion)
	}
	if !strings.Contains(m.Value.Message, "4.7.55") || !strings.Contains(m.Value.Message, "4.7.51") {
		t.Errorf("说明应同时给出两侧版本，实际 %q", m.Value.Message)
	}
}

// 客户端判不出通道：Match 必须是 Unknown，**不能**退化成「不匹配」。
func TestBuildServerChannelsClientUnknown(t *testing.T) {
	client := Field[ClientChannelView]{
		State:   Unknown,
		Value:   ClientChannelView{Version: "4.7.0"},
		Message: "版本串里没有区服/通道标记",
	}
	v := BuildServerChannels(twoChannels(), client)
	if v.Value.Match.State != Unknown {
		t.Fatalf("无法判定必须是独立状态 unknown，实际 %s", v.Value.Match.State)
	}
	if v.Value.Match.Value.Matched {
		t.Error("无法判定时 Matched 必须为 false —— 不得默认匹配")
	}
	for _, c := range v.Value.Channels {
		if c.IsCurrent {
			t.Errorf("判不出通道时不该有任何行被标成当前: %+v", c)
		}
	}
	if !strings.Contains(v.Value.Match.Message, "无法判定") {
		t.Errorf("说明应点明无法判定，实际 %q", v.Value.Match.Message)
	}
}

// 客户端未配置（Unavailable）时，Match 也要表达成同一类不可判，而不是不匹配。
func TestBuildServerChannelsClientUnavailable(t *testing.T) {
	v := BuildServerChannels(twoChannels(),
		NewUnavailable[ClientChannelView]("尚未配置客户端目录"))
	if v.Value.Match.State != Unavailable {
		t.Fatalf("客户端未配置时 Match 应为 unavailable，实际 %s", v.Value.Match.State)
	}
}

// 判得出通道但判不出平台：无法确定走哪条平台通道 → Unknown。
func TestBuildServerChannelsPlatformUnknown(t *testing.T) {
	v := BuildServerChannels(twoChannels(), clientOK("CN", "PROD", "", "4.7.0"))
	if v.Value.Match.State != Unknown {
		t.Fatalf("平台未知应为 unknown，实际 %s", v.Value.Match.State)
	}
}

// 服务端没有这条通道：不匹配，并列出该区服通道下实际声明了哪些平台。
func TestBuildServerChannelsMissingChannel(t *testing.T) {
	v := BuildServerChannels(twoChannels(), clientOK("CN", "PROD", "Android", "4.7.0"))
	m := v.Value.Match
	if m.State != OK || m.Value.Matched {
		t.Fatalf("缺 Android 通道应判不匹配，实际 %s / %+v", m.State, m.Value)
	}
	if !strings.Contains(m.Value.Message, "Android") || !strings.Contains(m.Value.Message, "Win") {
		t.Errorf("说明应指出缺哪条、现有哪条，实际 %q", m.Value.Message)
	}
	if m.Value.ServerVersion != "" {
		t.Errorf("没有该通道时不应编一个版本出来，实际 %q", m.Value.ServerVersion)
	}
}

// 序列化契约：新结构体所有字段必须带小写 json tag。
func TestServerChannelsWireFormat(t *testing.T) {
	v := BuildServerChannels(twoChannels(), clientOK("CN", "PROD", "Win", "4.7.0"))
	m := wire(t, v)

	for _, want := range []string{"state", "value", "message"} {
		if _, ok := m[want]; !ok {
			t.Errorf("缺少小写键 %q，实际: %v", want, keysOf(m))
		}
	}

	data, _ := m["value"].(map[string]any)
	for _, want := range []string{"channels", "client", "match"} {
		if _, ok := data[want]; !ok {
			t.Errorf("ServerChannelsData 缺少 %q，实际: %v", want, keysOf(data))
		}
	}

	channels, _ := data["channels"].([]any)
	if len(channels) != 2 {
		t.Fatalf("channels 应有 2 项，实际 %v", data["channels"])
	}
	row, _ := channels[0].(map[string]any)
	for _, want := range []string{"region", "channel", "platform", "version", "isCurrent", "message"} {
		if _, ok := row[want]; !ok {
			t.Errorf("ChannelView 缺少 %q，实际: %v", want, keysOf(row))
		}
	}

	// 客户端与匹配结论都是 Field，键必须是 state/value/message
	for name, raw := range map[string]any{"client": data["client"], "match": data["match"]} {
		f, _ := raw.(map[string]any)
		for _, want := range []string{"state", "value", "message"} {
			if _, ok := f[want]; !ok {
				t.Errorf("%s 缺少 %q，实际: %v", name, want, keysOf(f))
			}
		}
	}

	matchVal, _ := data["match"].(map[string]any)["value"].(map[string]any)
	for _, want := range []string{"matched", "serverVersion", "message"} {
		if _, ok := matchVal[want]; !ok {
			t.Errorf("MatchView 缺少 %q，实际: %v", want, keysOf(matchVal))
		}
	}

	// 兜底：任何键都不得以大写字母开头
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	for _, bad := range findPascalKeys(string(b)) {
		t.Errorf("ServerChannelsView 的 JSON 里有 PascalCase 键 %q（缺 json tag）", bad)
	}
}
