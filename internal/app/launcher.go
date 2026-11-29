// Package app 是桌面 UI 的后端服务层。
//
// 它只做两件事：把现有 internal 包的能力汇总成一份可渲染的快照，
// 以及在用户点击时转成一次具体动作。所有真实逻辑仍在各自包里。
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/srmi"
)

// Launcher 是绑定给前端的服务对象。
//
// 前端通过 Call.ByName("main.Launcher.<方法>") 调用，方法签名必须可 JSON 序列化。
// 约束：不要在这里阻塞超过几百毫秒——Wails 的调用是同步的，卡住就是界面卡住。
type Launcher struct{}

// ---------------------------------------------------------------- 快照

// Component 是一个版本化组件的最小描述。
type Component struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Ready   bool   `json:"ready"`
	Note    string `json:"note"`
}

// ServerRow 是服务端列表里的一行。
type ServerRow struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Declared string `json:"declared"`
	HTTPPort int    `json:"httpPort"`
	GamePort int    `json:"gamePort"`
	Database string `json:"database"`
	Current  bool   `json:"current"`
}

// Chain 是私服链路各组件就绪情况。
type Chain struct {
	CAPath      string `json:"caPath"`
	HookDLL     string `json:"hookDLL"`
	SRMIDir     string `json:"srmiDir"`
	ModsEnabled bool   `json:"modsEnabled"`
	ModCount    int    `json:"modCount"`
	Ready       bool   `json:"ready"`
	Problem     string `json:"problem"`
}

// Ports 是端口占用情况。
type Ports struct {
	HTTPPort    int    `json:"httpPort"`
	GamePort    int    `json:"gamePort"`
	HTTPOpen    bool   `json:"httpOpen"`
	GameOpen    bool   `json:"gameOpen"`
	Mismatch    bool   `json:"mismatch"`
	MismatchMsg string `json:"mismatchMsg"`
}

// Net 是网络环境结论。
type Net struct {
	Notes        []string `json:"notes"`
	TunnelUp     bool     `json:"tunnelUp"`
	ProxyOn      bool     `json:"proxyOn"`
	ProxyAddr    string   `json:"proxyAddr"`
	LoopbackOnly bool     `json:"loopbackOnly"`
}

// Running 是运行态。
type Running struct {
	Game    bool `json:"game"`
	Server  bool `json:"server"`
	Session bool `json:"session"`
	GamePID int  `json:"gamePid"`
	SrvPID  int  `json:"srvPid"`
}

// State 是首页/各页共用的完整快照。
type State struct {
	Client     Component     `json:"client"`
	Server     Component     `json:"server"`
	Declared   string        `json:"declared"`
	Compatible bool          `json:"compatible"`
	CompatMsg  string        `json:"compatMsg"`
	Servers    []ServerRow   `json:"servers"`
	Chain      Chain         `json:"chain"`
	Ports      Ports         `json:"ports"`
	Net        Net           `json:"net"`
	Running    Running       `json:"running"`
	Config     config.Config `json:"config"`
}

