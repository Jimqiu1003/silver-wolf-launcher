// Package app 是桌面 UI 的后端服务层。
//
// 它只做两件事：把现有 internal 包的能力汇总成一份可渲染的快照，
// 以及在用户点击时转成一次具体动作。所有真实逻辑仍在各自包里。
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/downloads"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/session"
	"silver-wolf-launcher/internal/srmi"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/update"
	"silver-wolf-launcher/internal/version"
)

// Launcher 是绑定给前端的服务对象。
//
// 前端通过 Call.ByName("<包路径>.Launcher.<方法>") 调用，方法签名必须可 JSON 序列化。
// 约束：不要在这里阻塞超过几百毫秒——Wails 的调用是同步的，卡住就是界面卡住。
//
// cache 用于按「文件路径 + 修改时间」缓存版本号之类的只读派生值。
// 界面每两秒刷新一次，这些值本身几乎不变，没必要每轮都重新解析。
type Launcher struct {
	spawnedSession atomic.Int64
	mu             sync.Mutex
	cache          map[string]cachedValue

	// 网络环境单独按时间缓存：netenv.Detect 要枚举全部网卡（实测 27 ms，
	// 是整次快照的主要开销），而网卡状态的变化远慢于 2 秒一次的刷新。
	netMu     sync.Mutex
	netAt     time.Time
	netReport netenv.Report

	// 下载队列与数据库句柄。首次用到时打开（见 downloads.go 的 downloadsQueue），
	// 并顺带恢复上次未完成的任务。单独一把锁：它只保护初始化，
	// 不参与每两秒一次的快照路径。
	dlMu  sync.Mutex
	repo  *store.Repository
	dl    *downloads.Queue
	dlErr error

	// 更新包的下载进度。DownloadUpdate 是同步调用（Wails 侧 await 到结束），
	// 界面靠每两秒一次的 Snapshot 轮询看到进展——没有事件通道，
	// 也不想为一个进度条引入一条新的推送链路。
	updMu sync.Mutex
	upd   *UpdateDownloadState

	// 服务端更新的字节进度与并发闸门：与启动器自更新分开，互不覆盖。
	srvUpdMu    sync.Mutex
	srvUpd      *UpdateDownloadState
	srvUpdateMu sync.Mutex

	// srvAPIBase 只供测试把 GitHub API 指到 httptest 服务；生产为空。
	srvAPIBase string
}

// 网络环境的缓存有效期。切 Wi-Fi / 开关代理客户端后最多延迟这么久才反映出来。
const netTTL = 5 * time.Second

// networkReport 返回网络环境结论，5 秒内复用上一次的结果。
func (l *Launcher) networkReport() netenv.Report {
	l.netMu.Lock()
	defer l.netMu.Unlock()
	if !l.netAt.IsZero() && time.Since(l.netAt) < netTTL {
		return l.netReport.RefreshProxy()
	}
	l.netReport = netenv.Detect()
	l.netAt = time.Now()
	return l.netReport
}

type cachedValue struct {
	mtime int64
	size  int64
	value string
}

// cached 读取 path 的派生值，命中缓存则直接返回。
//
// 键里带 mtime 与大小：文件被替换（换客户端、换服务端版本）时会自动失效，
// 不需要任何显式清理，也不会有「缓存过期但看不出来」的问题。
func (l *Launcher) cached(path string, load func() string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}

	l.mu.Lock()
	if l.cache == nil {
		l.cache = make(map[string]cachedValue)
	}
	if v, ok := l.cache[path]; ok && v.mtime == st.ModTime().UnixNano() && v.size == st.Size() {
		l.mu.Unlock()
		return v.value
	}
	l.mu.Unlock()

	value := load()

	l.mu.Lock()
	l.cache[path] = cachedValue{mtime: st.ModTime().UnixNano(), size: st.Size(), value: value}
	l.mu.Unlock()
	return value
}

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

	// 端口归属：真正在监听的进程 PID。与「服务端 PID」不一致说明端口被别人占着。
	HTTPOwner int    `json:"httpOwner"`
	GameOwner int    `json:"gameOwner"`
	OwnerMsg  string `json:"ownerMsg"`
}

