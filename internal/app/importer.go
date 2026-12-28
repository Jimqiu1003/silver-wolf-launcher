package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/gamelab"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/xxmi"
)

// Explicit allowlist. Never return raw launch commands, environment variables,
// tokens or other XXMI settings to the WebView.
type ImporterInfo struct {
	Display    *xxmi.DisplayOptions `json:"display,omitempty"`
	CanManage  bool                 `json:"canManage"`
	Name       string               `json:"name"`
	Version    string               `json:"version"`
	Launch     string               `json:"launch"`
	Timeout    int                  `json:"timeout"`
	Client     string               `json:"client"`
	GameFolder string               `json:"gameFolder"`
	Root       string               `json:"root"`
	Mods       string               `json:"mods"`
	Matched    bool                 `json:"matched"`
	Suggested  bool                 `json:"suggested"`
	Pre        bool                 `json:"pre"`
	Post       bool                 `json:"post"`
	Elevated   bool                 `json:"elevated"`
	Issue      string               `json:"issue"`
}

func sameDirectory(a, b string) bool {
	if !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	x, e := os.Stat(a)
	if e != nil || !x.IsDir() {
		return false
	}
	y, e := os.Stat(b)
	return e == nil && os.SameFile(x, y)
}

func starRailImporter(cfg config.Config) (xxmi.Resolved, error) {
	path := xxmiConfigPath(cfg)
	if path == "" {
		if strings.TrimSpace(cfg.SRMIDir) != "" {
			return xxmi.Resolved{}, xxmi.ErrConfigMissing
		}
		_, root, err := gamelab.Roots()
		if err != nil {
			return xxmi.Resolved{}, err
		}
		path = filepath.Join(root, "XXMI Launcher Config.json")
	}
	return xxmi.Resolve(path, "SRMI")
}

func (l *Launcher) ImporterInfo(id string) (ImporterInfo, error) {
	out := ImporterInfo{Elevated: win.IsElevated()}
	var cfg xxmi.Resolved
	var e error
	clientExe := "StarRail.exe"
	if id == hsradapter.GameID {
		s, err := config.Load()
		if err != nil {
			return out, err
		}
		out.Name, out.Client = "SRMI", s.GamePath
		cfg, e = starRailImporter(s)
		out.Suggested = s.SRMIDir == ""
		if e == nil && cfg.Profile.Game != "HONKAI_STAR_RAIL" {
			out.Issue = "SRMI 的预设游戏不匹配"
		}
	} else {
		g, err := labGame(id)
		if err != nil {
			return out, err
		}
		out.Client, out.Name = g.Client, g.Importer
		clientExe = g.ClientExe
		cfg, e = g.ImporterConfig()
		if e == nil {
			if _, err := g.ModDirectory(); err != nil {
				out.Issue = err.Error()
			}
		}
	}
	if e != nil {
		out.Issue = modsDirReason(e)
		return out, nil
	}
	out.Matched = sameDirectory(out.Client, cfg.GameFolder)
	out.GameFolder, out.Root, out.Mods = cfg.GameFolder, cfg.ImporterRoot, cfg.ModsDir
	_, err := l.modLibrary(id)
	out.CanManage = err == nil
	samePath := filepath.IsAbs(out.Client) && strings.EqualFold(filepath.Clean(out.Client), filepath.Clean(cfg.GameFolder))
	if !out.Matched && !samePath {
		out.Issue = "客户端路径不一致或不可访问，请核对游戏版本与 XXMI 目录"
	} else if st, statErr := os.Stat(filepath.Join(out.Client, clientExe)); statErr != nil || !st.Mode().IsRegular() {
		out.Issue = "客户端文件不可访问，请检查磁盘或目录联接"
		if out.CanManage {
			out.Issue += "。仍可管理本地 MOD"
		}
	} else if !out.Matched {
		out.Issue = "未能确认客户端目录，请检查路径"
	}
	if cfg.ModsMissing && out.Issue == "" {
		out.Issue = "尚未找到 Mods 目录"
	}
	out.Timeout = cfg.Profile.ProcessTimeout
	out.Display = cfg.Display
	out.Pre, out.Post = cfg.Profile.PreEnabled, cfg.Profile.PostEnabled
	switch cfg.Profile.Launch {
	case "DIRECT", "CUSTOM", "DEFAULT":
		out.Launch = cfg.Profile.Launch
	default:
		out.Launch = "OTHER"
	}
	out.Version = cfg.Version
	return out, nil
}

func (l *Launcher) OpenModFolder(id string) error {
	lib, err := l.modLibrary(id)
	if err != nil {
		return err
	}
	st, err := os.Stat(lib.Dir)
	if err != nil || !st.IsDir() || !filepath.IsAbs(lib.Dir) || len(filepath.VolumeName(lib.Dir)) != 2 {
		return errors.New("本地 MOD 目录不可用")
	}
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(dir, "explorer.exe"), lib.Dir)
	if err = cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
