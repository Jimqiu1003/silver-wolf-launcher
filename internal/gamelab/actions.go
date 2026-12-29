package gamelab

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/xxmi"
	"strings"
	"syscall"
	"time"
)

type Status struct {
	ReferenceVersion string    `json:"referenceVersion,omitempty"`
	Channel          string    `json:"channel"`
	Editions         []Edition `json:"editions"`
	ServerVersion    string    `json:"serverVersion"`
	CanImport        bool      `json:"canImport"`
	CanUpdate        bool      `json:"canUpdate"`
	LaunchIssue      string    `json:"launchIssue"`
	Server           string    `json:"server"`
	Line             string    `json:"line"`
	Version          string    `json:"version"`
	Client           string    `json:"client"`
	Dir              string    `json:"dir"`
	Phase            string    `json:"phase"`
	Message          string    `json:"message"`
	ServerIssue      string    `json:"serverIssue"`
	ClientIssue      string    `json:"clientIssue"`
	ModIssue         string    `json:"modIssue"`
	Importer         string    `json:"importer"`
	Ports            []Port    `json:"ports"`
	GamePID          int       `json:"gamePID"`
	LocalConnection  bool      `json:"localConnection"`
}

func (l Layout) gamePID() (int, error) {
	ps, e := proc.FindByName(filepath.Base(l.ClientExe))
	if e != nil {
		return 0, e
	}
	if len(ps) == 0 {
		return 0, nil
	}
	if len(ps) == 1 {
		p, e := proc.ImagePath(ps[0].Pid)
		if e == nil && sameFile(p, filepath.Join(l.Client, l.ClientExe)) {
			return ps[0].Pid, nil
		}
	}
	return 0, errors.New("发现其他客户端或无法确认游戏身份，请先正常退出")
}

// An official client can run concurrently with a server-only session. Never
// close it. Only rule it out when the image or the creation times prove it
// cannot be a process started from this private installation.
func (l Layout) privateGameMayRun() bool {
	target := filepath.Join(l.Client, l.ClientExe)
	processes, e := proc.FindByName(filepath.Base(target))
	if e != nil {
		return true
	}
	for _, p := range processes {
		if path, err := proc.ImagePath(p.Pid); err == nil {
			if sameFile(path, target) {
				return true
			}
			if isFile(path) && isFile(target) {
				continue
			}
		}
		st, err := os.Stat(target)
		if err != nil {
			return true
		}
		info, ok := st.Sys().(*syscall.Win32FileAttributeData)
		id, e := identify(p.Pid)
		if !ok || e != nil || id.Born >= info.CreationTime.Nanoseconds() {
			return true
		}
	}
	return false
}
func (l Layout) ImporterConfig() (xxmi.Resolved, error) {
	return xxmi.Resolve(filepath.Join(l.XXMI, "XXMI Launcher Config.json"), l.Importer)
}

// An unplugged game disk does not make the separate, local Mods directory
// unavailable. A textual match is only for browsing the same configured
// library. Launch still requires the actual client, version and file identity.
func matchesLibraryPath(a, b string) bool {
	return (filepath.IsAbs(a) && filepath.IsAbs(b) && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))) || sameFile(a, b)
}

