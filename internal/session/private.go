//go:build windows

// Package session 编排一次完整的启动会话。
//
// 私服会话的顺序是固定的，每一步失败都要能回到干净状态：
//
//	preflight（版本闸门 / 进程互斥 / 提权检查）
//	  → 起服务端（已在跑就复用）→ 等 TCP+UDP
//	  → 起本地 MITM 代理
//	  → 注入 CyreneHook 并启动游戏
//	  → 等游戏退出 → 停代理
//
// 设计约束（见 docs/ARCHITECTURE.md ADR-006）：整条链路只用 loopback 字面量地址，
// 不读写 Clash 配置，不跟随系统代理，出口直连。
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/lifecycle"
	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/srmi"
	patchproxy "silver-wolf-launcher/internal/upstream/cyrene/patchproxy"
)

// ErrRelaunching 表示工作已交给提权进程，当前进程应正常退出（退出码 0）。
var ErrRelaunching = errors.New("已请求以管理员身份重新启动")

// PrivateOptions 是一次私服会话的输入。
type PrivateOptions struct {
	Cfg     config.Config
	Timeout time.Duration
	// Out 控制台输出目标，nil 表示 os.Stdout。
	Out io.Writer
	// LogDir 代理请求日志目录，空表示 %AppData%\SilverWolfLauncher\logs。
	LogDir string
}

