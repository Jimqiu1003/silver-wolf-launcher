package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"silver-wolf-launcher/internal/adapters"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/gamelab"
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
	games := uiview.BuildGames(ctx, reg, nil)
	for i := range games.Value {
		entry := &games.Value[i]
		if ctx.Err() != nil || len(entry.Installs.Value) > 0 || entry.Installs.State != "unavailable" {
			continue
		}
		if _, err := gamelab.Lookup(entry.ID); err != nil {
			continue
		}
		if l, err := gamelab.Resolve(entry.ID); err == nil {
			entry.Incomplete, entry.ReferenceVersion = l.ClientAvailability()
		}
	}
	return games
}

// Mods 返回当前 MOD 列表与冲突。
//
// MOD 目录来自 XXMI 配置（ADR-012：配置是唯一权威）。
// 解析失败时**明确返回原因**，不返回空列表——
// 空列表会让用户以为"没有装 MOD"，而真相是"路径没找对"。
func (l *Launcher) Mods() uiview.ModsView {
	return l.libraryView("hsr")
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

	return profileModsDir(cfg)
}

func profileModsDir(cfg config.Config) (string, error) {
	srmiDir := strings.TrimSpace(cfg.SRMIDir)
	if srmiDir == "" {
		return "", errNoSRMI
	}

	if found := xxmiConfigPath(cfg); found != "" {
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
// 数据来源与判定分工：
//   - 本地/上游版本与「已跳过版本」都来自 XXMI 配置的 Packages 段
//     （latest_version / skipped_version / deployed_version）；
//   - 判定委托给 packages.Evaluate —— 界面与这里都不自己算版本。
//
// 为什么三个版本值要么全取 XXMI、要么全取本程序的：跳过判决是
// 「skipped == latest」的相等比较，两个值来自不同源（一边是 XXMI 的包版本，
// 一边是 GitHub release tag / DLL 版本号）时永远不相等，
// 于是「已跳过」会被判决成「可更新」——那正是这一处此前恒空的后果。
//
// 没有 XXMI 对应包的组件（ca / cyrenehook / server）退回本程序的
// 上游最新 + 本地版本，skipped 留空：它们本来就没有「跳过某版」这个概念，
// 不编一个出来。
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

	pkgs := l.xxmiPackages(cfg)
	inputs := make([]uiview.PackageInput, 0, len(rows))
	for _, r := range rows {
		state := packages.State{
			Latest:   r.LatestVersion,
			Deployed: r.LocalVersion,
			Skipped:  "",
		}
		// XXMI 里确实有这个包、且它自己记着版本值 → 三个值一起用它。
		if key, ok := xxmiPackageKey[r.ID]; ok {
			if p, found := pkgs[key]; found && (p.Latest != "" || p.Deployed != "" || p.Skipped != "") {
				state = packages.State{Latest: p.Latest, Deployed: p.Deployed, Skipped: p.Skipped}
			}
		}
		inputs = append(inputs, uiview.PackageInput{Key: r.ID, Name: r.Name, State: state})
	}
	return uiview.BuildPackages(inputs)
}

// xxmiPackageKey 把组件 ID 映射到 XXMI Packages 段里的包名。
//
// 只映射语义确实相同的：srmi ↔ SRMI 是同一个 3DMigoto importer 包。
// launcher **不**映射：XXMI 的 Launcher 包是 XXMI 启动器自己，不是本程序，
// 拿它的 skipped 去判本程序的版本只会产生假结论。
// ca（本地生成）、cyrenehook（随 Cyrene 分发）、server（March7thHoney）
// 在 XXMI 里没有对应包。
var xxmiPackageKey = map[string]string{"srmi": "SRMI"}

// xxmiPackages 读出 XXMI 配置里每个包的三个版本值。
//
// 读不到就返回空 map：没装 XXMI、配置损坏都只意味着「没有可用的跳过记录」，
// 界面此时仍要能显示本程序自己查到的版本结论（而不是整块报错）。
func (l *Launcher) xxmiPackages(cfg config.Config) map[string]xxmi.Package {
	path := xxmiConfigPath(cfg)
	if path == "" {
		return nil
	}
	pkgs, err := xxmi.Packages(path)
	if err != nil {
		return nil
	}
	return pkgs
}

// xxmiConfigPath 找 XXMI 配置文件。
//
// 只认一个位置：SRMIDir 的父目录下（XXMI 的常见布局就是
// <XXMI-Launcher>\SRMI\ 与 <XXMI-Launcher>\XXMI Launcher Config.json 并列）。
// 不写死任何本机路径，也不用缓存——派生而不是另存一份。
func xxmiConfigPath(cfg config.Config) string {
	srmiDir := strings.TrimSpace(cfg.SRMIDir)
	if srmiDir == "" {
		return ""
	}
	candidate := filepath.Join(filepath.Dir(filepath.Clean(srmiDir)), "XXMI Launcher Config.json")
	found, _ := xxmi.FindConfig([]string{candidate})
	return found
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
