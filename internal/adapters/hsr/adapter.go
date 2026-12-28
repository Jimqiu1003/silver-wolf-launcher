// Package hsr 把 internal/hsr 的能力包装成 core.GameAdapter。
//
// 这一层的意义：让 core 与所有上层代码**不必知道 HSR 存在**。
// internal/hsr 仍然是 HSR 事实的唯一来源（客户端版本、服务端识别、端口规则），
// 本包只做形状转换，不复制任何业务规则。
//
// 决策依据：docs/adr/ADR-010-multi-game-config.md
package hsr

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/core"
	hsrpkg "silver-wolf-launcher/internal/hsr"
)

// GameID 是 HSR 的稳定标识。已写进数据模型，不得更改。
const GameID = "hsr"

// Adapter 是 HSR 的 core.GameAdapter 实现。
type Adapter struct {
	// discover 可注入，便于测试不依赖本机真实安装。
	discover func() string
}

var _ core.GameAdapter = (*Adapter)(nil)

// New 返回使用真实探测函数的适配器。
func New() *Adapter {
	return &Adapter{}
}

// newWithDiscover 供测试注入探测函数。
func newWithDiscover(fn func() string) *Adapter { return &Adapter{discover: fn} }

func (a *Adapter) ID() string   { return GameID }
func (a *Adapter) Name() string { return "崩坏：星穹铁道" }

// Capabilities 声明 HSR 支持的能力。
//
// 只列**真实实现且已验证**的：R1–R6 把私服链路、MOD 注入、会话做完了；
// Profile 的持久化在 internal/store（CreateProfile / ListProfiles /
// ActivateProfile / DeleteProfile / ActiveProfile），会话层绑定在
// internal/app/profiles.go，两端都齐了，所以现在可以声明
// ——在此之前声明确实等于说谎，那条注释的结论当时是对的。
func (a *Adapter) Capabilities() []core.Capability {
	return []core.Capability{
		core.CapPrivateServer,
		core.CapGameSettings,
		core.CapModInjection,
		core.CapProfile,
		core.CapNetworkHook,
		core.CapExternalServer,
	}
}

// DetectInstallations 尝试定位本机安装。
//
// 找不到不算错误（返回空切片）：用户可能还没装游戏，
// 那不是"适配器失败"，而是"没有安装"。
func (a *Adapter) DetectInstallations(ctx context.Context) ([]core.Installation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var dir string
	if a.discover != nil {
		dir = a.discover()
	} else {
		// Load 在没有配置时自动探测，有配置时与实际启动使用同一目录。
		cfg, err := config.Load()
		if err != nil {
			return nil, err
		}
		dir = cfg.GamePath
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, nil
	}
	if config.ValidateGame(dir) != nil {
		// 探测到的目录不可用：当作没找到，而不是报错。
		return nil, nil
	}

	inst := core.Installation{
		ID:         GameID + "-detected",
		GameID:     GameID,
		Root:       filepath.Clean(dir),
		Executable: filepath.Join(filepath.Clean(dir), "StarRail.exe"),
		Version:    "",
	}
	// 客户端版本读不到不是致命错误：安装仍然可用，只是版本未知。
	if v, err := hsrpkg.ClientVersion(dir); err == nil {
		inst.Version = v
	}
	return []core.Installation{inst}, nil
}

// ValidateInstallation 校验用户指定的安装。
//
// 直接复用 config.ValidateGame：校验规则只能有一份，
// 在 adapter 里另写一套判断迟早会与主流程不一致。
func (a *Adapter) ValidateInstallation(ctx context.Context, inst core.Installation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(inst.Root) == "" {
		return fmt.Errorf("%w: 未指定游戏目录", core.ErrNotConfigured)
	}
	if err := config.ValidateGame(inst.Root); err != nil {
		return err
	}
	return nil
}

// LoadConfig 读取游戏侧配置。
//
// HSR 的"游戏配置"目前指：客户端目录、版本、以及可选的私服运行时参数。
// 服务端 Config.json 里的端口规则由 internal/hsr 解释，这里只把结果交出去，
// 不在 adapter 里重新解析 JSON——那是第二份真相。
func (a *Adapter) LoadConfig(ctx context.Context, inst core.Installation) (core.GameConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := a.ValidateInstallation(ctx, inst); err != nil {
		return nil, err
	}

	cfg := core.GameConfig{
		"gameId": GameID,
		"root":   inst.Root,
	}

	version := inst.Version
	if version == "" {
		if v, err := hsrpkg.ClientVersion(inst.Root); err == nil {
			version = v
		}
	}
	if version != "" {
		cfg["clientVersion"] = version
	}

	// 服务端运行时参数（如果配置过）。读不到就留空，不报错——
	// 没配服务端的用户也应该能读到客户端配置。
	if serverDir := strings.TrimSpace(config.DiscoverServerDir()); serverDir != "" {
		srv := hsrpkg.Server{Dir: serverDir, Name: filepath.Base(serverDir)}
		if rt, err := srv.Runtime(); err == nil {
			cfg["serverDir"] = serverDir
			cfg["httpPort"] = rt.HTTPPort
			cfg["gamePort"] = rt.GamePort
		}
	}

	return cfg, nil
}