// Snapshot 汇总当前状态。只读，不改任何东西。
func (l *Launcher) Snapshot() (State, error) {
	cfg, err := config.Load()
	if err != nil {
		return State{}, err
	}
	st := State{Config: cfg}

	// 客户端
	st.Client = Component{Path: cfg.GamePath}
	if config.ValidateGame(cfg.GamePath) == nil {
		st.Client.Version, _ = hsr.ClientVersion(cfg.GamePath)
		st.Client.Ready = st.Client.Version != ""
	}

	// 服务端
	srv := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
	st.Server = Component{Path: cfg.ServerPath}
	if config.ValidateServer(cfg.ServerPath) == nil {
		st.Server.Version = srv.ProductVersion()
		st.Declared = srv.DeclaredVersion()
		st.Server.Ready = true
		if rt, err := srv.Runtime(); err == nil {
			st.Ports.HTTPPort = rt.HTTPPort
			st.Ports.GamePort = rt.GamePort
			if e := rt.CheckPorts(cfg.HTTPPort, cfg.GamePort); e != nil {
				st.Ports.Mismatch = true
				st.Ports.MismatchMsg = e.Error()
			}
		}
	}
	if st.Ports.HTTPPort == 0 {
		st.Ports.HTTPPort = cfg.HTTPPort
	}
	if st.Ports.GamePort == 0 {
		st.Ports.GamePort = cfg.GamePort
	}

	// 兼容性
	if st.Client.Version != "" && st.Declared != "" {
		st.Compatible = hsr.Compatible(st.Client.Version, st.Declared)
		if st.Compatible {
			st.CompatMsg = hsr.Major(st.Client.Version) + " 线一致"
		} else {
			st.CompatMsg = fmt.Sprintf("客户端 %s vs 服务端 %s", hsr.Major(st.Client.Version), hsr.Major(st.Declared))
		}
	} else {
		st.CompatMsg = "缺版本信息"
	}

	// 服务端列表
	if sandbox := filepath.Dir(cfg.ServerPath); strings.TrimSpace(cfg.ServerPath) != "" {
		if list, err := hsr.FindServers(sandbox); err == nil {
			for _, s := range list {
				row := ServerRow{
					Name:     s.Name,
					Path:     filepath.Clean(s.Dir),
					Declared: s.DeclaredVersion(),
					Current:  filepath.Clean(s.Dir) == filepath.Clean(cfg.ServerPath),
				}
				if rt, err := s.Runtime(); err == nil {
					row.HTTPPort = rt.HTTPPort
					row.GamePort = rt.GamePort
					row.Database = rt.DatabaseType
				}
				st.Servers = append(st.Servers, row)
			}
		}
	}

	// 私服链路
	st.Chain = buildChain(cfg)

	// 端口占用
	st.Ports.HTTPOpen = hsr.TCPOpen(cfg.HTTPPort, 300*time.Millisecond)
	st.Ports.GameOpen = hsr.UDPListening(cfg.GamePort)

	// 网络
	r := netenv.Detect()
	st.Net = Net{
		Notes: r.Notes(), TunnelUp: r.TunnelUp(),
		ProxyOn: r.ProxyOn, ProxyAddr: r.ProxyAddr,
		LoopbackOnly: true,
	}

	// 进程
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		st.Running.Game = true
		st.Running.GamePID = g[0].Pid
	}
	if s, _ := proc.FindByName("March7thHoney"); len(s) > 0 {
		st.Running.Server = true
		st.Running.SrvPID = s[0].Pid
	}
	return st, nil
}

func buildChain(cfg config.Config) Chain {
	c := Chain{
		CAPath: cfg.CAPath, HookDLL: cfg.HookDLL,
		SRMIDir: cfg.SRMIDir, ModsEnabled: cfg.EnableMods,
	}
	if err := config.ValidateCA(cfg.CAPath); err != nil {
		c.Problem = err.Error()
		return c
	}
	if err := config.ValidateHookDLL(cfg.HookDLL); err != nil {
		c.Problem = err.Error()
		return c
	}
	if pkg, err := srmi.Locate(cfg.SRMIDir); err == nil {
		if mods, err := pkg.Mods(); err == nil {
			c.ModCount = len(mods)
		}
	} else if cfg.EnableMods {
		c.Problem = "SRMI 未就绪: " + err.Error()
		return c
	}
	c.Ready = true
	return c
}

// ---------------------------------------------------------------- 动作

// StartPrivate 启动一次私服会话。
//
// 不在本进程里跑：会话需要管理员权限，而提权意味着换一个进程。
// 这里只负责拉起自身带 --private 的子进程，子进程会按需自己再提权一次。
// 界面通过轮询 Snapshot 观察结果。
func (l *Launcher) StartPrivate() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return "", fmt.Errorf("客户端未就绪: %w", err)
	}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return "", fmt.Errorf("服务端未就绪: %w", err)
	}
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		return "", fmt.Errorf("StarRail.exe 已在运行（PID %d）", g[0].Pid)
	}

	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(self, "--private")
	cmd.Dir = filepath.Dir(self)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("拉起私服会话失败: %w", err)
	}
	go func() { _, _ = cmd.Process.Wait() }()
	return "已请求启动私服会话，确认 UAC 后游戏会自动拉起。", nil
}

// StopServer 优雅停止服务端。
func (l *Launcher) StopServer() (string, error) {
	list, err := proc.FindByName("March7thHoney")
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "服务端未在运行。", nil
	}
	if err := hsr.StopGraceful(list[0].Pid, 20*time.Second); err != nil {
		return "", err
	}
	return fmt.Sprintf("服务端 PID %d 已退出。", list[0].Pid), nil
}