// Net 是网络环境结论。
type Net struct {
	Notes        []string `json:"notes"`
	TunnelUp     bool     `json:"tunnelUp"`
	ProxyUnknown bool     `json:"proxyUnknown"`
	ProxyOn      bool     `json:"proxyOn"`
	ProxyAddr    string   `json:"proxyAddr"`
	LoopbackOnly bool     `json:"loopbackOnly"`
	LoopbackMsg  string   `json:"loopbackMsg"`
}

// Running 是运行态。
type Running struct {
	Connection *session.Connection `json:"connection,omitempty"`
	Game       bool                `json:"game"`
	Server     bool                `json:"server"`
	Session    bool                `json:"session"`
	GamePID    int                 `json:"gamePid"`
	SrvPID     int                 `json:"srvPid"`

	// 会话状态来自会话进程写的共享文件，而不是进程名猜测。
	SessionMode    string `json:"sessionMode"`
	SessionPhase   string `json:"sessionPhase"`
	SessionPID     int    `json:"sessionPid"`
	LaunchedClient bool   `json:"launchedClient"`
	SessionMsg     string `json:"sessionMsg"`
}

// State 是首页/各页共用的完整快照。
type State struct {
	FirstRun      bool           `json:"firstRun"`
	Version       string         `json:"version"`
	Client        Component      `json:"client"`
	OfficialIssue string         `json:"officialIssue,omitempty"`
	Server        Component      `json:"server"`
	Declared      string         `json:"declared"`
	Compatible    bool           `json:"compatible"`
	CompatMsg     string         `json:"compatMsg"`
	Servers       []ServerRow    `json:"servers"`
	Chain         Chain          `json:"chain"`
	Ports         Ports          `json:"ports"`
	Net           Net            `json:"net"`
	Running       Running        `json:"running"`
	ServerRun     ServerRun      `json:"serverRun"`
	Components    []ComponentRow `json:"components"`
	Update        update.Status  `json:"update"`
	// UpdateTrustConfigured 报告是否配置了发布签名公钥。
	// 未配置时界面必须禁用「应用更新」（后端也只认这一条）。
	UpdateTrustConfigured bool `json:"updateTrustConfigured"`
	// UpdateStaged 是「已下载、待应用」的版本；没有则为 nil。
	// 界面靠它点亮「应用并重启」——之前这个字段不存在，按钮永远不可点。
	UpdateStaged *StagedUpdate `json:"updateStaged,omitempty"`
	// UpdateDownload 只在下载/校验进行中有值，用于显示进度。
	UpdateDownload *UpdateDownloadState `json:"updateDownload,omitempty"`
	// CanRollback 报告程序旁边是否存在上一版备份（app.exe.old）。
	// 界面据此决定要不要显示「回退上一版」——显示一个必然失败的按钮
	// 只会让人点了才发现没得退。
	CanRollback bool          `json:"canRollback"`
	Config      config.Config `json:"config"`

	// ServerUpdate 是服务端正式服更新的只读缓存状态（不联网）。
	ServerUpdate ServerUpdateStatus `json:"serverUpdate"`
	// ServerUpdateDownload 只在服务端更新下载/解压进行中有值。
	ServerUpdateDownload *UpdateDownloadState `json:"serverUpdateDownload,omitempty"`
}

// StagedUpdate 是快照里对「已下载版本」的最小描述。
//
// 只暴露判定按钮需要的三项：版本、是否通过签名、是否通过校验。
// 路径与摘要留在下载记录里，界面不需要，也不该由界面决定用哪个。
type StagedUpdate struct {
	Version  string `json:"version"`
	Signed   bool   `json:"signed"`
	Verified bool   `json:"verified"`
}

// ServerRun 描述**正在运行**的那个服务端进程的身份。
//
// 与 State.Server 的区别：Server 是配置指向的目录，ServerRun 是实际在跑的进程。
// 两者不一致时必须显式告诉用户——这正是「静默复用错版本」的现场。
type ServerRun struct {
	Running  bool   `json:"running"`
	PID      int    `json:"pid"`
	Exe      string `json:"exe"`
	Dir      string `json:"dir"`
	Version  string `json:"version"`
	Mismatch bool   `json:"mismatch"`
	Message  string `json:"message"`
}

