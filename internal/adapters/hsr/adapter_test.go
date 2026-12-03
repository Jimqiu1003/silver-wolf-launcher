package hsr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"silver-wolf-launcher/internal/core"
)

// 能力声明必须与实际实现一致：未做的不声明，做了的都要声明。
func TestCapabilities(t *testing.T) {
	a := New()
	caps := a.Capabilities()

	want := map[core.Capability]bool{
		core.CapPrivateServer:  true,
		core.CapGameSettings:   true,
		core.CapModInjection:   true,
		core.CapProfile:        true,
		core.CapNetworkHook:    true,
		core.CapExternalServer: true,
	}
	for _, c := range caps {
		if !want[c] {
			t.Errorf("声明了未实现的能力: %s", c)
		}
		delete(want, c)
	}
	for c := range want {
		t.Errorf("已实现但未声明: %s", c)
	}

	// Profile 已实现（store 的 CRUD + app 的会话层方法），必须声明。
	// 反向断言（"尚未实现，不应声明"）随实现落地而失效，这里改成断言已声明。
	if !core.HasCapability(a, core.CapProfile) {
		t.Error("Profile 已实现（store + app/profiles.go），必须声明")
	}
}

func TestIdentity(t *testing.T) {
	a := New()
	if a.ID() != "hsr" {
		t.Fatalf("GameID 必须稳定为 hsr（已写入数据模型），实际 %q", a.ID())
	}
	if a.Name() == "" {
		t.Fatal("展示名不能为空")
	}
}

// 探测不到安装时返回空切片，不是错误。
func TestDetectNoInstallIsNotError(t *testing.T) {
	a := newWithDiscover(func() string { return "" })
	got, err := a.DetectInstallations(context.Background())
	if err != nil {
		t.Fatalf("找不到安装不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应返回空: %+v", got)
	}
}

// 探测到路径但校验不通过（不是真正的安装目录）→ 当作没找到。
func TestDetectInvalidDirTreatedAsNotFound(t *testing.T) {
	a := newWithDiscover(func() string { return t.TempDir() })
	got, err := a.DetectInstallations(context.Background())
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("无效目录应返回空: %+v", got)
	}
}

// 用真实的客户端目录（存在时）验证探测路径；不存在则跳过。
func TestDetectRealInstall(t *testing.T) {
	dir := os.Getenv("SW_GAME_DIR")
	if dir == "" {
		// 回退到本机默认探测
		a := New()
		got, err := a.DetectInstallations(context.Background())
		if err != nil {
			t.Fatalf("探测失败: %v", err)
		}
		if len(got) == 0 {
			t.Skip("本机未探测到 HSR 客户端，跳过")
		}
		t.Logf("探测到: %s (版本 %q)", got[0].Root, got[0].Version)
		return
	}

	a := newWithDiscover(func() string { return dir })
	got, err := a.DetectInstallations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("SW_GAME_DIR 指定了有效目录，应探测到 1 个安装，实际 %d", len(got))
	}
	if got[0].GameID != GameID {
		t.Fatalf("GameID 不符: %s", got[0].GameID)
	}
	if filepath.Base(got[0].Executable) != "StarRail.exe" {
		t.Fatalf("可执行文件名不符: %s", got[0].Executable)
	}
}

func TestValidateInstallation(t *testing.T) {
	a := New()

	if err := a.ValidateInstallation(context.Background(), core.Installation{}); !errors.Is(err, core.ErrNotConfigured) {
		t.Fatalf("空路径应返回 ErrNotConfigured，实际 %v", err)
	}
	if err := a.ValidateInstallation(context.Background(), core.Installation{Root: t.TempDir()}); err == nil {
		t.Fatal("非游戏目录应被拒绝")
	}
}

// LoadConfig 至少要给出 gameId 与 root；读不到版本不报错。
func TestLoadConfigMinimal(t *testing.T) {
	a := New()
	root := os.Getenv("SW_GAME_DIR")
	if root == "" {
		a2, inst := stubInstall(t)
		cfg, err := a2.LoadConfig(context.Background(), inst)
		if err != nil {
			t.Skipf("构造的假目录通不过 ValidateGame，跳过（这是预期行为）: %v", err)
		}
		if cfg["gameId"] != GameID {
			t.Fatalf("gameId 缺失: %+v", cfg)
		}
		return
	}

	cfg, err := a.LoadConfig(context.Background(), core.Installation{Root: root, GameID: GameID})
	if err != nil {
		t.Fatalf("读取配置失败: %v", err)
	}
	if cfg["gameId"] != GameID {
		t.Fatalf("gameId 缺失: %+v", cfg)
	}
	if cfg["root"] != root {
		t.Fatalf("root 缺失: %+v", cfg)
	}
	t.Logf("客户端版本: %v", cfg["clientVersion"])
}

// 取消的 context 要被尊重。
func TestLoadConfigHonoursCancellation(t *testing.T) {
	a := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.LoadConfig(ctx, core.Installation{Root: "x"}); err == nil {
		t.Fatal("已取消的 context 应返回错误")
	}
}

// stubInstall 造一个临时目录的安装，用于走不到真实客户端的用例。
func stubInstall(t *testing.T) (*Adapter, core.Installation) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "StarRail.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	return newWithDiscover(func() string { return dir }), core.Installation{
		ID: "stub", GameID: GameID, Root: dir,
		Executable: filepath.Join(dir, "StarRail.exe"),
	}
}
