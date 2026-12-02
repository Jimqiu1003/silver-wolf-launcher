package fake

import (
	"context"
	"path/filepath"
	"testing"

	"silver-wolf-launcher/internal/core"
)

// fake 必须满足接口契约——它的全部价值就是"证明 core 能对接一个非 HSR 的游戏"。
func TestAdapterSatisfiesContract(t *testing.T) {
	a, inst := NewWithTempInstall(t, "testgame", "Test Game")

	if a.ID() != "testgame" || a.Name() != "Test Game" {
		t.Fatalf("标识不符: %s / %s", a.ID(), a.Name())
	}
	if filepath.Base(inst.Executable) != "game.exe" {
		t.Fatalf("假安装的可执行文件不对: %s", inst.Executable)
	}

	got, err := a.DetectInstallations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Root != inst.Root {
		t.Fatalf("检测结果不符: %+v", got)
	}

	if err := a.ValidateInstallation(context.Background(), inst); err != nil {
		t.Fatalf("应通过: %v", err)
	}
	if err := a.ValidateInstallation(context.Background(), core.Installation{}); err == nil {
		t.Fatal("空安装应被拒绝")
	}
}

// 能力切片不得与内部状态共享底层数组。
func TestCapabilitiesAreCopied(t *testing.T) {
	a := NewMinimal("x", "X")
	a.Caps = []core.Capability{core.CapProfile}

	got := a.Capabilities()
	if len(got) != 1 {
		t.Fatalf("能力数量: %d", len(got))
	}
	got[0] = "mutated"
	if a.Capabilities()[0] != core.CapProfile {
		t.Fatal("Capabilities() 暴露了内部切片")
	}
}

// 取消的 context 必须被尊重（适配器不能无视调用方的取消）。
func TestDetectHonoursCancellation(t *testing.T) {
	a := NewMinimal("x", "X")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := a.DetectInstallations(ctx); err == nil {
		t.Fatal("已取消的 context 应返回错误")
	}
}