// Snapshot 汇总当前状态。只读，不改任何东西。
func (l *Launcher) Snapshot() (State, error) {
	cfg, err := config.Load()
	if err != nil {
		return State{}, err
	}
	st := State{Config: cfg, Version: version.Version}
	if path, e := config.Path(); e == nil {
		_, err := os.Stat(path)
		st.FirstRun = os.IsNotExist(err)
	}

	// 客户端
	st.Client = Component{Path: cfg.GamePath}
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		st.Client.Note = err.Error()
		st.OfficialIssue = st.Client.Note
	} else {
		if _, err := officialLauncher(cfg.GamePath); err != nil {
			st.OfficialIssue = err.Error()
		}
		ini := filepath.Join(cfg.GamePath, "config.ini")
		st.Client.Version = l.cached(ini, func() string {
			v, _ := hsr.ClientVersion(cfg.GamePath)
			return v
		})
		st.Client.Ready = st.Client.Version != ""
		if !st.Client.Ready {
			st.Client.Note = "无法读取客户端版本，请检查 config.ini"
		}
	}

	// 服务端
	srv := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
	var runtime hsr.Runtime
	var runtimeErr error
	st.Server = Component{Path: cfg.ServerPath}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		st.Server.Note = err.Error()
	} else {
		st.Server.Version = l.cached(srv.Exe(), srv.ProductVersion)
		st.Declared = l.cached(filepath.Join(cfg.ServerPath, "Config", "Hotfix.json"), srv.DeclaredVersion)
		if st.Declared == "" {
			// Hotfix.json 还没生成（服务端从未启动过）时退回目录名
			st.Declared = srv.DeclaredVersion()
		}
		st.Server.Ready = true
		runtime, runtimeErr = srv.Runtime()
		if rt := runtime; runtimeErr == nil {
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
					Name:    s.Name,
					Path:    filepath.Clean(s.Dir),
					Current: strings.EqualFold(filepath.Clean(s.Dir), filepath.Clean(cfg.ServerPath)),
				}
				rt, err := runtime, runtimeErr
				if row.Current && st.Server.Ready {
					row.Declared = st.Declared
				} else {
					row.Declared = s.DeclaredVersion()
					rt, err = s.Runtime()
				}
				if err == nil {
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

	// 端口占用：查监听表，不发起连接。拨号探测在对端未监听时要等超时，
	// 而这个函数每两秒跑一次。
	httpPID, httpOpen := hsr.TCPOwner(cfg.HTTPPort)
	gamePID, gameOpen := hsr.UDPOwner(cfg.GamePort)
	st.Ports.HTTPOpen, st.Ports.HTTPOwner = httpOpen, int(httpPID)
	st.Ports.GameOpen, st.Ports.GameOwner = gameOpen, int(gamePID)

	// 网络：枚举网卡是这次快照里最贵的一步，按 TTL 缓存
	r := l.networkReport()
	st.Net = Net{
		Notes: r.Notes(), TunnelUp: r.TunnelUp(),
		ProxyUnknown: r.ProxyUnknown, ProxyOn: r.ProxyOn, ProxyAddr: r.ProxyAddr,
	}
	// loopback 不是常量，而是读服务端配置算出来的：
	// 硬编码成 true 会让界面永远显示「符合设计」，哪怕配置已经指向 LAN IP。
	if !st.Server.Ready {
		st.Net.LoopbackMsg = "服务端未就绪，无法确认 loopback"
	} else {
		if runtimeErr == nil {
			if err := runtime.ValidateLoopback(); err != nil {
				st.Net.LoopbackOnly = false
				st.Net.LoopbackMsg = err.Error()
			} else {
				st.Net.LoopbackOnly = true
			}
		} else {
			st.Net.LoopbackMsg = "读不到服务端配置，无法确认 loopback"
		}
	}

	// 进程：一次全表扫描同时找两个目标，不做两轮。
	procs, _ := proc.FindByName("StarRail", "March7thHoney")
	for _, p := range procs {
		switch p.Name {
		case "starrail":
			if !st.Running.Game {
				st.Running.Game, st.Running.GamePID = true, p.Pid
			}
		case "march7thhoney":
			if !st.Running.Server {
				st.Running.Server, st.Running.SrvPID = true, p.Pid
			}
		}
	}
	// 正在运行的服务端身份：配置说一套、进程可能是另一套
	if pid, exe, running := session.RunningServerFrom(procs); running {
		run := ServerRun{Running: true, PID: pid, Exe: exe}
		if exe == "" {
			run.Message = "读不到该进程的可执行文件路径，无法确认版本"
			run.Mismatch = true
		} else {
			run.Dir = filepath.Dir(exe)
			run.Version = l.cached(exe, func() string {
				return hsr.Server{Dir: run.Dir, Name: filepath.Base(run.Dir)}.ProductVersion()
			})
			if !strings.EqualFold(filepath.Clean(run.Dir), filepath.Clean(cfg.ServerPath)) {
				run.Mismatch = true
				run.Message = "运行中的服务端与配置指向的目录不一致"
			}
		}
		st.ServerRun = run
	}

	// 端口归属：谁在监听，和正在运行的服务端是不是同一个
	if st.Running.Server && st.Running.SrvPID != 0 {
		httpWrong := st.Ports.HTTPOpen && st.Ports.HTTPOwner != st.Running.SrvPID
		gameWrong := st.Ports.GameOpen && st.Ports.GameOwner != st.Running.SrvPID
		if httpWrong || gameWrong {
			st.Ports.OwnerMsg = "端口在监听，但持有者不是正在运行的服务端"
		}
	}

	// 组件清单：登记表 + 各自的本地版本
	st.Components = l.resolveComponents(cfg)
	// 更新状态：只读缓存，不在这里发网络请求
	st.Update = l.updateStatus()
	st.UpdateTrustConfigured = l.updateChecker().Trust.Configured()
	// 已下载待应用的版本：只读暂存目录，同样不发网络请求
	if dir, err := updatesDir(); err == nil {
		st.UpdateStaged = readStagedUpdate(dir, version.Version)
	}
	st.UpdateDownload = l.downloadState()
	st.CanRollback = hasRollbackBackup()
	st.ServerUpdate = l.serverUpdateStatus()
	st.ServerUpdateDownload = l.serverUpdateDownloadState()

	// 会话状态：以会话进程写的共享状态为准。
	// 同时把「读不出来」如实标成 unknown —— 不能让它显示成「空闲」，
	// 否则界面会告诉用户「没有会话」，而实际状态未知。
	if s, state, probeErr := session.Probe(); probeErr != nil || state == session.StateUnknown {
		st.Running.SessionPhase = "unknown"
		st.Running.SessionMsg = "会话状态读取失败：" + probeErrText(probeErr)
	} else if state == session.StateActive {
		st.Running.Connection = s.Connection
		st.Running.Session = true
		st.Running.SessionMode = s.Mode
		st.Running.SessionPhase = s.Phase
		st.Running.SessionPID = s.PID
		if s.Phase == "running" && s.PID > 0 && int64(s.PID) == l.spawnedSession.Load() && st.Running.GamePID > 0 {
			// A name-only process match must never close the launcher. Private
			// sessions report the actual child. Official sessions delegate to
			// the vendor launcher, so verify the selected installation.
			switch s.Mode {
			case "private":
				st.Running.LaunchedClient = s.GamePID == st.Running.GamePID
			case "official":
				if image, err := proc.ImagePath(st.Running.GamePID); err == nil {
					st.Running.LaunchedClient = strings.EqualFold(filepath.Base(image), "StarRail.exe") && sameDirectory(filepath.Dir(image), cfg.GamePath)
				}
			}
		}
		st.Running.SessionMsg = s.Message
	} else {
		st.Running.Connection = session.LastConnection()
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
// 桌面端已有管理员权限，--private 子进程独立维护会话和清理工作。
// 互斥由子进程里的跨进程锁保证；界面这一层的检查只是为了早点给出人话提示。
func (l *Launcher) StartPrivate() (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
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
	if s, ok := l.activeSession(); ok {
		return "", fmt.Errorf("已有%s会话在运行（%s），不能再启动", modeLabel(s.Mode), s.Phase)
	}
	msg, err := l.spawnSession("private", "已请求启动私服会话，服务就绪后将自动启动游戏。")
	if err != nil {
		return "", err
	}
	// 这里只记录成功提交的启动请求，连接状态由会话单独报告。
	l.recordOperation(OpKindSessionStartPrivate, hsradapter.GameID,
		"已提交启动请求，玩家连接另行确认")
	return msg, nil
}

// officialLauncher 供快照和启动时复核共用。
func officialLauncher(gamePath string) (string, error) {
	path := filepath.Join(filepath.Dir(filepath.Dir(gamePath)), "launcher.exe")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("找不到官方启动器: %s", path)
	}
	return path, nil
}

// StartOfficial 以会话形式打开官方启动器。
//
// 官方模式不注入、不改代理、不装证书，但同样占用会话锁——
// 否则「官方服开着、再点启动私服」就会绕过互斥。
func (l *Launcher) StartOfficial() (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return "", fmt.Errorf("客户端未就绪: %w", err)
	}
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		return "", fmt.Errorf("StarRail.exe 已在运行（PID %d），先退出游戏", g[0].Pid)
	}
	if _, err := officialLauncher(cfg.GamePath); err != nil {
		return "", err
	}
	if s, ok := l.activeSession(); ok {
		return "", fmt.Errorf("已有%s会话在运行（%s），不能再启动", modeLabel(s.Mode), s.Phase)
	}
	msg, err := l.spawnSession("official", "已请求打开官方启动器。官方模式不做任何代理或注入改动。")
	if err != nil {
		return "", err
	}
	l.recordOperation(OpKindSessionStartOfficial, hsradapter.GameID,
		"以官方模式打开启动器（不注入、不改代理、不装证书）")
	return msg, nil
}