// ServerUse 切换服务端版本，并对齐端口。
func (l *Launcher) ServerUse(target string) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(target) == "" {
		return "", errors.New("未指定版本")
	}
	sandbox := filepath.Dir(cfg.ServerPath)
	servers, err := hsr.FindServers(sandbox)
	if err != nil {
		return "", err
	}
	var picked *hsr.Server
	for i := range servers {
		s := &servers[i]
		if strings.EqualFold(s.Name, target) ||
			strings.EqualFold(strings.TrimPrefix(s.Name, "March7thHoney-"), target) ||
			strings.HasPrefix(s.DeclaredVersion(), target) {
			picked = s
			break
		}
	}
	if picked == nil {
		return "", fmt.Errorf("没有匹配 %q 的服务端", target)
	}

	cfg.ServerPath = filepath.Clean(picked.Dir)
	if rt, err := picked.Runtime(); err == nil {
		if rt.HTTPPort != 0 {
			cfg.HTTPPort = rt.HTTPPort
		}
		if rt.GamePort != 0 {
			cfg.GamePort = rt.GamePort
		}
	}
	if err := cfg.Save(); err != nil {
		return "", err
	}
	return "已切换到 " + picked.Name + "，端口已按该服务端配置对齐。", nil
}

// SaveSettings 保存路径与开关。逐项校验，不接受半对半错的配置。
func (l *Launcher) SaveSettings(c config.Config) (string, error) {
	if strings.TrimSpace(c.GamePath) != "" {
		if err := config.ValidateGame(c.GamePath); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(c.ServerPath) != "" {
		if err := config.ValidateServer(c.ServerPath); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(c.CAPath) != "" {
		if err := config.ValidateCA(c.CAPath); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(c.HookDLL) != "" {
		if err := config.ValidateHookDLL(c.HookDLL); err != nil {
			return "", err
		}
	}
	if c.EnableMods {
		if _, err := srmi.Locate(c.SRMIDir); err != nil {
			return "", fmt.Errorf("开启模型注入前需先指定可用的 SRMI 目录: %w", err)
		}
	}
	if c.ProxyPort < 0 || c.ProxyPort > 65535 {
		return "", fmt.Errorf("代理端口超出范围: %d", c.ProxyPort)
	}
	if err := c.Save(); err != nil {
		return "", err
	}
	return "设置已保存。", nil
}

// ---------------------------------------------------------------- 日志

// SessionLog 返回最近一次会话日志的尾部。
func (l *Launcher) SessionLog(lines int) (string, error) {
	if lines <= 0 || lines > 2000 {
		lines = 200
	}
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "logs", "session-*.log"))
	if len(files) == 0 {
		return "", nil
	}
	// 取最新一份
	newest := files[0]
	for _, f := range files[1:] {
		if f > newest {
			newest = f
		}
	}
	return tailFile(newest, lines)
}

// ProxyLog 返回代理请求日志（JSONL）的尾部，原样给前端做表格。
func (l *Launcher) ProxyLog(lines int) ([]map[string]any, error) {
	if lines <= 0 || lines > 2000 {
		lines = 200
	}
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "logs", "proxy-*.jsonl"))
	if len(files) == 0 {
		return nil, nil
	}
	newest := files[0]
	for _, f := range files[1:] {
		if f > newest {
			newest = f
		}
	}
	raw, err := tailFile(newest, lines)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, lines)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

// tailFile 返回文件最后 n 行。
//
// 日志单次运行不过几百 KB，整份读进来再切行比维护环形缓冲更省事，
// 也不需要处理多进程同时追加时的写入撕裂。
func tailFile(path string, n int) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n"), nil
}

// OpenFolder 在资源管理器里打开一个已知目录。
func (l *Launcher) OpenFolder(which string) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	var target string
	switch which {
	case "game":
		target = cfg.GamePath
	case "server":
		target = cfg.ServerPath
	case "srmi":
		target = cfg.SRMIDir
	case "ca":
		target = cfg.CAPath
	case "logs":
		dir, _ := config.Dir()
		target = filepath.Join(dir, "logs")
	default:
		return "", fmt.Errorf("未知目录: %s", which)
	}
	if strings.TrimSpace(target) == "" {
		return "", errors.New("该目录尚未设置")
	}
	if err := exec.Command("explorer.exe", target).Start(); err != nil {
		return "", fmt.Errorf("打开目录失败: %w", err)
	}
	return "已打开 " + target, nil
}
