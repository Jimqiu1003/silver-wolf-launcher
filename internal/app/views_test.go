package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/uiview"
	"silver-wolf-launcher/internal/xxmi"
)

// Games 在真实机器上至少应返回一个可用视图（本机已注册 HSR）。
func TestGamesViewUsable(t *testing.T) {
	l := &Launcher{}
	v := l.Games()
	if !v.IsUsable() {
		t.Fatalf("游戏视图应可用: %s", v.Message)
	}
	if len(v.Value) == 0 {
		t.Fatal("至少应有 1 个已注册游戏")
	}

	found := false
	for _, g := range v.Value {
		if g.ID == "hsr" {
			found = true
			if g.Name == "" {
				t.Error("游戏名不应为空")
			}
			// 安装状态允许是 Unavailable（没装），但不允许是零值/空状态
			if g.Installs.State == "" {
				t.Error("安装状态未初始化")
			}
		}
	}
	if !found {
		t.Fatalf("应包含 hsr，实际 %+v", v.Value)
	}
}

// 未配置 SRMI 目录时，MOD 视图必须是 Unavailable 且说明该做什么。
//
// 注意：不能只设空 AppData。没有配置文件时 config.Load 返回 Default()，
// 而 Default() 会**探测真机路径**，于是这个测试会读到本机真实的 SRMI 目录。
// 必须写一份 SRMIDir 为空的文件，才真正模拟"未配置"。
func TestModsViewWithoutSRMI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	writeAppConfig(t, dir, "") // 显式写空值，压过探测默认值

	l := &Launcher{}
	v := l.Mods()

	if v.IsUsable() {
		t.Fatalf("未配置 SRMI 时不应可用: %+v", v.Value)
	}
	if v.State != uiview.Unavailable {
		t.Fatalf("应为 Unavailable，实际 %s", v.State)
	}
	if !strings.Contains(v.Message, "SRMI") {
		t.Fatalf("说明应指出缺 SRMI 配置: %s", v.Message)
	}
}

// 配置指向不存在的 importer 目录 → 明确报错，不返回空列表。
func TestModsViewInvalidImporterPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)

	// 造一个"launcher 根目录"：SRMI 的父目录
	launcherRoot := filepath.Join(dir, "XXMI-Launcher")
	if err := os.MkdirAll(filepath.Join(launcherRoot, "SRMI"), 0o755); err != nil {
		t.Fatal(err)
	}
	// XXMI 配置把 importer 指向一个不存在的目录
	cfgJSON := `{
      "Packages": {"packages": {"SRMI": {"deployed_version": "2.4.3"}}},
      "Importers": {"SRMI": {"Importer": {"importer_folder": "MISSING/", "game_folder": ""}}}
    }`
	if err := os.WriteFile(
		filepath.Join(launcherRoot, "XXMI Launcher Config.json"),
		[]byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	// 让 config.Load 读到指向该 SRMI 的配置
	writeAppConfig(t, dir, filepath.Join(launcherRoot, "SRMI"))

	l := &Launcher{}
	v := l.Mods()

	if v.IsUsable() {
		t.Fatal("importer 目录不存在时不应可用")
	}
	if !strings.Contains(v.Message, "importer") && !strings.Contains(v.Message, "不存在") {
		t.Fatalf("应说明目录问题: %s", v.Message)
	}
}