// spawnSession 拉起自身的一个会话子进程，并先写一份占位状态。
//
// 占位状态让界面在子进程接管前也能看到「正在启动」。若子进程立刻退出，
// 它的 PID 会失效，activeSession 会把这个占位状态判为陈旧并清掉。
func (l *Launcher) spawnSession(mode, okMsg string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(self, "--"+mode)
	cmd.Dir = filepath.Dir(self)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("拉起%s会话失败: %w", mode, err)
	}
	l.spawnedSession.Store(int64(cmd.Process.Pid))
	// 只在「还没有状态文件」时写占位。
	//
	// 子进程可能在本行之前就已经写下更准确的 running 状态；无条件写占位
	// 会把那份真实状态覆盖成 starting（R6-07 的占位/真实状态竞争）。
	if _, ok, err := session.ReadStatus(); err != nil || !ok {
		_ = session.WriteStatus(session.Status{
			Mode: mode, Phase: "starting", PID: cmd.Process.Pid,
			Message: "等待会话进程接管",
		})
	}
	// 子进程退出必须看一眼退出码。
	// 只看「进程没了」会把「一启动就崩」当成「正常结束」。
	go func() {
		st, werr := cmd.Process.Wait()
		l.spawnedSession.CompareAndSwap(int64(cmd.Process.Pid), 0)
		if werr != nil || st == nil {
			return
		}
		code := st.ExitCode()
		cur, _, _ := session.ReadStatus()
		if report, msg := childExitVerdict(code, cur.Phase); report {
			_ = session.WriteStatus(session.Status{
				Mode: mode, Phase: "failed", PID: cmd.Process.Pid, Message: msg,
			})
		}
	}()
	return okMsg, nil
}