// StartPrivate 按既定顺序编排私服会话，阻塞直到游戏退出。
func StartPrivate(o PrivateOptions) (err error) {
	out := o.Out
	if out == nil {
		out = os.Stdout
	}
	cfg := o.Cfg
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}

	// ---------------- preflight ----------------
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return fmt.Errorf("客户端未就绪: %w", err)
	}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return fmt.Errorf("服务端未就绪: %w", err)
	}
	if err := config.ValidateCA(cfg.CAPath); err != nil {
		return fmt.Errorf("根证书未就绪: %w", err)
	}
	// 证书必须在启动前确认「可用且已被信任」：失效时游戏侧只表现为 TLS 握手失败，
	// 现象是「卡在登录」，从日志里几乎看不出是证书问题。
	caStatus, err := patchproxy.DiagnoseCA(cfg.CAPath)
	if err != nil {
		return fmt.Errorf("根证书不可用: %w", err)
	}
	if !caStatus.TrustedUser {
		return fmt.Errorf(
			"根证书未被当前用户信任（%s，到期 %s），MITM 会因证书不受信任而失败。\n"+
				"  把 %s 安装到「当前用户 → 受信任的根证书颁发机构」后重试",
			caStatus.Thumbprint, caStatus.NotAfter, caStatus.Path)
	}
	if err := config.ValidateHookDLL(cfg.HookDLL); err != nil {
		return fmt.Errorf("注入 DLL 未就绪: %w", err)
	}
	// 系统代理 / VPN 提醒（不阻断）：实测 Windows 系统代理开启时，游戏的部分连接
	// 会走系统代理而不是 CyreneHook 指定的本地代理，表现为等不到 GET query_dispatch、
	// 登录后进入官服。启动器不修改用户系统代理，只在控制台、会话状态与日志里提醒。
	proxyWarning := systemProxyWarning((netenv.Report{}).RefreshProxy())
	if proxyWarning != "" {
		fmt.Fprintln(out, "提醒："+proxyWarning)
	}

	// 模型注入是可选的，但一旦打开就必须先确认 SRMI 真的可用，
	// 而不是等到注入那一步才失败。
	var modPkg srmi.Package
	if cfg.EnableMods {
		pkg, err := srmi.Locate(cfg.SRMIDir)
		if err != nil {
			return fmt.Errorf("SRMI 未就绪: %w", err)
		}
		modPkg = pkg
	}

	// ---------------- 服务端身份与版本闸门 ----------------
	//
	// 顺序很重要：先确定「到底用哪一个服务端目录」，再谈版本。
	// 以前是直接信 cfg.ServerPath，而服务端可能已经在跑——那个进程完全
	// 可能是另一个版本目录里的，于是版本检查查的和实际跑的不是同一个东西。

	clientVer, err := hsr.ClientVersion(cfg.GamePath)
	if err != nil || clientVer == "" {
		return fmt.Errorf("读取客户端版本失败（%s），拒绝启动：无法确认与服务端版本匹配", cfg.GamePath)
	}

	srv := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
	// 用 FindServer 而不是 RunningServer：本机有多个同名服务端时，
	// RunningServer 会静默按「没找到」处理，于是继续去启动一个新的——
	// 结果是三个进程抢同一端口，而错误信息只会说「等待就绪超时」。
	serverRunning := false
	if running, found, findErr := FindServer(); findErr != nil {
		return findErr
	} else if found {
		serverRunning = true
		pid, exe := running.Pid, running.Path
		if exe == "" {
			return fmt.Errorf("检测到服务端进程（PID %d），但读不到它的可执行文件路径，无法确认版本，拒绝启动", pid)
		}
		if !srv.MatchesExe(exe) {
			return fmt.Errorf(
				"正在运行的服务端是 %s（PID %d），与配置指向的 %s 不一致，拒绝复用。\n"+
					"  先执行 `silverwolf-cli stop` 停掉它，或用 `silverwolf-cli server use <版本>` 把配置对齐",
				filepath.Dir(exe), pid, cfg.ServerPath)
		}
		// 以**正在运行的进程**所在的目录为准，而不是配置里的路径。
		srv = hsr.Server{Dir: filepath.Dir(exe), Name: filepath.Base(filepath.Dir(exe))}
	}

	// 新解压的服务端目录没有 Config.json / Hotfix.json，或上游默认 BindAddress=0.0.0.0：
	// 在版本闸门之前做一次首次初始化（启动一次生成配置 → 停 → 绑定地址归一），
	// 否则 4.8.0 新包会一直卡在「先单独启动一次服务端」或 loopback 闸门。
	if !serverRunning {
		boot, bootErr := hsr.EnsureBootstrapped(cfg.ServerPath)
		if bootErr != nil {
			return fmt.Errorf("服务端首次初始化失败: %w", bootErr)
		}
		if boot.Generated {
			fmt.Fprintln(out, "服务端首次启动已生成 Config.json 与 Hotfix.json")
		}
		if boot.Normalized {
			fmt.Fprintf(out, "服务端 BindAddress 已由通配地址改为 127.0.0.1（备份 %s）\n", boot.Backup)
		}
	}

	// 版本读取失败一律拒绝启动：拿目录名顶替会让版本不明的服务端静默通过。
	declared, err := srv.DeclaredVersionStrict()
	if err != nil {
		return fmt.Errorf("%w\n  服务端从未成功启动过时不会有这个文件，先单独启动一次服务端", err)
	}
	if prodVer := srv.ProductVersion(); prodVer == "" {
		return fmt.Errorf("读不到服务端程序版本（%s），拒绝启动", srv.Exe())
	}
	if !hsr.Compatible(clientVer, declared) {
		return fmt.Errorf("版本不匹配：客户端 %s，服务端声明 %s。请先对齐版本再启动",
			clientVer, declared)
	}

	// 端口必须与服务端自己的 Config.json 一致，否则下面「等服务端就绪」会一直
	// 挂到超时，而现象只是「服务端没起来」，极难归因。
	rt, err := srv.Runtime()
	if err != nil {
		return err
	}
	if err := rt.Validate(); err != nil {
		return err
	}
	// ADR-006：整条链路只用 loopback 字面量。配成 LAN IP 时客户端会被指到
	// 那个地址，本地代理不在路径上，链路设计直接失效——必须在启动前拦住。
	if err := rt.ValidateLoopback(); err != nil {
		return err
	}
	if err := rt.CheckPorts(cfg.HTTPPort, cfg.GamePort); err != nil {
		return err
	}
	// 端口归属：已在监听的端口必须属于我们认定的服务端。
	// 只看「在监听」会把流量转给陌生进程，然后只看到一堆 TLS 失败。
	if err := checkPortOwnership(cfg.HTTPPort, cfg.GamePort); err != nil {
		return err
	}

	// 互斥：同一份客户端只能有一个实例，且只能由一种模式占用。
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		return fmt.Errorf("StarRail.exe 已在运行（PID %d），请先退出游戏", g[0].Pid)
	}

	// 提权必须在动手之前完成：国服客户端清单要求管理员，未提权时
	// CreateProcess 会返回 740。与其起了一半再回滚，不如整体接手。
	if !win.IsElevated() {
		fmt.Fprintln(out, "需要管理员权限（客户端清单要求），正在重新启动本命令...")
		if err := win.RelaunchElevated(); err != nil {
			return fmt.Errorf("提权失败: %w", err)
		}
		return ErrRelaunching
	}

	// 跨进程会话互斥。放在提权之后：提权前的进程会把工作交出去并立即退出，
	// 那时拿锁没有意义，反而会和真正干活的进程抢。
	lock, err := AcquireLock()
	if err != nil {
		return err
	}
	defer lock.Release()

	var connection *Connection
	self := os.Getpid()
	report := func(phase, msg string, gamePID int) {
		_ = WriteStatus(Status{
			Mode: string(lifecycle.ModePrivate), Phase: phase,
			PID: self, Message: msg, GamePID: gamePID, Connection: connection,
		})
	}
	// 无论正常结束、失败还是 panic 收尾，都不能把状态文件留给下一个进程误读。
	defer func() {
		if err != nil && !errors.Is(err, ErrRelaunching) {
			report("failed", err.Error(), 0)
			return
		}
		_ = ClearStatus()
	}()

	startMsg := "已取得会话独占锁"
	if proxyWarning != "" {
		startMsg += "；提醒：系统代理已开启，可能导致私服连接失败"
	}
	report("starting", startMsg, 0)

	r := &runner{out: out}
	sessPath, err := r.openSessionLog(o.LogDir)
	if err != nil {
		return err
	}
	defer func() {
		r.mu.Lock()
		if r.sess != nil {
			r.sess.Close()
		}
		r.mu.Unlock()
	}()
	r.printf("Silver Wolf 私服会话")
	r.printf("会话日志 %s", sessPath)
	if proxyWarning != "" {
		r.printf("提醒：%s", proxyWarning)
	}

	m := lifecycle.New()
	if err := m.Begin(lifecycle.ModePrivate); err != nil {
		return err
	}
	if err := m.To(lifecycle.StateStarting); err != nil {
		return err
	}
	report("starting", "正在启动服务端", 0)

	// ---------------- 服务端 ----------------
	serverStarted := false
	serverPID := 0
	logPath := hsr.ServerLogPath(cfg.ServerPath)
	boot := newServerTail(logPath)
	if sp, found, findErr := FindServer(); findErr != nil {
		return findErr
	} else if found {
		if sp.Path == "" || !srv.MatchesExe(sp.Path) {
			return fmt.Errorf("服务端在启动检查期间已改变，请重新检查版本与目录")
		}
		serverPID = sp.Pid
		// 到这里身份已经校验过（目录与配置一致），直接复用。
		pid, exe := sp.Pid, sp.Path
		r.printf("服务端已在运行（PID %d，%s），直接复用", pid, exe)
		m.Record(fmt.Sprintf("复用服务端 PID %d", pid))
	} else {
		cmd, err := srv.Start(hsr.StartOptions{LogPath: logPath})
		if err != nil {
			_ = m.To(lifecycle.StateFailed)
			return fmt.Errorf("启动服务端失败: %w", err)
		}
		serverStarted = true
		serverPID = cmd.Process.Pid
		r.printf("服务端已启动（PID %d），输出写入 %s", cmd.Process.Pid, logPath)
		m.Record(fmt.Sprintf("启动服务端 PID %d", cmd.Process.Pid))
		go func() { _, _ = cmd.Process.Wait() }()
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	go watchServer(ctx, serverPID, cancel)
	defer func() {
		if err != nil {
			if ctx.Err() == context.Canceled && !proc.Alive(serverPID) {
				err = fmt.Errorf("服务端 PID %d 在启动期间退出，请检查服务端日志 %s", serverPID, logPath)
			}
			r.printf("启动失败：%v", err)
		}
	}()
	r.printf("等待服务端就绪（TCP+UDP 共用 %s 截止）...", timeout)
	if err := hsr.WaitPorts(ctx, cfg.HTTPPort, cfg.GamePort, timeout); err != nil {
		_ = m.To(lifecycle.StateFailed)
		if serverStarted {
			r.printf("提示：服务端已启动但端口未就绪，可用 `silverwolf-cli stop` 收尾")
		}
		return err
	}
	m.Record(fmt.Sprintf("TCP %d / UDP %d 就绪", cfg.HTTPPort, cfg.GamePort))

	// 不能让其他进程的 HTTP 200 冒充本地服务端。复用和新建都要检查。
	if err := verifyPortOwnership(cfg.HTTPPort, cfg.GamePort, serverPID); err != nil {
		return err
	}
	if serverStarted {
		report("starting", "端口已监听，等待服务端完成资源加载", 0)
		if err := waitInitialized(ctx, boot); err != nil {
			return fmt.Errorf("未确认服务端初始化完成，未启动游戏。请检查 %s：%w", logPath, err)
		}
		r.printf("服务端已报告启动完成")
	}
	report("starting", "正在确认本地服务端接口", 0)
	if err := hsr.WaitDispatchReady(ctx, cfg.HTTPPort, 2*time.Minute); err != nil {
		return fmt.Errorf("本地接口未就绪，未启动游戏：%w", err)
	}
	if err := verifyPortOwnership(cfg.HTTPPort, cfg.GamePort, serverPID); err != nil {
		return err
	}
	m.Record(fmt.Sprintf("本地服务端接口及端口归属确认 PID %d", serverPID))
	r.printf("本地接口探测通过，尚未启动客户端")
	// 截去启动器自己的探测及以往玩家记录，只观察之后新增的服务端事件。
	playerLog := newServerTail(logPath)

	// ---------------- 代理 ----------------
	if err := patchproxy.SetCADir(cfg.CAPath); err != nil {
		_ = m.To(lifecycle.StateFailed)
		return fmt.Errorf("加载根证书失败: %w", err)
	}
	// 私钥若可被其他用户读取，等于本机任何进程都能伪造任意域名的证书。
	// 只警告不自动改：改系统 ACL 属于需要用户授权的操作。
	if ok, detail, aclErr := patchproxy.KeyFileACLIsPrivate(caStatus.KeyPath); aclErr == nil && !ok {
		r.printf("警告：私钥权限过宽（%s）——建议限制为仅当前用户可读：%s", detail, caStatus.KeyPath)
	}
	target := fmt.Sprintf("http://127.0.0.1:%d", cfg.HTTPPort)
	p, err := patchproxy.New(target, patchproxy.DefaultPatchOptions())
	if err != nil {
		_ = m.To(lifecycle.StateFailed)
		return fmt.Errorf("初始化代理失败: %w", err)
	}

	// 载入 security_file 缓存。
	//
	// 客户端 4.7.0 在 query_dispatch 之前必须先拿到 /query_security_file，
	// 拿不到就中止整条登录流程（连 SDK 登录页都不请求）；而 March7thHoney
	// 4.7.0 没有这个路由，只能回 404。
	//
	// 该响应按客户端版本固定——实测同一 file_key 连续三次请求字节完全一致
	// （SHA256 84A5EECC...），不带 nonce——所以缓存后可以直接重放。
	//
	// 缓存文件名就是 file_key：<AppData>/cache/security/<file_key>.json
	// 这样代理只按 file_key 查表，不需要理解 blob 内容。
	// Ec2b 交接文件：代理从 query_gateway 响应中抽出 2076 字节 ClientSecretKey，
	// CyreneHook 的游戏内中继按 CYRENE_EC2B_FILE 读到它才能完成 gateway 加密握手；
	// 缺少时钩子日志为“game relay: Ec2b key not captured; aborting bridge”，
	// 中继不生效，客户端只能连到官服。4.7.0 时曾不设也能登录。
	ec2bPath := filepath.Join(os.TempDir(), "silverwolf-ClientSecretKey.ec2b")
	if base, err := config.Dir(); err == nil {
		ec2bPath = filepath.Join(base, "cache", "ClientSecretKey.ec2b")
	}
	_ = os.MkdirAll(filepath.Dir(ec2bPath), 0o700)
	_ = os.Remove(ec2bPath) // 丢弃上次运行的旧密钥
	p.SetEc2bFile(ec2bPath)

	if base, err := config.Dir(); err == nil {
		dir := filepath.Join(base, "cache", "security")
		// 即使当前没有缓存也设置目录：客户端升级后出现新 file_key 时，
		// 代理会转发并在成功后自动落盘，下次启动就不必再联网。
		p.SetSecurityCacheDir(dir)
		loaded := 0
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				body, err := os.ReadFile(filepath.Join(dir, e.Name()))
				if err != nil || len(body) == 0 {
					continue
				}
				patchproxy.SetSecurityBody(strings.TrimSuffix(e.Name(), ".json"), body)
				loaded++
			}
		}
		if loaded > 0 {
			r.printf("security_file 缓存已载入 %d 项", loaded)
		} else {
			r.printf("注意：security_file 无缓存，首次请求会转发到官方并自动缓存")
		}
	}

	logFile, requestPath, err := r.openLog(o.LogDir)
	if err != nil {
		_ = m.To(lifecycle.StateFailed)
		return err
	}
	defer logFile.Close()
	patchproxy.SetObserver(r.handleEvent)
	defer patchproxy.SetObserver(nil)

	port, err := p.Start(cfg.ProxyPort)
	if err != nil {
		_ = m.To(lifecycle.StateFailed)
		return fmt.Errorf("启动代理失败: %w", err)
	}
	defer p.Stop()
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	r.printf("代理监听 %s → %s", addr, target)
	r.printf("Ec2b 交接 %s", ec2bPath)
	r.printf("请求日志 %s", requestPath)
	m.Record("代理监听 " + addr)

	// ---------------- 注入并启动 ----------------
	// ---------------- 注入并启动 ----------------
	env := BuildEnv(addr, target, ec2bPath)

	// 注入顺序：网络先于图形。CyreneHook 要赶在客户端发出第一波请求之前生效，
	// 3DMigoto 只关心 D3D11 初始化，晚一点无所谓。
	dlls := []string{cfg.HookDLL}
	var modLogBefore int64
	if cfg.EnableMods {
		dlls = append(dlls, modPkg.DLLPath())
		modLogBefore = modPkg.LogSize()
		r.printf("模型注入 %s", modPkg.DLLPath())
		if loader := modPkg.IniLoader(); loader != "" {
			// 这是给「外部 3DMigoto Loader」的约定，不影响直接注入，
			// 但它说明了这份包是为 XXMI 准备的，排障时值得知道。
			r.printf("  d3dx.ini [Loader] loader = %s（仅外部 Loader 使用）", loader)
		}
		if dirs, err := modPkg.Mods(); err == nil {
			r.printf("  mods %d 个", len(dirs))
		}
	} else {
		r.printf("模型注入 关闭（config --srmi ... --enable-mods --save 开启）")
	}

	for _, d := range dlls {
		r.printf("注入 %s", d)
	}
	game := filepath.Join(cfg.GamePath, "StarRail.exe")
	proxyAtLaunch := netenv.Report{}.RefreshProxy()
	gameProc, injections, err := win.Launch(game, dlls, env)
	// 无论成败都先逐条报告：CyreneHook 与 SRMI 的失败含义完全不同，
	// 混成一句「注入失败」就没法归因。
	for _, res := range injections {
		if res.OK {
			r.printf("  注入成功 %s", res.DLL)
		} else {
			r.printf("  注入失败 %s：%s", res.DLL, res.Err)
		}
	}
	if err != nil {
		_ = m.To(lifecycle.StateFailed)
		return fmt.Errorf("启动或注入失败: %w", err)
	}
	r.printf("游戏已启动（PID %d）", gameProc.Pid())
	m.Record(fmt.Sprintf("启动游戏 PID %d", gameProc.Pid()))

	if err := m.To(lifecycle.StateRunning); err != nil {
		return err
	}
	report("running", "游戏已启动，等待客户端连接私服", int(gameProc.Pid()))

	r.printf("")
	r.printf("游戏已启动，等待客户端连接私服。游戏退出后本进程会自动收尾。")
	r.printf("关闭游戏时请从游戏内正常退出，避免存档只写一半。")
	r.printf("")

	done := make(chan struct{})
	go func() { gameProc.Wait(); close(done) }()
	last := r.followPlayer(done, playerLog, serverPID, int(gameProc.Pid()), !serverStarted, proxyAtLaunch, func(c Connection) {
		connection = &c
		report("running", c.Message, int(gameProc.Pid()))
	})
	gameProc.Close()
	if saveErr := saveConnection(last); saveErr != nil {
		r.printf("保存本次连接摘要失败：%v", saveErr)
	}
	if !last.Confirmed {
		r.printf("客户端退出，本次未确认私服连接。最后阶段 [%s]", last.Stage)
	}

	// ---------------- 清理 ----------------
	if err := m.To(lifecycle.StateCleaning); err != nil {
		return err
	}
	report("cleaning", "游戏已退出，正在收尾", 0)
	p.Stop()
	m.Record("代理已停止")

	r.printf("")
	r.printf("游戏已退出，代理已停止。")
	r.printf("统计：redirect %d / passthrough %d / tunnel %d",
		r.redirect.Load(), r.passthrough.Load(), r.tunnel.Load())
	if cfg.EnableMods {
		// 3DMigoto 只在真的初始化时写日志，日志变长就是它跑起来了。
		// 不变说明 d3d11.dll 虽然 LoadLibrary 成功但没接管 D3D11。
		if delta := modPkg.LogSize() - modLogBefore; delta > 0 {
			r.printf("3DMigoto 日志 +%d 字节，注入已生效", delta)
		} else {
			r.printf("3DMigoto 日志未增长：d3d11.dll 可能已加载但未接管 D3D11，见 %s", modPkg.LogPath())
		}
	}
	if serverStarted {
		r.printf("服务端仍在运行（PID 由你控制）。不再需要时执行 `silverwolf-cli stop`。")
	}
	_ = m.To(lifecycle.StateIdle)
	return nil
}

