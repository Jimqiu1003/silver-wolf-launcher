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
	Server          string `json:"server"`
	Line            string `json:"line"`
	Version         string `json:"version"`
	Client          string `json:"client"`
	Dir             string `json:"dir"`
	Phase           string `json:"phase"`
	Message         string `json:"message"`
	ServerIssue     string `json:"serverIssue"`
	ClientIssue     string `json:"clientIssue"`
	ModIssue        string `json:"modIssue"`
	Importer        string `json:"importer"`
	Ports           []Port `json:"ports"`
	GamePID         int    `json:"gamePID"`
	LocalConnection bool   `json:"localConnection"`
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
	raw, _, e := xxmi.ReadConfig(cfg.ConfigPath)
	if e != nil {
		return nil, e
	}
	imp := raw.Importers[l.Importer].Importer
	entry := filepath.Join(l.Client, l.Entry)
	custom := strings.TrimSpace(imp.Custom)
	if imp.Launch != "CUSTOM" || (!strings.EqualFold(custom, entry) && !strings.EqualFold(custom, `"`+entry+`"`)) {
		return nil, errors.New("须在 XXMI 将自定义启动指向当前私服入口，避免误启官服")
	}
	exe := filepath.Join(l.XXMI, "Resources", "Bin", "XXMI Launcher.exe")
	if !isFile(exe) {
		return nil, errors.New("未找到 XXMI Launcher.exe")
	}
	cmd := exec.Command(exe, "--nogui", "--xxmi", l.Importer)
	cmd.Dir = filepath.Dir(exe)
	return cmd, nil
}
func (l Layout) Status() (Status, error) {
	r, e := l.readRun()
	if e != nil {
		return Status{}, e
	}
	s := Status{Server: l.Server, Line: l.Line, Version: l.Version(), Client: l.Client, Dir: l.ServerPath, Importer: l.Importer, Phase: r.Phase, Message: r.Message}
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
			if p.Protocol == "TCP" {
				tcp = append(tcp, uint16(p.Port))
			}
		}
		s.LocalConnection = win.ConnectedToLoopback(s.GamePID, tcp)
	}
	return s, nil
}
func (l Layout) Action(ctx context.Context, op string) (string, error) {
	switch op {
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
		if e = l.CheckClient(l.Version()); e != nil {
			return "", e
		}
		if pid, err := l.gamePID(); err != nil || pid > 0 {
			return "", errors.New("已有游戏进程，请先退出")
		}
		exe := filepath.Join(l.Client, l.Entry)
		cmd := exec.Command(exe, "-krqlv=uhd")
		cmd.Dir = filepath.Dir(exe)
		if op == "mods" {
			cmd, e = l.modCommand()
			if e != nil {
				return "", e
			}
		}
		if e = l.Start(ctx); e != nil {
			return "", e
		}
		r, e := l.readRun()
		if e != nil || r.Phase != "ready" || l.requested(r) {
			return "", errors.New("服务端状态已变化")
		}
		if _, ready, e := l.ports(r); e != nil || !ready {
			return "", errors.New("端口身份核对失败")
		}
		cmd.Env = localEnv(os.Environ())
		if e = cmd.Start(); errors.Is(e, windows.ERROR_ELEVATION_REQUIRED) && op == "launch" {
			ptr := func(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
			e = windows.ShellExecute(0, ptr("runas"), ptr(exe), ptr("-krqlv=uhd"), ptr(cmd.Dir), windows.SW_SHOWNORMAL)
		} else if e == nil {
			go cmd.Wait()
		}
		if e != nil {
			return "", e
		}
		for range 60 {
			if pid, _ := l.gamePID(); pid > 0 {
				return "已检测到客户端，等待游戏内确认连接", nil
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