// activeSession 返回当前活跃会话。
//
// 判据是「状态文件存在，且其中记录的进程还活着」。只信文件不行——
// 会话进程被强杀会留下陈旧状态，那会把界面永久锁死在「有会话」。
func (l *Launcher) activeSession() (session.Status, bool) {
	return session.Active()
}

func modeLabel(mode string) string {
	if mode == "official" {
		return "官方服"
	}
	return "私服"
}

// StopServer 优雅停止服务端。
//
// 游戏运行期间禁止停服：服务端一停，游戏侧只会表现为断线或卡死，
// 玩家多半已经进了场景，损失的是存档而不是时间。
// gameExitTimeout 是"请求游戏退出"之后等它自己走完流程的上限。
// 星铁退出时要写存档、上报、关资源，正常几秒；给 45 秒是留足慢盘与卡顿的余量。
const gameExitTimeout = 45 * time.Second

// waitGameExit 轮询等待游戏进程消失。
//
// 用轮询而不是 WaitForSingleObject：我们要等的是"游戏自己退完"，中途可能弹
// 存档提示或确认框，界面已经不在了但进程还活着。轮询如实反映进程是否仍在。
func waitGameExit(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if g, _ := proc.FindByName("StarRail"); len(g) == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(400 * time.Millisecond)
	}
}

