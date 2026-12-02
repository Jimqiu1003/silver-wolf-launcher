package hsr

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// 夹具按真机 Hotfix.json 的形状生成：
// 国服/国际服 × 正式/测试 × Win/Android/iOS，测试通道 4.7.51–4.7.55，正式通道 4.7.0。
// （真机 March7thHoney-4.7.0\Config\Hotfix.json 共 36 条，与此一致。）
func realShapeHotfix(t *testing.T) map[string]any {
	t.Helper()
	beta := []string{"4.7.51", "4.7.52", "4.7.53", "4.7.54", "4.7.55"}
	data := map[string]any{}
	for _, region := range []string{RegionCN, RegionOS} {
		for _, platform := range []string{PlatformWin, PlatformAndroid, PlatformIOS} {
			data[region+ChannelProd+platform+"4.7.0"] = map[string]any{}
			for _, v := range beta {
				data[region+ChannelBeta+platform+v] = map[string]any{}
			}
		}
	}
	return data
}

func writeHotfixFile(t *testing.T, dir string, hotfix map[string]any) {
	t.Helper()
	cfgDir := filepath.Join(dir, "Config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{"Region": "None", "HotfixData": hotfix})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "Hotfix.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// 真实形状的声明应解析出全部 36 条组合，且排序稳定。
func TestParseChannelsRealShape(t *testing.T) {
	dir := t.TempDir()
	writeHotfixFile(t, dir, realShapeHotfix(t))

	got, err := ParseChannels(dir)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(got) != 36 {
		t.Fatalf("应有 36 条组合，实际 %d", len(got))
	}

	// 顺序：区服 → 通道（正式在前）→ 平台（Win 在前）→ 版本降序
	wantHead := []ChannelKey{
		{RegionCN, ChannelProd, PlatformWin, "4.7.0"},
		{RegionCN, ChannelProd, PlatformAndroid, "4.7.0"},
		{RegionCN, ChannelProd, PlatformIOS, "4.7.0"},
		{RegionCN, ChannelBeta, PlatformWin, "4.7.55"},
	}
	for i, want := range wantHead {
		if got[i] != want {
			t.Fatalf("第 %d 条应为 %+v，实际 %+v", i, want, got[i])
		}
	}
	if got[7] != (ChannelKey{RegionCN, ChannelBeta, PlatformWin, "4.7.51"}) {
		t.Fatalf("测试通道版本应降序，第 7 条实际 %+v", got[7])
	}
	if got[18] != (ChannelKey{RegionOS, ChannelProd, PlatformWin, "4.7.0"}) {
		t.Fatalf("国际服正式版应排在第 18 条，实际 %+v", got[18])
	}
	if got[len(got)-1] != (ChannelKey{RegionOS, ChannelBeta, PlatformIOS, "4.7.51"}) {
		t.Fatalf("末条应为国际服测试版 iOS 最低版本，实际 %+v", got[len(got)-1])
	}

	// 每一条 (区服,通道,平台) 组内的版本必须严格降序
	for i := 1; i < len(got); i++ {
		a, b := got[i-1], got[i]
		sameGroup := a.Region == b.Region && a.Channel == b.Channel && a.Platform == b.Platform
		if sameGroup && compareVersion(a.Version, b.Version) <= 0 {
			t.Fatalf("同组版本未降序: %+v → %+v", a, b)
		}
	}

	// 排序稳定：同输入两次结果必须一致（界面列表不能跳）
	again, err := ParseChannels(dir)
	if err != nil {
		t.Fatalf("二次解析失败: %v", err)
	}
	if !reflect.DeepEqual(got, again) {
		t.Fatal("两次解析顺序不一致，排序不稳定")
	}

	// 新增能力不得改变既有严格读取的结论：仍是 PROD 里最高的 4.7.0
	srv := Server{Dir: dir, Name: "March7thHoney-4.7.0"}
	v, err := srv.DeclaredVersionStrict()
	if err != nil {
		t.Fatalf("DeclaredVersionStrict 不应受影响: %v", err)
	}
	if v != "4.7.0" {
		t.Fatalf("DeclaredVersionStrict 应仍取 4.7.0，实际 %q", v)
	}
}

// 坏 JSON / 空 HotfixData / 文件不存在：各自报错，不 panic。
func TestParseChannelsFailures(t *testing.T) {
	// 1. 文件不存在
	if _, err := ParseChannels(t.TempDir()); err == nil {
		t.Fatal("缺少 Hotfix.json 应报错")
	} else if !IsHotfixMissing(err) {
		t.Fatalf("应判为「文件不存在」，实际 %v", err)
	}

	// 2. 坏 JSON
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "Config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hotfix := filepath.Join(cfgDir, "Hotfix.json")
	if err := os.WriteFile(hotfix, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseChannels(dir); err == nil {
		t.Fatal("非法 JSON 应报错")
	} else if !IsHotfixCorrupt(err) {
		t.Fatalf("应判为「内容不可用」，实际 %v", err)
	}

	// 3. 空 HotfixData
	if err := os.WriteFile(hotfix, []byte(`{"Region":"None","HotfixData":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseChannels(dir); err == nil {
		t.Fatal("空 HotfixData 应报错")
	} else if !IsHotfixCorrupt(err) {
		t.Fatalf("应判为「内容不可用」，实际 %v", err)
	}

	// 4. 一个可识别键都没有
	if err := os.WriteFile(hotfix, []byte(`{"HotfixData":{"SomethingElse":{}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseChannels(dir); err == nil {
		t.Fatal("无可识别通道键应报错")
	} else if !IsHotfixCorrupt(err) {
		t.Fatalf("应判为「内容不可用」，实际 %v", err)
	}
}

// 上游可能加新平台/新通道：认不出的键跳过，不把整份声明判成坏文件。
func TestParseChannelsSkipsUnknownPlatform(t *testing.T) {
	dir := t.TempDir()
	writeHotfixFile(t, dir, map[string]any{
		"CNPRODWin4.7.0":     map[string]any{},
		"CNPRODXbox4.7.0":    map[string]any{}, // 未知平台
		"CNPRODEPICWin4.7.0": map[string]any{}, // 未知通道
		"BETAWin4.7.0":       map[string]any{}, // 缺区服
		"CNPRODWin":          map[string]any{}, // 缺版本
		"garbage":            map[string]any{},
	})

	got, err := ParseChannels(dir)
	if err != nil {
		t.Fatalf("含未知键不应报错: %v", err)
	}
	want := []ChannelKey{{RegionCN, ChannelProd, PlatformWin, "4.7.0"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("应只留下可识别的键，实际 %+v", got)
	}
}

// 客户端版本串 → 通道归属。纯版本号必须判成「无法判定」，不得默认 PROD。
func TestParseClientChannel(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    ClientChannel
		wantErr bool
	}{
		{
			name: "国服正式版",
			raw:  "CNPRODWin4.7.0",
			want: ClientChannel{RegionCN, ChannelProd, PlatformWin, "4.7.0"},
		},
		{
			name: "国服测试版",
			raw:  "CNBETAWin4.7.55",
			want: ClientChannel{RegionCN, ChannelBeta, PlatformWin, "4.7.55"},
		},
		{
			name: "国际服正式版",
			raw:  "OSPRODWin4.7.0",
			want: ClientChannel{RegionOS, ChannelProd, PlatformWin, "4.7.0"},
		},
		{
			name: "安卓测试版",
			raw:  "CNBETAAndroid4.7.51",
			want: ClientChannel{RegionCN, ChannelBeta, PlatformAndroid, "4.7.51"},
		},
		{
			name:    "纯版本号无法判定",
			raw:     "4.7.0",
			want:    ClientChannel{Version: "4.7.0"}, // 只有版本，区服/通道/平台必须留空
			wantErr: true,
		},
		{
			name:    "空串无法判定",
			raw:     "",
			want:    ClientChannel{},
			wantErr: true,
		},
	}

	for _, c := range cases {
		got, err := ParseClientChannel(c.raw)
		if c.wantErr {
			if !errors.Is(err, ErrChannelUndetermined) {
				t.Errorf("%s: 应返回 ErrChannelUndetermined，实际 %v", c.name, err)
			}
		} else if err != nil {
			t.Errorf("%s: 不应报错，实际 %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: 得到 %+v，期望 %+v", c.name, got, c.want)
		}
		// 核心不变量：判不出来时绝不能填 PROD
		if c.wantErr && got.Channel == ChannelProd {
			t.Errorf("%s: 判不出来却填了 PROD —— 正是要避免的默认值陷阱", c.name)
		}
	}
}

// 判得出通道但判不出平台：保留已知部分，由视图层表达「平台未知」。
func TestParseClientChannelWithoutPlatform(t *testing.T) {
	got, err := ParseClientChannel("CNPROD4.7.0")
	if err != nil {
		t.Fatalf("区服通道可判定时不应报错: %v", err)
	}
	if got.Region != RegionCN || got.Channel != ChannelProd {
		t.Fatalf("区服/通道应可判定，实际 %+v", got)
	}
	if got.Platform != "" {
		t.Fatalf("平台应留空而不是猜一个，实际 %q", got.Platform)
	}
}
