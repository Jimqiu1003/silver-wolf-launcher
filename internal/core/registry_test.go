package core

import (
	"context"
	"errors"
	"testing"
)

// stubAdapter 是 core 测试内部用的最小适配器。
//
// 刻意不用 internal/adapters/fake：那个包 import core，
// 而 core 的测试再 import 它 => import cycle。
// fake 包供 core 之外的使用方（adapters、app 的测试）使用。
type stubAdapter struct {
	id     string
	name   string
	caps   []Capability
	insts  []Installation
	valErr error
	cfg    GameConfig
}

var _ GameAdapter = (*stubAdapter)(nil)

func (s *stubAdapter) ID() string   { return s.id }
func (s *stubAdapter) Name() string { return s.name }
func (s *stubAdapter) Capabilities() []Capability {
	return append([]Capability(nil), s.caps...)
}
func (s *stubAdapter) DetectInstallations(ctx context.Context) ([]Installation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]Installation(nil), s.insts...), nil
}
func (s *stubAdapter) ValidateInstallation(ctx context.Context, inst Installation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.valErr != nil {
		return s.valErr
	}
	if inst.Root == "" {
		return ErrNotConfigured
	}
	return nil
}
func (s *stubAdapter) LoadConfig(ctx context.Context, _ Installation) (GameConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.cfg == nil {
		return GameConfig{}, nil
	}
	return s.cfg, nil
}

func stub(id, name string) *stubAdapter { return &stubAdapter{id: id, name: name} }

// 注册后能按 ID 取回，并保持注册顺序。
func TestRegistryBasics(t *testing.T) {
	a := stub("alpha", "Alpha Game")
	b := stub("beta", "Beta Game")

	r, err := NewRegistry(a, b)
	if err != nil {
		t.Fatalf("注册应成功: %v", err)
	}
	if r.Len() != 2 {
		t.Fatalf("数量 = %d", r.Len())
	}
	if got := r.IDs(); got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("注册顺序丢失: %v", got)
	}

	got, err := r.Get("beta")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name() != "Beta Game" {
		t.Fatalf("取错适配器: %s", got.Name())
	}
}

// 未知游戏要能区分出来（界面据此显示"未注册"，而不是"出错"）。
func TestRegistryUnknownGame(t *testing.T) {
	r, _ := NewRegistry(stub("alpha", "Alpha"))
	_, err := r.Get("nope")
	if !errors.Is(err, ErrUnknownGame) {
		t.Fatalf("应返回 ErrUnknownGame，实际 %v", err)
	}
}

// 重复 ID 必须报错：ID 会写进数据库并作外键，静默覆盖会让数据指向另一实现。
func TestRegistryRejectsDuplicateID(t *testing.T) {
	_, err := NewRegistry(stub("same", "A"), stub("same", "B"))
	if err == nil {
		t.Fatal("重复 ID 应报错")
	}
}

func TestRegistryRejectsNilAndEmptyID(t *testing.T) {
	if _, err := NewRegistry(nil); err == nil {
		t.Error("nil 适配器应报错")
	}
	if _, err := NewRegistry(stub("", "NoID")); err == nil {
		t.Error("空 ID 应报错")
	}
}

// 不支持的能力必须返回可判定的错误，而不是 false/空实现。
func TestRequiresUnsupported(t *testing.T) {
	a := stub("alpha", "Alpha")
	a.caps = []Capability{CapProfile}

	if err := Requires(a, CapProfile); err != nil {
		t.Fatalf("已声明的能力应通过: %v", err)
	}

	err := Requires(a, CapModInjection)
	if err == nil {
		t.Fatal("未声明的能力应报错")
	}
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("应为 ErrUnsupported，实际 %v", err)
	}
}

// 注册表层面的能力判定：未知游戏 → false（界面不显示入口）。
func TestRegistrySupports(t *testing.T) {
	a := stub("alpha", "Alpha")
	a.caps = []Capability{CapPrivateServer}
	r, _ := NewRegistry(a)

	if !r.Supports("alpha", CapPrivateServer) {
		t.Error("已声明能力应为 true")
	}
	if r.Supports("alpha", CapProfile) {
		t.Error("未声明能力应为 false")
	}
	if r.Supports("ghost", CapPrivateServer) {
		t.Error("未注册游戏应为 false")
	}
}

// 执行路径用 RequireCapability，错误里要带能力名（可直接展示）。
func TestRegistryRequireCapability(t *testing.T) {
	a := stub("alpha", "Alpha")
	r, _ := NewRegistry(a)

	err := r.RequireCapability("alpha", CapProfile)
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("应返回 ErrUnsupported，实际 %v", err)
	}
	if !contains(string(err.Error()), string(CapProfile)) {
		t.Fatalf("错误信息应含能力名，实际: %v", err)
	}

	if err := r.RequireCapability("ghost", CapProfile); !errors.Is(err, ErrUnknownGame) {
		t.Fatalf("未知游戏应返回 ErrUnknownGame，实际 %v", err)
	}
}

// 适配器返回的切片不得与内部状态共享底层数组（防止调用方改到注册表里的对象）。
func TestRegistryDoesNotExposeInternalSlices(t *testing.T) {
	a := stub("alpha", "Alpha")
	r, _ := NewRegistry(a)

	ids := r.IDs()
	ids[0] = "mutated"
	if r.IDs()[0] != "alpha" {
		t.Fatal("IDs() 暴露了内部切片")
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
