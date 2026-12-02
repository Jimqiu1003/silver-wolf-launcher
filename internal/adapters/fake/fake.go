// Package fake 是一个**仅用于测试**的游戏适配器。
//
// 它存在的唯一目的：证明新增游戏不需要修改 core（ADR-010 的验收标准之一）。
// 它不代表任何真实游戏，也不得被生产代码引用。
package fake

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"silver-wolf-launcher/internal/core"
)

// Adapter 是可配置行为的假适配器。
type Adapter struct {
	GameID      string
	DisplayName string
	Caps        []core.Capability
	Installs    []core.Installation
	DetectErr   error
	ValidateErr error
	Config      core.GameConfig

	// DetectCalls 记录调用次数，供测试断言"缓存/复用"类行为
	DetectCalls int
}

var _ core.GameAdapter = (*Adapter)(nil)

func (a *Adapter) ID() string   { return a.GameID }
func (a *Adapter) Name() string { return a.DisplayName }

func (a *Adapter) Capabilities() []core.Capability {
	return append([]core.Capability(nil), a.Caps...)
}

func (a *Adapter) DetectInstallations(ctx context.Context) ([]core.Installation, error) {
	a.DetectCalls++
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.DetectErr != nil {
		return nil, a.DetectErr
	}
	return append([]core.Installation(nil), a.Installs...), nil
}

func (a *Adapter) ValidateInstallation(ctx context.Context, inst core.Installation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.ValidateErr != nil {
		return a.ValidateErr
	}
	if inst.Root == "" {
		return fmt.Errorf("%w: 未指定安装目录", core.ErrNotConfigured)
	}
	return nil
}

func (a *Adapter) LoadConfig(ctx context.Context, inst core.Installation) (core.GameConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.Config == nil {
		return core.GameConfig{}, nil
	}
	out := make(core.GameConfig, len(a.Config))
	for k, v := range a.Config {
		out[k] = v
	}
	return out, nil
}

// NewMinimal 返回一个只声明最基础能力的适配器，用于简单用例。
func NewMinimal(id, name string) *Adapter {
	return &Adapter{GameID: id, DisplayName: name}
}

// NewWithTempInstall 造一个指向临时目录的安装，供需要真实路径的测试使用。
//
// 返回的 installation 里 Executable 指向一个真实存在的空文件，
// 这样路径相关逻辑（存在性、规范化）可以被真实覆盖。
func NewWithTempInstall(t interface {
	TempDir() string
	Fatalf(string, ...any)
}, id, name string) (*Adapter, core.Installation) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "game.exe")
	if err := os.WriteFile(exe, []byte("MZ fake"), 0o644); err != nil {
		t.Fatalf("创建假可执行文件失败: %v", err)
	}
	inst := core.Installation{
		ID:         id + "-install-1",
		GameID:     id,
		Root:       dir,
		Executable: exe,
		Version:    "0.0.0-fake",
	}
	a := &Adapter{
		GameID:      id,
		DisplayName: name,
		Caps:        []core.Capability{core.CapProfile},
		Installs:    []core.Installation{inst},
	}
	return a, inst
}

// ErrBoom 供测试构造失败路径。
var ErrBoom = errors.New("fake: 预定失败")