// BuildEnv 生成传给游戏进程的环境变量。
//
// CYRENE_PROXY / CYRENE_WEB_TARGET 是 CyreneHook.dll 的约定；HTTP(S)_PROXY 覆盖
// 基于 libcurl 的代码路径；NO_PROXY 必须包含 loopback —— 否则客户端请求
// 127.0.0.1:21000 上的 gateway 会先发给自己再绕回来，变成 HEAD/405 类错误请求。
// systemProxyWarning 在检测到 Windows 系统代理已开启时返回一句提醒；
// 不阻断启动（用户可以继续，启动器不修改系统代理）。读取失败时不提醒。
func systemProxyWarning(r netenv.Report) string {
	if !r.ProxyOn || r.ProxyUnknown {
		return ""
	}
	addr := strings.TrimSpace(r.ProxyAddr)
	if addr == "" {
		addr = "地址未知"
	}
	return fmt.Sprintf("检测到 Windows 系统代理已开启（%s）：部分游戏流量可能被系统代理 / VPN 接管，导致私服连接失败或进入官服；如遇失败请先关闭系统代理或 VPN（启动器不会修改你的设置）", addr)
}

func BuildEnv(proxyAddr, target, ec2bPath string) map[string]string {
	return map[string]string{
		"CYRENE_PROXY":      proxyAddr,
		"CYRENE_WEB_TARGET": target,
		// CyreneHook 的游戏内中继从该文件读取 2076 字节 Ec2b 密钥（ClientSecretKey）。
		// 不设时中继以“Ec2b key not captured”中止，客户端会退回官服。
		// 4.7.0 不设也能登录；4.8.0 起不设会让中继初始化失败，客户端退回官服。
		"CYRENE_EC2B_FILE": ec2bPath,
		"HTTP_PROXY":       "http://" + proxyAddr,
		"HTTPS_PROXY":      "http://" + proxyAddr,
		// 不将启动器父进程的通用代理设置传给游戏。只覆盖子进程，不改系统设置。
		"ALL_PROXY": "",
		"NO_PROXY":  "127.0.0.1,localhost,::1",
	}
}

