package adapters

import (
	"context"
	"testing"

	"silver-wolf-launcher/internal/adapters/fake"
	"silver-wolf-launcher/internal/core"
)

// 默认注册表必须包含 HSR，且 HSR 能通过 core 的接口被使用。
func TestDefaultRegistersHSR(t *testing.T) {
	r, err := Default()
	if err != nil {
		t.Fatalf("默认注册表构造失败: %v", err)
	}
	if r.Len() != 4 {
		t.Fatalf("应有四个适配器，实际 %d: %v", r.Len(), r.IDs())
	}
	for _, id := range []string{"wuwa", "genshin", "zzz"} {
		for _, cap := range []core.Capability{core.CapGameLab, core.CapExternalServer, core.CapPrivateServer, core.CapModInjection, core.CapPlayers} {
			if err := r.RequireCapability(id, cap); err != nil {
				t.Error(err)
			}
		}
		if r.Supports(id, core.CapNetworkHook) || r.Supports(id, core.CapProfile) {
			t.Fatalf("unexpected HSR-only capability on %s", id)
		}
	}

	a, err := r.Get("hsr")
	if err != nil {
		t.Fatalf("应能取到 hsr: %v", err)
	}
	if a.ID() != "hsr" {
		t.Fatalf("ID 不符: %s", a.ID())
	}
}

// 通过注册表调用能力检查（执行路径的入口）。
func TestDefaultCapabilityRouting(t *testing.T) {
	r, _ := Default()

	if err := r.RequireCapability("hsr", core.CapPrivateServer); err != nil {
		t.Fatalf("HSR 应支持私服: %v", err)
	}
	if err := r.RequireCapability("hsr", core.CapProfile); err != nil {
		t.Fatalf("Profile 已实现（store + app/profiles.go），应支持: %v", err)
	}
}

// 新增一个模拟游戏不需要改 core 或 adapters 的任何现有代码路径。
func TestExtendWithFakeGame(t *testing.T) {
	f := fake.NewMinimal("mock-game", "模拟游戏")
	f.Caps = []core.Capability{core.CapProfile}

	r, err := DefaultWith(f)
	if err != nil {
		t.Fatalf("扩展注册失败: %v", err)
	}
	if r.Len() != 5 {
		t.Fatalf("应有 5 个适配器，实际 %d", r.Len())
	}
	if r.IDs()[0] != "hsr" {
		t.Fatalf("HSR 应排在最前，实际顺序: %v", r.IDs())
	}
	if !r.Supports("mock-game", core.CapProfile) {
		t.Fatal("模拟游戏应声明了 Profile")
	}
	if r.Supports("mock-game", core.CapPrivateServer) {
		t.Fatal("模拟游戏未声明私服能力")
	}
}

// 重复 ID 在注册表层面仍然被拒绝（包含与内置 HSR 撞名的情况）。
func TestDefaultWithRejectsDuplicateHSR(t *testing.T) {
	dup := fake.NewMinimal("hsr", "冒名顶替")
	if _, err := DefaultWith(dup); err == nil {
		t.Fatal("与内置 HSR 同 ID 应注册失败")
	}
}

// 端到端：注册表 → 适配器 → 探测（本机没有客户端时应返回空而不是报错）。
func TestDefaultDetectDoesNotError(t *testing.T) {
	r, _ := Default()
	a, _ := r.Get("hsr")

	insts, err := a.DetectInstallations(context.Background())
	if err != nil {
		t.Fatalf("探测不应报错: %v", err)
	}
	if len(insts) > 0 {
		t.Logf("探测到 %d 个安装，第一个: %s (版本 %q)", len(insts), insts[0].Root, insts[0].Version)
		for _, i := range insts {
			if i.GameID != "hsr" {
				t.Errorf("安装的 GameID 不符: %s", i.GameID)
			}
		}
	}
}