// A game can have two clients but only one active XXMI preset. Keep the
// mod list and rename operations bound to the same client as the launch.
func (l Layout) ModDirectory() (string, error) {
	if e := l.current(); e != nil {
		return "", e
	}
	cfg, e := l.ImporterConfig()
	if e != nil {
		return "", fmt.Errorf("请先在 XXMI 安装并配置 %s", l.Importer)
	}
	if !matchesLibraryPath(cfg.GameFolder, l.Client) {
		return "", fmt.Errorf("%s 当前绑定了其他客户端。请先核对当前版本和 XXMI 目录", l.Importer)
	}
	if l.Key == Genshin || l.Key == ZZZ {
		if (l.Key == Genshin && cfg.Profile.Game != "GENSHIN_IMPACT") || (l.Key == ZZZ && cfg.Profile.Game != "ZENLESS_ZONE_ZERO") {
			return "", errors.New("XXMI 预设与所选游戏不一致")
		}
	}
	return cfg.ModsDir, nil
}
func (l Layout) modCommand() (*exec.Cmd, error) {
	cfg, e := l.ImporterConfig()
	if e != nil {
		return nil, fmt.Errorf("请先在 XXMI 安装 %s 并选择独立客户端", l.Importer)
	}
	if !isFile(filepath.Join(cfg.ImporterRoot, "d3d11.dll")) || !isFile(filepath.Join(cfg.ImporterRoot, "d3dx.ini")) {
		return nil, errors.New("请在 XXMI 中完成组件安装")
	}
	if cfg.GameFolder == "" {
		return nil, fmt.Errorf("%s 已安装，尚未指定游戏目录", l.Importer)
	}
	if !sameFile(cfg.GameFolder, l.Client) {
		return nil, fmt.Errorf("%s 绑定了其他游戏目录，请核对独立客户端路径", l.Importer)
	}
	if e = l.checkProfile(cfg); e != nil {
		return nil, e
	}
	exe := filepath.Join(l.XXMI, "Resources", "Bin", "XXMI Launcher.exe")
	if !isFile(exe) {
		return nil, errors.New("未找到 XXMI Launcher.exe")
	}
	cmd := exec.Command(exe, "--nogui", "--xxmi", l.Importer)
	cmd.Dir = filepath.Dir(exe)
	return cmd, nil
}

// Check both before a cold start and again at handoff. The user can edit
// XXMI, unplug a drive or start another copy while the server is loading.
func (l Layout) clientCommand(withMods bool) (*exec.Cmd, error) {
	if err := l.current(); err != nil {
		return nil, err
	}
	if err := l.CheckClient(l.Version()); err != nil {
		return nil, err
	}
	if pid, err := l.gamePID(); err != nil || pid > 0 {
		return nil, errors.New("已检测到其他游戏进程，请先退出")
	}
	if withMods {
		return l.modCommand()
	}
	return l.plainCommand()
}