// 正常路径：XXMI 配置存在且 importer 有效 → 返回 MOD 列表。
func TestModsViewResolvesThroughXXMIConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)

	launcherRoot := filepath.Join(dir, "XXMI-Launcher")
	srmi := filepath.Join(launcherRoot, "SRMI")
	if err := os.MkdirAll(filepath.Join(srmi, "Mods", "SkinA"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srmi, "Mods", "DISABLEDSkinB"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgJSON := `{
      "Packages": {"packages": {"SRMI": {"deployed_version": "2.4.3"}}},
      "Importers": {"SRMI": {"Importer": {"importer_folder": "SRMI/"}}}
    }`
	if err := os.WriteFile(filepath.Join(launcherRoot, "XXMI Launcher Config.json"),
		[]byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	writeAppConfig(t, dir, srmi)

	l := &Launcher{}
	v := l.Mods()
	if !v.IsUsable() {
		t.Fatalf("应可用: %s", v.Message)
	}
	if len(v.Value.Items) != 2 {
		t.Fatalf("应有 2 个 MOD，实际 %d", len(v.Value.Items))
	}
	if !v.Value.Items[0].Enabled {
		t.Fatal("启用的应排在前面")
	}
}

// 没有 XXMI 配置时回退到「SRMIDir 就是 importer 根」——仍是派生，不是第二份路径。
func TestModsViewFallsBackToSRMIDirAsRoot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)

	srmi := filepath.Join(dir, "standalone-srmi")
	if err := os.MkdirAll(filepath.Join(srmi, "Mods", "OnlyMod"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeAppConfig(t, dir, srmi)

	l := &Launcher{}
	v := l.Mods()
	if !v.IsUsable() {
		t.Fatalf("应可用: %s", v.Message)
	}
	if len(v.Value.Items) != 1 || v.Value.Items[0].Name != "OnlyMod" {
		t.Fatalf("MOD 不符: %+v", v.Value.Items)
	}
}

// modsDirReason 必须把三类失败翻译成不同的措辞。
func TestModsDirReasonDistinguishesCauses(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errNoSRMI, "尚未配置 SRMI"},
		{errors.Join(xxmi.ErrConfigMissing), "未找到 XXMI"},
		{xxmi.ErrConfigCorrupt, "无法解析"},
		{xxmi.ErrPathInvalid, "importer 目录不存在"},
	}
	for _, c := range cases {
		got := modsDirReason(c.err)
		if !strings.Contains(got, c.want) {
			t.Errorf("错误 %v 的说明应含 %q，实际 %q", c.err, c.want, got)
		}
	}

	// 未知错误不应被误判成三类之一
	got := modsDirReason(errors.New("磁盘错误"))
	if !strings.Contains(got, "磁盘错误") {
		t.Errorf("未知错误应透传原文，实际 %q", got)
	}
}

// writeAppConfig 在临时 AppData 下写一份 silverwolf.json。
func writeAppConfig(t *testing.T, appData, srmiDir string) {
	t.Helper()
	dir := filepath.Join(appData, "SilverWolfLauncher")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{SRMIDir: srmiDir, HTTPPort: 21000, GamePort: 23301}
	if err := cfg.Save(); err != nil {
		t.Fatalf("写配置失败: %v", err)
	}
}

func TestGamesRespectsConfiguredDirectory(t *testing.T) {
	useTempConfigDir(t)
	root := t.TempDir()
	client := filepath.Join(root, "games", "custom")
	if err := os.MkdirAll(filepath.Join(client, "StarRail_Data"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(client, "StarRail.exe"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	c := configLike()
	c.GamePath = client
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	l := &Launcher{}
	games := l.Games()
	if len(games.Value) == 0 || len(games.Value[0].Installs.Value) != 1 || games.Value[0].Installs.Value[0].Root != client {
		t.Fatalf("游戏库与已保存目录不同: %+v", games)
	}
	if _, err := officialLauncher(client); err == nil {
		t.Fatal("缺少官方启动器时应提示")
	}
	path := filepath.Join(root, "launcher.exe")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if actual, err := officialLauncher(client); err != nil || actual != path {
		t.Fatalf("启动器探测失败 %q %v", actual, err)
	}
}

func TestSaveRejectsInvalidServerPorts(t *testing.T) {
	dir := useTempConfigDir(t)
	for _, ports := range [][2]int{{-1, 1}, {65536, 1}, {1, -1}, {1, 65536}} {
		c := configLike()
		c.HTTPPort, c.GamePort = ports[0], ports[1]
		if _, err := (&Launcher{}).SaveSettings(c); err == nil || !strings.Contains(err.Error(), "端口超出范围") {
			t.Fatalf("应拒绝端口 %v，实际 %v", ports, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "silverwolf.json")); !os.IsNotExist(err) {
		t.Fatal("无效配置不应落盘")
	}
}