// StopServer 安全收尾：先把游戏请出去（让它写存档），再停服务端。
//
// 为什么不是"拒绝并让用户自己关"：用户在界面点的是「停止服务端」，
// 期望是把这次私服会话收干净。之前的实现只回一句"请先从游戏内正常退出"，
// 等于把这个动作整个推回给用户，而游戏窗口此时可能已经切走、找不到路。
//
// 为什么不是强制结束：Unity 游戏只有在**正常退出流程**里才把存档落盘，
// TerminateProcess 打断的就是这一步，留下"只写一半"的存档，比不退出更糟。
// 所以这里只请求、只等待；超时就明确报错并保持现状，交回用户决定。
func (l *Launcher) StopServer() (string, error) {
	if !l.srvUpdateMu.TryLock() {
		return "", fmt.Errorf("服务端正在更新或测试，结束后再操作")
	}
	defer l.srvUpdateMu.Unlock()
	closedNote := ""

	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		gamePid := g[0].Pid
		if _, err := win.CloseMainWindow(uint32(gamePid)); err != nil {
			return "", fmt.Errorf(
				"游戏正在运行（PID %d），但无法请求它安全退出：%w。请从游戏内正常退出后重试", gamePid, err)
		}
		if !waitGameExit(gameExitTimeout) {
			return "", fmt.Errorf(
				"已请求游戏（PID %d）退出，但 %s 内仍未退出。为避免存档只写一半，不强制结束；请从游戏内正常退出后重试",
				gamePid, gameExitTimeout)
		}
		l.recordOperation(OpKindGameClose, hsradapter.GameID,
			fmt.Sprintf("安全关闭游戏 PID %d（等待其自行退出以完成存档）", gamePid))
		closedNote = fmt.Sprintf("游戏（PID %d）已安全退出。", gamePid)
	}

	pid, exe, running := session.RunningServer()
	if !running {
		if closedNote != "" {
			return closedNote + "服务端未在运行。", nil
		}
		return "服务端未在运行。", nil
	}
	mode, err := hsr.StopGraceful(pid, 20*time.Second)
	if err != nil {
		return "", err
	}
	// 只有真的停掉一个进程才记。「本来就没在跑」不是活动，写进去只会是噪音。
	// 记下**用的哪一级**：强制结束与优雅停止的代价不同，历史里必须能区分，
	// 否则用户事后无法判断某次进度丢失是不是停止操作造成的。
	l.recordOperation(OpKindServerStop, hsradapter.GameID,
		fmt.Sprintf("停止服务端 PID %d（%s）· %s", pid, filepath.Dir(exe), mode.Describe()))
	return closedNote + fmt.Sprintf("服务端 PID %d（%s）已退出。%s", pid, filepath.Dir(exe), mode.Describe()), nil
}