// runner 负责输出与计数器。代理事件来自多个 goroutine，必须加锁。
//
// 控制台之外再写一份文本日志：提权后本进程会运行在独立控制台窗口里，
// 用户关掉窗口就丢失全部排障信息。日志是唯一可靠的现场记录。
type runner struct {
	out   io.Writer
	mu    sync.Mutex
	log   *os.File // 请求级 JSONL
	logMu sync.Mutex
	sess  *os.File // 会话级文本
	sessN string

	clientDispatch atomic.Bool
	redirect       atomic.Int64
	passthrough    atomic.Int64
	tunnel         atomic.Int64
}

func (r *runner) printf(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintln(r.out, line)
	if r.sess != nil {
		fmt.Fprintf(r.sess, "%s %s\n", time.Now().Format("15:04:05"), line)
	}
}

// openSessionLog 打开会话文本日志，返回其路径。
func (r *runner) openSessionLog(dir string) (string, error) {
	if dir == "" {
		base, err := config.Dir()
		if err != nil {
			return "", fmt.Errorf("定位日志目录失败: %w", err)
		}
		dir = filepath.Join(base, "logs")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建日志目录失败: %w", err)
	}
	path := filepath.Join(dir, "session-"+time.Now().Format("20060102-150405")+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", fmt.Errorf("打开会话日志失败: %w", err)
	}
	r.mu.Lock()
	r.sess = f
	r.mu.Unlock()
	r.sessN = path
	return path, nil
}

