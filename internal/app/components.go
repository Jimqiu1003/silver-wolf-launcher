package app

import (
	"fmt"
	"os"
	"path/filepath"

	"silver-wolf-launcher/internal/components"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/session"
	"silver-wolf-launcher/internal/srmi"
	patchproxy "silver-wolf-launcher/internal/upstream/cyrene/patchproxy"
	"silver-wolf-launcher/internal/version"
)

// ComponentRow 是组件页的一行。
//
// LocalVersion 与 Status 分开：版本号可能拿得到但状态不正常（证书不受信任），
// 也可能状态正常但版本未知（外部程序没有版本资源）。
type ComponentRow struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Source       string `json:"source"`
	Check        string `json:"check"`
	LocalVersion string `json:"localVersion"`
	LocalPath    string `json:"localPath"`
	Status       string `json:"status"` // ok / update / unknown / warning / missing
	Message      string `json:"message"`
	Note         string `json:"note"`

	// 上游信息只在「检查组件更新」之后才有值；快照本身不发网络请求。
	LatestVersion string `json:"latestVersion"`
	LatestURL     string `json:"latestUrl"`
}

// resolveComponents 把登记表变成界面能直接渲染的行。
//
// 只读：不发起网络请求、不写文件。上游最新版本的比对属于 0.8.0 的第二步。
func (l *Launcher) resolveComponents(cfg config.Config) []ComponentRow {
	m, err := components.Default()
	if err != nil {
		return []ComponentRow{{
			ID: "manifest", Name: "组件登记表", Status: "warning",
			Message: err.Error(),
		}}
	}

	rows := make([]ComponentRow, 0, len(m.Components))
	for _, c := range m.Components {
		row := ComponentRow{
			ID: c.ID, Name: c.Name, Kind: string(c.Kind),
			Source: c.Source, Check: string(c.Check), Note: c.Note,
		}
		switch c.ID {
		case "launcher":
			row.LocalVersion = version.Version
			row.Status = "ok"
		case "ca":
			row.LocalPath = cfg.CAPath
			if st, diagErr := patchproxy.DiagnoseCA(cfg.CAPath); diagErr != nil {
				row.Status = "missing"
				row.Message = diagErr.Error()
			} else {
				// 指纹太长，界面上只展示前 8 位
				tp := st.Thumbprint
				if len(tp) > 8 {
					tp = tp[:8]
				}
				row.LocalVersion = fmt.Sprintf("%s…（到期 %s）", tp, st.NotAfter)
				if st.TrustedUser {
					row.Status = "ok"
				} else {
					row.Status = "warning"
					row.Message = "未被当前用户信任，MITM 会失败"
				}
			}
		case "cyrenehook":
			row.LocalPath = cfg.HookDLL
			row.LocalVersion = l.cached(cfg.HookDLL, func() string { return win.FileProductVersion(cfg.HookDLL) })
			row.Status, row.Message = fileStatus(cfg.HookDLL, row.LocalVersion)
		case "srmi":
			row.LocalPath = cfg.SRMIDir
			if pkg, pkgErr := srmi.Locate(cfg.SRMIDir); pkgErr == nil {
				dll := pkg.DLLPath()
				row.LocalPath = dll
				row.LocalVersion = l.cached(dll, func() string { return win.FileProductVersion(dll) })
				row.Status, row.Message = fileStatus(dll, row.LocalVersion)
			} else {
				row.Status = "missing"
				row.Message = pkgErr.Error()
			}
		case "server":
			// 与「运行中的服务端」一节保持一致：实际在跑的那个才是事实。
			// LocalVersion 用声明支持的游戏版本（4.7.0），不是服务端软件版本
			// （1.0.0+构建哈希）：前者才能和上游 prod 发布版本比较。
			dir := cfg.ServerPath
			if pid, exe, running := session.RunningServer(); running && exe != "" {
				row.LocalPath = exe
				dir = filepath.Dir(exe)
				if v := installedServerVersion(dir); v != "" {
					row.LocalVersion = v
				} else {
					row.LocalVersion = l.cached(exe, func() string {
						return hsr.Server{Dir: dir}.ProductVersion()
					})
				}
				row.Status = "ok"
				row.Message = fmt.Sprintf("正在运行（PID %d）", pid)
			} else {
				row.LocalPath = cfg.ServerPath
				if v := installedServerVersion(dir); v != "" {
					row.LocalVersion = v
				} else {
					row.LocalVersion = l.cached(filepath.Join(cfg.ServerPath, "March7thHoney.exe"), func() string {
						return hsr.Server{Dir: cfg.ServerPath}.ProductVersion()
					})
				}
				row.Status, row.Message = fileStatus(filepath.Join(cfg.ServerPath, "March7thHoney.exe"), row.LocalVersion)
			}
		default:
			row.Status = "missing"
			row.Message = "登记表里新增了本程序不认识的组件"
		}
		rows = append(rows, row)
	}

	// 合并上一次「检查组件更新」的结果（只读缓存，不发请求）
	repoByID, _, _ := componentRepos()
	applyComponentLatest(rows, repoByID, l.updateChecker().ReadComponentCache())
	return rows
}

// fileStatus 把「文件在不在 + 有没有版本」翻译成状态。
func fileStatus(path, ver string) (string, string) {
	if _, err := os.Stat(path); err != nil {
		return "missing", "文件不存在：" + path
	}
	if ver == "" {
		return "warning", "文件存在但读不到版本号"
	}
	return "ok", ""
}
