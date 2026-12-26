// Package core 是与具体游戏无关的内核。
//
// 这里的规则只有一条：**core 不得知道任何具体游戏的存在**。
// 游戏相关的知识全部放在 internal/adapters/<game> 里，
// 通过 GameAdapter 接口向内提供。
//
// 这条规则由 core/adapter_test.go 的依赖方向测试强制：
// 一旦有人在 core 里 import internal/hsr 或 internal/adapters，测试立刻失败。
// 决策依据：docs/adr/ADR-010-multi-game-config.md
package core

import (
	"context"
	"errors"
	"fmt"
)

// 内核级错误。
//
// 全部可被 errors.Is 判定：调用方需要能区分「不支持」与「出错了」，
// 因为前者要显示成能力缺失，后者要显示成故障。
var (
	// ErrUnsupported 表示当前游戏适配器不支持该能力。
	//
	// ADR-010 要求：不支持必须明确返回，不允许静默跳过或退化成空实现。
	ErrUnsupported = errors.New("当前游戏不支持该能力")

	// ErrUnknownGame 表示注册表里没有这个游戏。
	ErrUnknownGame = errors.New("未注册的游戏")

	// ErrNotConfigured 表示该游戏尚未完成配置（例如没选安装路径）。
	ErrNotConfigured = errors.New("该游戏尚未配置")
)

// Capability 是一项游戏能力的声明。
//
// 用能力而不是 if gameID == "hsr"：每加一个游戏就改 core 的做法不可持续。
type Capability string

const (
	// CapGameSettings 表示当前游戏接入启动器的游戏配置编辑器。
	CapGameSettings Capability = "game-settings"
	// CapPrivateServer 表示该游戏有私服链路。
	CapPrivateServer Capability = "private-server"
	// CapModInjection 表示支持 MOD 注入。
	CapModInjection Capability = "mod-injection"
	// CapProfile 表示支持 Profile 切换。
	CapProfile Capability = "profile"
	// CapNetworkHook 表示需要 MITM 重定向才能连私服。
	CapNetworkHook Capability = "network-hook"
	// CapExternalServer 表示由本启动器管理外部服务端进程。
	CapExternalServer Capability = "external-server"
	// CapGameLab uses per-game process, launch and update controls.
	CapGameLab Capability = "game-lab"
	CapPlayers Capability = "players"
)

// Installation 是一个游戏安装。
//
// ID 由 core 生成并持久化；GameID 只作标识，**不得**参与路径拼接
// （ADR-010 §Security：防止用 game id 做路径穿越）。
type Installation struct {
	ID         string
	GameID     string
	Root       string // 安装根目录
	Executable string // 主程序完整路径
	Version    string // 可空：适配器读不到版本时留空，不等于"未知版本=可用"
}

// GameConfig 是适配器私有的配置。
//
// core 只负责存取，**不解释**里面的字段。这样新增游戏不必改 core 的 schema。
type GameConfig map[string]any

// GameAdapter 是一个游戏的适配器。
//
// 方法数上限 8（ADR-010 约束）：只抽 HSR 真实用到的能力，
// 不为假想中的游戏预留方法。
//
// 适配器**不得**自行启动进程、注入 DLL 或写配置文件——
// 那些是 core 的服务，必须经过统一的信任与安全校验（ADR-009）。
type GameAdapter interface {
	// ID 是稳定标识，如 "hsr"。一旦发布不得更改（会写进数据库）。
	ID() string
	// Name 是展示名。
	Name() string
	// Capabilities 声明本游戏支持的能力集合。
	Capabilities() []Capability

	// DetectInstallations 尝试自动发现本机安装。
	// 找不到不算错误，返回空切片即可。
	DetectInstallations(ctx context.Context) ([]Installation, error)
	// ValidateInstallation 校验一个用户指定的安装是否可用。
	ValidateInstallation(ctx context.Context, inst Installation) error
	// LoadConfig 读取该安装对应的游戏侧配置。
	LoadConfig(ctx context.Context, inst Installation) (GameConfig, error)
}

// Requires 检查适配器是否声明了某能力，未声明时返回包装过的 ErrUnsupported。
//
// 这是 core 侧唯一的判定方式：调用方拿到的错误已经带上能力名，
// 可以直接展示给用户，不必自己拼消息。
func Requires(a GameAdapter, cap Capability) error {
	for _, c := range a.Capabilities() {
		if c == cap {
			return nil
		}
	}
	return fmt.Errorf("%w: %s 未声明能力 %q", ErrUnsupported, a.Name(), cap)
}

// HasCapability 是无错误的布尔版本，供界面判断是否显示入口。
//
// 注意：**只用它做展示判断**。真正执行操作前必须再调 Requires，
// 否则一次能力列表的竞态就会变成执行了不支持的操作。
func HasCapability(a GameAdapter, cap Capability) bool {
	return Requires(a, cap) == nil
}