func (r *runner) openLog(dir string) (*os.File, string, error) {
	if dir == "" {
		base, err := config.Dir()
		if err != nil {
			return nil, "", fmt.Errorf("定位日志目录失败: %w", err)
		}
		dir = filepath.Join(base, "logs")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", fmt.Errorf("创建日志目录失败: %w", err)
	}
	path := filepath.Join(dir, "proxy-"+time.Now().Format("20060102")+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, "", fmt.Errorf("打开日志失败: %w", err)
	}
	r.log = f
	return f, path, nil
}

// handleEvent 把一个代理事件同时写进 JSONL 与控制台。
func (r *runner) handleEvent(e patchproxy.Event) {
	switch e.Route {
	case patchproxy.RouteRedirect:
		if e.Method == "GET" && e.Path == "/query_dispatch" && e.Status == 200 {
			r.clientDispatch.Store(true)
		}
		r.redirect.Add(1)
	case patchproxy.RouteTunnel:
		r.tunnel.Add(1)
	default:
		r.passthrough.Add(1)
	}

	if r.log != nil {
		if b, err := json.Marshal(e); err == nil {
			r.logMu.Lock()
			_, _ = r.log.Write(append(b, '\n'))
			r.logMu.Unlock()
		}
	}

	// 请求方法取自客户端，保留 HEAD 探测和正式 GET 的差异。
	r.printf("  %-6s %s %s%s → %s %s %d %dms",
		e.Route, e.Method, e.Host, e.Path, e.Upstream, e.TLS, e.Status, e.DurMS)
}
