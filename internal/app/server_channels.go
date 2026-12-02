package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/uiview"
)

// ServerChannels 返回服务端声明的通道矩阵与当前客户端的归属（U4）。
//
// 这里的「双通道」不是开关：上游按客户端上报的版本串里有没有 CNBETA / CNPROD
// 决定 dispatch，启动器改不了那串东西。所以本方法只回答三件事——
// 服务端支持哪些 (区服, 通道, 平台)、各自版本多少、当前客户端落在哪一条、
// 以及两者是否对得上。判不出来时如实给 Unknown，不拿正式版当默认值。
//
// 决策依据：docs/adr/ADR-012-xxmi-importer-authority.md 里「谁是权威」的同一套立场——
// 通道归属的权威是运行期生成的 Config/Hotfix.json，不是本地的假设。
func (l *Launcher) ServerChannels() uiview.ServerChannelsView {
	cfg, err := config.Load()
	if err != nil {
		return uiview.ServerChannelsView{Field: uiview.NewError[uiview.ServerChannelsData](
			"读取配置失败: " + err.Error())}
	}

	entries, err := l.serverChannelEntries(cfg)
	if err != nil {
		return uiview.ServerChannelsView{Field: serverChannelsFailure(cfg, err)}
	}
	return uiview.BuildServerChannels(entries, l.clientChannel(cfg))
}

var (
	errNoServerPath   = errors.New("未配置服务端目录")
	errServerDirGone  = errors.New("服务端目录不存在")
	errServerNotReady = errors.New("服务端目录不可用")
)

// serverChannelEntries 读取配置指向的服务端目录里的通道矩阵。
func (l *Launcher) serverChannelEntries(cfg config.Config) ([]uiview.ChannelInput, error) {
	dir := strings.TrimSpace(cfg.ServerPath)
	if dir == "" {
		return nil, errNoServerPath
	}
	info, statErr := os.Stat(dir)
	if statErr != nil {
		return nil, fmt.Errorf("%w: %s", errServerDirGone, dir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: %s 不是目录", errServerNotReady, dir)
	}

	keys, err := hsr.ParseChannels(dir)
	if err != nil {
		return nil, err
	}

	out := make([]uiview.ChannelInput, 0, len(keys))
	for _, k := range keys {
		out = append(out, uiview.ChannelInput{
			Region:   k.Region,
			Channel:  k.Channel,
			Platform: k.Platform,
			Version:  k.Version,
		})
	}
	return out, nil
}

// serverChannelsFailure 把内部错误翻译成用户能照做的一句话。
//
// 四类失败必须分开说（同 views.go 的 modsDirReason）：未配置 / 目录不在 /
// Hotfix.json 还没生成 / 文件坏了。合成一句「读取失败」等于什么都没说。
func serverChannelsFailure(cfg config.Config, err error) uiview.Field[uiview.ServerChannelsData] {
	switch {
	case errors.Is(err, errNoServerPath):
		return uiview.NewUnavailable[uiview.ServerChannelsData](
			"尚未配置服务端目录；请先在「设置」中指定 March7thHoney 服务端目录")
	case errors.Is(err, errServerDirGone):
		return uiview.NewUnavailable[uiview.ServerChannelsData](
			"配置指向的服务端目录不存在（" + filepath.Clean(cfg.ServerPath) +
				"）；请在「设置」中重新指定服务端目录")
	case errors.Is(err, errServerNotReady):
		return uiview.NewUnavailable[uiview.ServerChannelsData](
			"服务端目录不可用: " + err.Error() + "；请在「设置」中重新指定服务端目录")
	case hsr.IsHotfixMissing(err):
		return uiview.NewUnavailable[uiview.ServerChannelsData](
			"服务端还没有生成 Config/Hotfix.json（从未启动过？）；先单独启动一次服务端，" +
				"让它写出通道声明后再回来查看")
	case hsr.IsHotfixCorrupt(err):
		return uiview.NewError[uiview.ServerChannelsData](
			"服务端通道声明无法解析: " + err.Error() + "；让服务端重新生成 Hotfix.json，或检查文件是否被改坏")
	default:
		return uiview.NewError[uiview.ServerChannelsData](
			"读取服务端通道信息失败: " + err.Error())
	}
}

// clientChannel 读取客户端版本，并翻译成通道归属。
//
// 版本来源与 Snapshot 完全一致：config.ini 的 game_version，按
// 「文件 mtime + 大小」缓存（见 Launcher.cached）。不新写一套读取逻辑。
//
// 注意真机事实：官方 config.ini 里只有 game_version=4.7.0 这种裸版本号
// 与 channel=1（发行渠道，不是 BETA/PROD），**没有** CNPROD 之类的通道标记。
// 因此正常情况下的结论就是 Unknown——这不是缺陷，是上游把通道判定交给了
// 客户端连上服务端后上报的版本串，而启动器看不到那一步。
func (l *Launcher) clientChannel(cfg config.Config) uiview.Field[uiview.ClientChannelView] {
	if strings.TrimSpace(cfg.GamePath) == "" {
		return uiview.NewUnavailable[uiview.ClientChannelView](
			"尚未配置客户端目录；请先在「设置」中指定星穹铁道游戏目录")
	}
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return uiview.NewUnavailable[uiview.ClientChannelView](
			"客户端目录无效: " + err.Error() + "；请在「设置」中重新指定游戏目录")
	}

	ini := filepath.Join(cfg.GamePath, "config.ini")
	raw := l.cached(ini, func() string {
		v, _ := hsr.ClientVersion(cfg.GamePath)
		return v
	})
	if raw == "" {
		return uiview.NewUnknown[uiview.ClientChannelView](
			"读不到客户端版本（config.ini 里应有 game_version）；没有版本号就没法判断它落在哪条通道")
	}

	ck, err := hsr.ParseClientChannel(raw)
	view := uiview.ClientChannelView{
		Region:   ck.Region,
		Channel:  ck.Channel,
		Platform: ck.Platform,
		Version:  ck.Version,
	}
	if err != nil {
		return uiview.Field[uiview.ClientChannelView]{
			State: uiview.Unknown,
			Value: view,
			Message: fmt.Sprintf(
				"客户端版本 %q 里没有区服/通道标记；通道由客户端连上服务端后上报的版本串决定，"+
					"启动器看不到那一步，因此只能按「未判定」处理", raw),
		}
	}
	return uiview.NewOK(view)
}
