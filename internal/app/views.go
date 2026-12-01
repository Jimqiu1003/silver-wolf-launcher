package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"silver-wolf-launcher/internal/adapters"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/packages"
	"silver-wolf-launcher/internal/uiview"
	"silver-wolf-launcher/internal/xxmi"
)

// 界面只读视图（U6 / 0.9.5 的契约层）。
//
// 这三个方法刻意返回 uiview 的结构而不是 app.State：
//   - State 是"启动器自己的状态"，形状随实现变化
//   - 视图是"界面要的答案"，每个值都带状态与原因
//
// 决策依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §7

// gamesTimeout 限制启动器探测安装的时长。
//
// 探测会读取文件版本、比对目录，遇到网络盘时可能很慢；
// 界面不能因此卡住，超时后按"探测失败"呈现而不是空列表。
const gamesTimeout = 5 * time.Second

// Games 返回已注册游戏与其安装情况。
func (l *Launcher) Games() uiview.GamesView {
	reg, err := adapters.Default()
	if err != nil {
		return uiview.GamesView{Field: uiview.NewError[[]uiview.GameEntry](
			"构造游戏注册表失败: " + err.Error())}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gamesTimeout)
	defer cancel()
	return uiview.BuildGames(ctx, reg, nil)
}

// Mods 返回当前 MOD 列表与冲突。
//
// MOD 目录来自 XXMI 配置（ADR-012：配置是唯一权威）。
// 解析失败时**明确返回原因**，不返回空列表——
// 空列表会让用户以为"没有装 MOD"，而真相是"路径没找对"。
func (l *Launcher) Mods() uiview.ModsView {
	dir, err := l.modsDir()
	if err != nil {
		return uiview.ModsView{Field: uiview.NewUnavailable[uiview.ModsData](
			modsDirReason(err))}
	}
	return uiview.BuildMods(dir)
}

// modsDir 解析出 MOD 目录。
//
// 查找顺序：
//  1. 配置里的 SRMIDir 的父目录下的 XXMI 配置（最常见布局）
//  2. 直接作为 importer 根目录（当 SRMIDir 本身就是 importer 根时）
//
// 不写死任何本机路径。
func (l *Launcher) modsDir() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}

	srmiDir := strings.TrimSpace(cfg.SRMIDir)
	if srmiDir == "" {
		return "", errNoSRMI
	}

	candidate := filepath.Join(filepath.Dir(filepath.Clean(srmiDir)), "XXMI Launcher Config.json")
	if _, statErr := filepath.Abs(candidate); statErr != nil {
		return "", statErr
	}

	if found, _ := xxmi.FindConfig([]string{candidate}); found != "" {
		res, rerr := xxmi.Resolve(found, "SRMI")
		if rerr != nil {
			return "", rerr
		}
		return res.ModsDir, nil
	}

	// 没有 XXMI 配置：退回"SRMIDir 就是 importer 根"，Mods 在其下。
	// 这仍然是派生而不是另存一份路径。
	return filepath.Join(filepath.Clean(srmiDir), "Mods"), nil
}

var errNoSRMI = errors.New("未配置 SRMI 目录")

// Packages 返回组件与包的三态视图。
//
// 数据来源是快照里的 ComponentRow（本地版本 + 上次检查到的上游版本），
// 判定逻辑委托给 packages.Evaluate —— 界面不能自己算版本。
//
// **已知缺口**：`skipped` 目前恒为空。跳过记录存在数据库里，
// 而应用层尚未打开数据库（U2 的迁移入口只在 CLI 用）。因此
// "已跳过某版本"在界面上暂时表现为"可更新"。
// 这不是静默降级：评估结果本身仍是正确的，
// 只是少了一个用户偏好。接上数据库后由 U5 补齐。
func (l *Launcher) Packages() uiview.PackagesView {
	cfg, err := config.Load()
	if err != nil {
		return uiview.PackagesView{Field: uiview.NewError[[]uiview.PackageView](
			"读取配置失败: " + err.Error())}
	}

	rows := l.resolveComponents(cfg)
	if len(rows) == 0 {
		return uiview.PackagesView{Field: uiview.NewUnavailable[[]uiview.PackageView](
			"没有识别到任何组件；请先在「设置」中指定 XXMI / SRMI 位置")}
	}

	inputs := make([]uiview.PackageInput, 0, len(rows))
	for _, r := range rows {
		inputs = append(inputs, uiview.PackageInput{
			Key:  r.ID,
			Name: r.Name,
			State: packages.State{
				Latest:   r.LatestVersion,
				Deployed: r.LocalVersion,
				Skipped:  "",
			},
		})
	}
	return uiview.BuildPackages(inputs)
}

// modsDirReason 把内部错误翻译成用户可以行动的一句话。
//
// 三类失败必须区分（ADR-012 规则 7）：未安装 / 配置损坏 / 目录无效。
func modsDirReason(err error) string {
	switch {
	case errors.Is(err, errNoSRMI):
		return "尚未配置 SRMI 目录；请在「设置」中指定 XXMI / SRMI 的位置"
	case xxmi.IsMissingConfig(err):
		return "未找到 XXMI Launcher 配置；请先安装 XXMI，或确认 SRMI 目录指向正确"
	case xxmi.IsCorruptConfig(err):
		return "XXMI Launcher 配置无法解析；请在 XXMI 中重新保存配置后重试"
	case xxmi.IsPathInvalid(err):
		return "XXMI 配置指向的 importer 目录不存在；请在 XXMI 中重新指定"
	default:
		return "读取 MOD 目录失败: " + err.Error()
	}
}
