package uiview

import (
	"context"
	"fmt"

	"silver-wolf-launcher/internal/core"
	"silver-wolf-launcher/internal/mods"
)

// GamesView 是"游戏选择器 + 安装"区块的视图。
type GamesView struct {
	Field[[]GameEntry]
}

// GameEntry 是一个游戏的可见信息。
type GameEntry struct {
	Incomplete       bool     `json:"incomplete,omitempty"`
	ReferenceVersion string   `json:"referenceVersion,omitempty"`
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Capabilities     []string `json:"capabilities"`

	// Installs 是该游戏探测到的安装。
	//
	// 单独带状态：探测失败与"没装"是两件事，
	// 界面措辞分别是"探测失败"与"未检测到游戏"。
	Installs Field[[]InstallView] `json:"installs"`

	// MissingCapabilities 是"这个游戏做不到的事"，供界面隐藏入口用。
	//
	// 用「列出缺什么」而不是「列出有什么」：界面代码写成
	// `if !supports(x)` 时，新增能力不需要改前端。
	MissingCapabilities []string `json:"missingCapabilities"`
}

// InstallView 是一条安装记录。
type InstallView struct {
	ID         string        `json:"id"`
	Root       string        `json:"root"`
	Executable string        `json:"executable"`
	Version    Field[string] `json:"version"`
	Valid      bool          `json:"valid"`
}

// BuildGames 从注册表构造游戏列表。
//
// 参数 discover 允许注入，便于测试不依赖本机真实安装。
func BuildGames(
	ctx context.Context,
	reg *core.Registry,
	discover func(context.Context, core.GameAdapter) ([]core.Installation, error),
) GamesView {
	if reg == nil || reg.Len() == 0 {
		return GamesView{Field: NewUnavailable[[]GameEntry]("没有注册任何游戏适配器")}
	}

	entries := make([]GameEntry, 0, reg.Len())
	for _, id := range reg.IDs() {
		adapter, err := reg.Get(id)
		if err != nil {
			// 注册表能列出却取不到，属于内部不一致：跳过并继续，
			// 不因为一个游戏坏掉就整块不可用。
			continue
		}

		e := GameEntry{
			ID:           adapter.ID(),
			Name:         adapter.Name(),
			Capabilities: capStrings(adapter.Capabilities()),
		}
		e.MissingCapabilities = missingCaps(adapter.Capabilities())

		if discover == nil {
			discover = defaultDiscover
		}
		insts, derr := discover(ctx, adapter)
		switch {
		case derr != nil:
			e.Installs = NewError[[]InstallView](fmt.Sprintf("探测安装失败: %v", derr))
		case len(insts) == 0:
			e.Installs = NewUnavailable[[]InstallView]("未检测到安装，请在设置中选择客户端目录")
		default:
			views := make([]InstallView, 0, len(insts))
			for _, in := range insts {
				v := InstallView{
					ID:         in.ID,
					Root:       in.Root,
					Executable: in.Executable,
					Valid:      in.Executable != "",
				}
				if in.Version == "" {
					// 版本读不到不代表安装不可用，但必须显示"未知"而不是空字符串
					v.Version = NewUnknown[string]("未能读取客户端版本")
				} else {
					v.Version = NewOK(in.Version)
				}
				views = append(views, v)
			}
			e.Installs = NewOK(views)
		}
		entries = append(entries, e)
	}

	return GamesView{Field: NewOK(entries)}
}

func defaultDiscover(ctx context.Context, a core.GameAdapter) ([]core.Installation, error) {
	return a.DetectInstallations(ctx)
}

func capStrings(caps []core.Capability) []string {
	out := make([]string, 0, len(caps))
	for _, c := range caps {
		out = append(out, string(c))
	}
	return out
}

// allCapabilities 用于计算适配器未声明的能力。
var allCapabilities = []core.Capability{
	core.CapPrivateServer,
	core.CapModInjection,
	core.CapProfile,
	core.CapNetworkHook,
	core.CapExternalServer,
	core.CapGameSettings,
}

func missingCaps(have []core.Capability) []string {
	has := map[core.Capability]bool{}
	for _, c := range have {
		has[c] = true
	}
	var out []string
	for _, c := range allCapabilities {
		if !has[c] {
			out = append(out, string(c))
		}
	}
	return out
}

// ModsView 是 MOD 区块的视图。
type ModsView struct {
	Field[ModsData]
}

// ModsData 是 MOD 列表与冲突。
type ModsData struct {
	Items   []ModView   `json:"items"`
	Library *mods.Index `json:"library,omitempty"`
	// Conflicts 非空时界面必须显示警告条，而不是让用户自己发现。
	Conflicts []ConflictView `json:"conflicts"`
}

// ModView 是单个 MOD。
type ModView struct {
	Detail  *mods.Detail `json:"detail,omitempty"`
	Name    string       `json:"name"`
	DirName string       `json:"dirName"`
	RelPath string       `json:"relPath"`
	Enabled bool         `json:"enabled"`
	// CanToggle 为 false 时界面禁用开关并显示 Reason。
	CanToggle bool   `json:"canToggle"`
	Reason    string `json:"reason"`
}

// ConflictView 是一条冲突。
type ConflictView struct {
	Kind   string   `json:"kind"`
	Names  []string `json:"names"`
	Reason string   `json:"reason"`
}

// BuildMods 扫描 MOD 目录并附带冲突信息。
//
// modsDir 为空或不存在时返回 Unavailable 而不是空列表：
// 用户需要知道"为什么这里是空的"（ADR-012 规则 7 的界面侧对应）。
func BuildMods(modsDir string) ModsView {
	if modsDir == "" {
		return ModsView{Field: NewUnavailable[ModsData](
			"未检测到 MOD 目录；请先在 XXMI 中配置 SRMI importer")}
	}

	s := mods.New(modsDir)
	list, err := s.Scan()
	if err != nil {
		return ModsView{Field: NewError[ModsData](fmt.Sprintf("扫描 MOD 失败: %v", err))}
	}

	return renderMods(list, mods.DetectConflicts(list), nil, nil)
}

func BuildModLibrary(lib mods.Library) ModsView {
	s, err := lib.Read()
	if err != nil {
		return ModsView{Field: NewError[ModsData](fmt.Sprintf("读取 MOD 库失败: %v", err))}
	}
	return renderMods(s.List, s.Conflicts, &s.Index, s.Details)
}

func renderMods(list []mods.Mod, conflicts []mods.Conflict, index *mods.Index, details map[string]*mods.Detail) ModsView {
	data := ModsData{Items: make([]ModView, 0, len(list)), Library: index}
	for _, m := range list {
		v := ModView{
			Name:      m.Name,
			DirName:   m.DirName,
			RelPath:   m.RelPath,
			Enabled:   m.Enabled,
			CanToggle: m.Name != "",
		}
		if m.Name == "" {
			v.Reason = "目录名只有禁用前缀，无法恢复原名"
		}
		v.Detail = details[m.RelPath]
		if v.Detail != nil && v.Detail.Issue != "" {
			v.CanToggle = false
			v.Reason = v.Detail.Issue
		}
		data.Items = append(data.Items, v)
	}

	for _, c := range conflicts {
		data.Conflicts = append(data.Conflicts, ConflictView{
			Kind:   string(c.Kind),
			Names:  c.Names,
			Reason: c.Reason,
		})
	}

	return ModsView{Field: NewOK(data)}
}
