package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/uiview"
)

// saveTestConfig 在临时 AppData 下写一份 silverwolf.json，并让 config.Load 读到它。
//
// 必须写文件而不是只设空目录：没有配置时 config.Load 返回 Default()，
// 而 Default() 会探测真机路径（见 views_test.go 的同名提醒）。
func saveTestConfig(t *testing.T, appData string, cfg config.Config) {
	t.Helper()
	t.Setenv("AppData", appData)
	if cfg.HTTPPort == 0 {
		cfg.HTTPPort = config.DefaultHTTPPort
	}
	if cfg.GamePort == 0 {
		cfg.GamePort = config.DefaultGamePort
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("写配置失败: %v", err)
	}
}

// makeServer 造一个最小服务端目录：March7thHoney.exe + 可选的通道声明。
func makeServer(t *testing.T, root, hotfix string) string {
	t.Helper()
	dir := filepath.Join(root, "March7thHoney-4.7.0")
	if err := os.MkdirAll(filepath.Join(dir, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "March7thHoney.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if hotfix != "" {
		if err := os.WriteFile(filepath.Join(dir, "Config", "Hotfix.json"), []byte(hotfix), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// makeGame 造一个最小客户端目录：StarRail.exe + StarRail_Data + config.ini。
func makeGame(t *testing.T, root, gameVersion string) string {
	t.Helper()
	dir := filepath.Join(root, "Star Rail Game")
	if err := os.MkdirAll(filepath.Join(dir, "StarRail_Data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "StarRail.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ini := "[General]\ngame_version=" + gameVersion + "\nchannel=1\n"
	if err := os.WriteFile(filepath.Join(dir, "config.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// 真机形状的最小通道声明：国服正式版、国服测试版、国际服正式版。
const testHotfix = `{"Region":"None","HotfixData":{
  "CNPRODWin4.7.0":{"AssetBundleUrl":""},
  "CNBETAWin4.7.55":{"AssetBundleUrl":""},
  "OSPRODWin4.7.0":{"AssetBundleUrl":""}}}`

// 未配置服务端目录 → Unavailable，并告诉用户去哪儿配。
func TestServerChannelsWithoutServerPath(t *testing.T) {
	appData := t.TempDir()
	saveTestConfig(t, appData, config.Config{ServerPath: ""})

	l := &Launcher{}
	v := l.ServerChannels()

	if v.State != uiview.Unavailable {
		t.Fatalf("未配置服务端时应为 unavailable，实际 %s（%s）", v.State, v.Message)
	}
	if !strings.Contains(v.Message, "服务端目录") || !strings.Contains(v.Message, "设置") {
		t.Fatalf("说明应可行动（指出去设置里配），实际 %q", v.Message)
	}
}

// 配置指向的目录不存在 → Unavailable，说明路径。
func TestServerChannelsServerDirMissing(t *testing.T) {
	appData := t.TempDir()
	missing := filepath.Join(appData, "March7thHoney-4.7.0")
	saveTestConfig(t, appData, config.Config{ServerPath: missing})

	l := &Launcher{}
	v := l.ServerChannels()

	if v.State != uiview.Unavailable {
		t.Fatalf("目录不存在时应为 unavailable，实际 %s（%s）", v.State, v.Message)
	}
	if !strings.Contains(v.Message, "不存在") {
		t.Fatalf("说明应指出目录不存在，实际 %q", v.Message)
	}
}

// 服务端从未启动过（没有 Hotfix.json）→ Unavailable，并提示先启动一次服务端。
func TestServerChannelsHotfixMissing(t *testing.T) {
	appData := t.TempDir()
	serverDir := makeServer(t, appData, "")
	saveTestConfig(t, appData, config.Config{ServerPath: serverDir})

	l := &Launcher{}
	v := l.ServerChannels()

	if v.State != uiview.Unavailable {
		t.Fatalf("缺 Hotfix.json 时应为 unavailable，实际 %s（%s）", v.State, v.Message)
	}
	if !strings.Contains(v.Message, "Hotfix.json") || !strings.Contains(v.Message, "启动") {
		t.Fatalf("说明应指出先生成 Hotfix.json，实际 %q", v.Message)
	}
}

// 正常路径 + 真机形态的客户端版本（裸版本号）：
// 矩阵读得出来，但客户端落在哪条通道必须如实说「判不出来」。
func TestServerChannelsRealClientVersionIsUndetermined(t *testing.T) {
	appData := t.TempDir()
	serverDir := makeServer(t, appData, testHotfix)
	gameDir := makeGame(t, appData, "4.7.0")
	saveTestConfig(t, appData, config.Config{ServerPath: serverDir, GamePath: gameDir})

	l := &Launcher{}
	v := l.ServerChannels()

	if !v.IsUsable() {
		t.Fatalf("应可用，实际 %s（%s）", v.State, v.Message)
	}
	data := v.Value
	if len(data.Channels) != 3 {
		t.Fatalf("应解析出 3 条通道，实际 %d: %+v", len(data.Channels), data.Channels)
	}
	// 排序：国服正式版 → 国服测试版 → 国际服正式版
	wantOrder := [][3]string{
		{"CN", "PROD", "Win"},
		{"CN", "BETA", "Win"},
		{"OS", "PROD", "Win"},
	}
	for i, want := range wantOrder {
		c := data.Channels[i]
		if c.Region != want[0] || c.Channel != want[1] || c.Platform != want[2] {
			t.Fatalf("第 %d 条应为 %v，实际 %+v", i, want, c)
		}
	}
	if data.Channels[0].Version != "4.7.0" || data.Channels[1].Version != "4.7.55" {
		t.Fatalf("版本解析不符: %+v", data.Channels)
	}

	// 裸版本号 4.7.0 没有区服/通道标记 → 客户端归属 Unknown，不是 PROD
	if data.Client.State != uiview.Unknown {
		t.Fatalf("裸版本号应判为 unknown，实际 %s / %+v", data.Client.State, data.Client.Value)
	}
	if data.Client.Value.Channel != "" {
		t.Errorf("判不出来时不得填通道，实际 %q", data.Client.Value.Channel)
	}
	if data.Client.Value.Version != "4.7.0" {
		t.Errorf("版本号仍应带出来，实际 %q", data.Client.Value.Version)
	}
	if data.Match.State != uiview.Unknown {
		t.Fatalf("客户端通道未知时匹配结论必须也是 unknown，实际 %s", data.Match.State)
	}
	for _, c := range data.Channels {
		if c.IsCurrent {
			t.Errorf("判不出通道时不该标当前: %+v", c)
		}
	}
}

// 带标记的客户端版本串（上游路由用的那种形状）：能判定并匹配上。
func TestServerChannelsMarkedClientVersionMatches(t *testing.T) {
	appData := t.TempDir()
	serverDir := makeServer(t, appData, testHotfix)
	gameDir := makeGame(t, appData, "CNPRODWin4.7.0")
	saveTestConfig(t, appData, config.Config{ServerPath: serverDir, GamePath: gameDir})

	l := &Launcher{}
	v := l.ServerChannels()
	if !v.IsUsable() {
		t.Fatalf("应可用，实际 %s（%s）", v.State, v.Message)
	}
	data := v.Value
	if data.Client.State != uiview.OK {
		t.Fatalf("带标记版本应能判定，实际 %s（%s）", data.Client.State, data.Client.Message)
	}
	if !data.Channels[0].IsCurrent {
		t.Errorf("国服正式版应为当前通道: %+v", data.Channels[0])
	}
	if data.Match.State != uiview.OK || !data.Match.Value.Matched {
		t.Fatalf("应匹配，实际 %s / %+v", data.Match.State, data.Match.Value)
	}
}

// 测试版客户端：旧实现会拿 PROD 版本比而判不兼容，这里必须看得见测试通道。
func TestServerChannelsBetaClientSeesBetaChannel(t *testing.T) {
	appData := t.TempDir()
	serverDir := makeServer(t, appData, testHotfix)
	gameDir := makeGame(t, appData, "CNBETAWin4.7.55")
	saveTestConfig(t, appData, config.Config{ServerPath: serverDir, GamePath: gameDir})

	l := &Launcher{}
	v := l.ServerChannels()
	if !v.IsUsable() {
		t.Fatalf("应可用，实际 %s（%s）", v.State, v.Message)
	}
	data := v.Value
	if !data.Channels[1].IsCurrent || data.Channels[1].Channel != "BETA" {
		t.Fatalf("测试版客户端应标在 BETA 行上，实际 %+v", data.Channels)
	}
	if data.Match.State != uiview.OK || !data.Match.Value.Matched {
		t.Fatalf("测试版 4.7.55 应匹配测试通道，实际 %s / %+v", data.Match.State, data.Match.Value)
	}
}

// 客户端未配置：通道矩阵照给，客户端与匹配给出 unavailable，不编造。
func TestServerChannelsWithoutGamePath(t *testing.T) {
	appData := t.TempDir()
	serverDir := makeServer(t, appData, testHotfix)
	saveTestConfig(t, appData, config.Config{ServerPath: serverDir, GamePath: ""})

	l := &Launcher{}
	v := l.ServerChannels()
	if !v.IsUsable() {
		t.Fatalf("服务端配置完整时矩阵应可用，实际 %s（%s）", v.State, v.Message)
	}
	if v.Value.Client.State != uiview.Unavailable {
		t.Fatalf("未配置客户端时应为 unavailable，实际 %s", v.Value.Client.State)
	}
	if v.Value.Match.Value.Matched {
		t.Error("客户端未知时不得判成匹配")
	}
}