// ServerUse 切换服务端版本，并对齐端口。
func (l *Launcher) ServerUse(target string) (string, error) {
	if !l.srvUpdateMu.TryLock() {
		return "", fmt.Errorf("服务端正在更新或测试，结束后再操作")
	}
	defer l.srvUpdateMu.Unlock()
	environmentMu.Lock()
	defer environmentMu.Unlock()
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(target) == "" {
		return "", errors.New("未指定版本")
	}
	// 运行时禁止切换：配置一改，正在跑的进程与配置就不再对应，
	// 之后所有版本判断都会对着错误的对象做。
	if s, ok := l.activeSession(); ok {
		return "", fmt.Errorf("会话进行中（%s · %s），不能切换服务端版本", modeLabel(s.Mode), s.Phase)
	}
	if pid, exe, running := session.RunningServer(); running {
		return "", fmt.Errorf("服务端正在运行（PID %d，%s），先停止再切换版本", pid, filepath.Dir(exe))
	}
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		return "", fmt.Errorf("游戏正在运行（PID %d），不能切换服务端版本", g[0].Pid)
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
	// 配置落盘成功才记：写盘失败时用户看到的是错误，配置其实没变。
	l.recordOperation(OpKindServerSwitch, hsradapter.GameID,
		fmt.Sprintf("服务端切换到 %s（%s），HTTP 端口 %d、游戏端口 %d",
			picked.Name, filepath.Clean(picked.Dir), cfg.HTTPPort, cfg.GamePort))
	return "已切换到 " + picked.Name + "，端口已按该服务端配置对齐。", nil
}

// SaveSettings 保存路径与开关。逐项校验，不接受半对半错的配置。
func (l *Launcher) SaveSettings(c config.Config) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	return saveSettings(c)
}
func saveSettings(c config.Config) (string, error) {
	// 会话进行中不允许改配置：路径、端口、注入目标中的任何一项变了，
	// 正在跑的进程与配置就不再对应，之后所有判断都会对着错误的对象做。
	if s, state, err := session.Probe(); state == session.StateActive {
		return "", fmt.Errorf("会话进行中（%s · %s，PID %d），不能修改配置；请先结束会话",
			modeLabel(s.Mode), s.Phase, s.PID)
	} else if state == session.StateUnknown {
		return "", fmt.Errorf("无法确定会话状态，为安全起见拒绝修改配置: %v", err)
	}

	// 现有配置读不出来时不允许保存。
	// 否则一次失败的读取会变成「用默认值覆盖掉一份其实还在的配置」。
	if _, err := config.Load(); err != nil {
		return "", fmt.Errorf("读取现有配置失败，为避免覆盖，已拒绝保存: %w", err)
	}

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
	if c.HTTPPort < 0 || c.HTTPPort > 65535 || c.GamePort < 0 || c.GamePort > 65535 {
		return "", fmt.Errorf("服务端端口超出范围，允许 1 到 65535，0 表示使用默认值")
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
// 从文件尾部按块往前读，而不是整份读入：会话日志会随运行时长增长，
// 界面每 1.5–2 秒读一次，整读等于把越来越大的文件反复搬进内存。
// 块大小不够时继续往前扩，直到凑够 n 行或到达文件头。
func tailFile(path string, n int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	if size == 0 {
		return "", nil
	}

	const chunk = 32 << 10
	window := int64(chunk)
	for {
		if window > size {
			window = size
		}
		start := size - window
		buf := make([]byte, window)
		if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
			return "", err
		}

		text := strings.ReplaceAll(string(buf), "\r\n", "\n")

		// 从文件中间开始读时，第一行是残缺的，丢掉。
		if start > 0 {
			if i := strings.IndexByte(text, '\n'); i >= 0 {
				text = text[i+1:]
			} else {
				text = ""
			}
		}

		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		if text == "" {
			lines = nil
		}

		if len(lines) >= n || start == 0 {
			if n > 0 && len(lines) > n {
				lines = lines[len(lines)-n:]
			}
			return strings.Join(lines, "\n"), nil
		}
		window *= 4
	}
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

// probeErrText 把可能为 nil 的错误转成可展示文本。
func probeErrText(err error) string {
	if err == nil {
		return "状态未知"
	}
	return err.Error()
}

// childExitVerdict 判定子进程退出是否需要向上报告。
//
// 只在「退出码非 0，且状态还停在 starting」时报告：
// 那时说明会话进程连自己的错误处理都没跑到，上层必须替它说一句。
// 如果它已经把状态推进到 running/failed，它自己写过更具体的原因，不要覆盖。
func childExitVerdict(code int, currentPhase string) (bool, string) {
	if code == 0 {
		return false, ""
	}
	if currentPhase != "" && currentPhase != "starting" {
		return false, ""
	}
	return true, fmt.Sprintf("会话进程异常退出（退出码 %d），详见会话日志", code)
}