func (l Layout) prepareLaunch(ctx context.Context, withMods bool) (*exec.Cmd, error) {
	if _, err := l.clientCommand(withMods); err != nil {
		return nil, err
	}
	if err := l.Start(ctx); err != nil {
		return nil, err
	}
	cmd, err := l.clientCommand(withMods)
	if err != nil {
		return nil, err
	}
	r, err := l.readRun()
	if err != nil || r.Phase != "ready" || l.requested(r) {
		return nil, errors.New("服务端状态已变化")
	}
	if _, ok, err := l.ports(r); err != nil || !ok {
		return nil, errors.New("端口身份核对失败")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	cmd.Env = localEnv(os.Environ())
	if withMods && l.Key != WuWa {
		cmd.Env = append(cmd.Env, "SILVER_WOLF_READY="+l.Key+"-"+l.Channel)
	}
	return cmd, nil
}
func (l Layout) Status() (Status, error) {
	r, e := l.readRun()
	if e != nil {
		return Status{}, e
	}
	s := Status{Server: l.Server, Line: l.Line, Version: l.Version(), Client: l.Client, Dir: l.ServerPath, Importer: l.Importer, Phase: r.Phase, Message: r.Message}
	s.Channel, s.Editions, s.ServerVersion = l.Channel, l.channels(), l.serverVersion()
	s.CanUpdate = l.Channel == "live" || l.Key == WuWa
	s.CanImport = l.Key == Genshin && s.ServerVersion != "" && !isDir(l.mongoData()) && isFile(filepath.Join(l.Work, "mongodb-data", "WiredTiger"))
	if _, e := l.plainCommand(); e != nil {
		s.LaunchIssue = e.Error()
	}
	ports, ok, e := l.ports(r)
	s.Ports = ports
	if e != nil {
		s.ServerIssue = e.Error()
	} else if r.Phase == "ready" && !ok {
		s.ServerIssue = "监听地址或进程已变化"
	} else if _, e = l.plan(); e != nil {
		s.ServerIssue = e.Error()
	}
	if e = l.CheckClient(s.Version); e != nil {
		s.ClientIssue = e.Error()
		s.ReferenceVersion = l.referenceVersion()
	}
	if _, e = l.modCommand(); e != nil {
		s.ModIssue = e.Error()
	}
	if s.GamePID, e = l.gamePID(); e != nil {
		s.ClientIssue = strings.TrimSpace(s.ClientIssue + " " + e.Error())
	}
	if ok && s.GamePID > 0 {
		var tcp []uint16
		for _, p := range ports {
			if p.Protocol == "TCP" && p.Port != mongoPort {
				tcp = append(tcp, uint16(p.Port))
			}
		}
		s.LocalConnection = win.ConnectedToLoopback(s.GamePID, tcp)
	}
	return s, nil
}
func (l Layout) Action(ctx context.Context, op string) (string, error) {
	return l.action(ctx, op, 60)
}

// Only the client wait is configurable. This does not shorten the server's
// own readiness timeout or edit the XXMI process timeout.
func (l Layout) Launch(ctx context.Context, withMods bool, seconds int) (string, error) {
	if seconds < 10 || seconds > 180 {
		return "", errors.New("客户端启动等待须在 10 到 180 秒之间")
	}
	op := "launch"
	if withMods {
		op = "mods"
	}
	return l.action(ctx, op, seconds)
}

func (l Layout) action(ctx context.Context, op string, seconds int) (string, error) {
	if e := l.current(); e != nil {
		return "", e
	}
	switch op {
	case "select-local", "select-live", "select-global":
		return l.selectChannel(strings.TrimPrefix(op, "select-"))
	case "import":
		return "已导入独立存档副本，原存档未修改", l.ImportSave()
	case "check", "update":
		return l.update(ctx, op == "update")
	case "start":
		return "本机服务端已就绪", l.Start(ctx)
	case "stop":
		return "服务端已退出", l.Stop(ctx)
	case "close":
		pid, e := l.gamePID()
		if e != nil || pid == 0 {
			return "", errors.New("无法确认当前私服游戏进程")
		}
		_, e = win.CloseMainWindow(uint32(pid))
		return "已请求游戏正常退出", e
	case "launch", "mods":
		release, e := exclusive(filepath.Join(l.Data, "launch.lock"))
		if e != nil {
			return "", e
		}
		defer release()
		cmd, e := l.prepareLaunch(ctx, op == "mods")
		if e != nil {
			return "", e
		}
		if e = cmd.Start(); errors.Is(e, windows.ERROR_ELEVATION_REQUIRED) && op == "launch" && l.Key == WuWa {
			ptr := func(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
			e = windows.ShellExecute(0, ptr("runas"), ptr(cmd.Path), ptr(l.wuwaQuality()), ptr(cmd.Dir), windows.SW_SHOWNORMAL)
		} else if errors.Is(e, windows.ERROR_ELEVATION_REQUIRED) {
			return "", errors.New("此入口要求管理员权限，请在本机确认受信任的启动预设")
		} else if e == nil {
			go cmd.Wait()
		}
		if e != nil {
			return "", e
		}
		for i := 0; i <= seconds; i++ {
			if pid, err := l.gamePID(); err != nil {
				return "", err
			} else if pid > 0 {
				return "已检测到客户端，等待游戏内确认连接", nil
			}
			if i == seconds {
				break
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Second):
			}
		}
		return "", errors.New("未确认客户端启动，服务端仍可查看日志")
	case "logs":
		return l.Logs(160)
	case "folder", "client-folder":
		path, label := l.ServerPath, "服务端"
		if op == "client-folder" {
			path, label = l.Client, "游戏"
		}
		if !isDir(path) {
			return "", os.ErrNotExist
		}
		return "已打开" + label + "目录", exec.Command("explorer.exe", path).Start()
	}
	return "", errors.New("未知操作")
}
