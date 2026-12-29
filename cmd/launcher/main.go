// silverwolf-cli 是 Silver Wolf Launcher 的无界面入口。
//
// P1 范围：配置、客户端/服务端探测、进程互斥、服务端起停与就绪等待。
// 不包含：网络重定向、DLL 注入、游戏本体启动（分别属于 P2 / P3）。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/gamelab"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/lifecycle"
	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/session"
	"silver-wolf-launcher/internal/srmi"
	ver "silver-wolf-launcher/internal/version"
)

// 版本号唯一定义在 internal/version，这里只是取个别名。
const version = ver.Version

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--lab-host" {
		if err := gamelab.Host(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 2 {
		usage()
		return
	}

	var err error
	switch os.Args[1] {
	case "lab":
		if len(os.Args) != 4 {
			err = errors.New("lab <game-id> status|select-local|select-live|select-global|import|start|stop|logs|players|launch|mods|close|check|update")
			break
		}
		var game gamelab.Layout
		game, err = gamelab.Resolve(os.Args[2])
		if err != nil {
			break
		}
		if os.Args[3] == "players" {
			var players []gamelab.Player
			players, err = game.Players()
			if err == nil {
				items := 0
				for _, p := range players {
					items += len(p.Items)
				}
				fmt.Printf("存档 %d · 物品条目 %d\n", len(players), items)
			}
		} else if os.Args[3] == "status" {
			st, e := game.Status()
			err = e
			if err == nil {
				err = json.NewEncoder(os.Stdout).Encode(st)
			}
		} else {
			var msg string
			msg, err = game.Action(context.Background(), os.Args[3])
			if err == nil {
				fmt.Println(msg)
			}
		}
	case "status":
		err = cmdStatus()
	case "start":
		err = cmdStart(os.Args[2:])
	case "stop":
		err = cmdStop()
	case "config":
		err = cmdConfig(os.Args[2:])
	case "server":
		err = cmdServer(os.Args[2:])
	case "logs":
		err = cmdLogs(os.Args[2:])
	case "games":
		err = cmdGames(os.Args[2:])
	case "db":
		err = cmdDB(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Printf("Silver Wolf Launcher CLI %s\n", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}

	if err != nil {
		if errors.Is(err, session.ErrRelaunching) {
			// 工作已交给提权进程，当前进程正常退出。
			return
		}
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`Silver Wolf Launcher CLI ` + version + `

用法:
  silverwolf-cli status                 查看客户端、服务端、进程、端口与网络环境
  silverwolf-cli start --mode official  启动官方启动器
  silverwolf-cli start --mode private   起服务端 + 代理 + 注入，并启动游戏
  silverwolf-cli stop                   优雅停止服务端
  silverwolf-cli server list            列出所有服务端版本
  silverwolf-cli server use <版本>      切换服务端（4.6 / 4.7.0 / 目录名）
  silverwolf-cli server test            仅启动本机服务端，验证接口后正常停止
  silverwolf-cli server info            查看当前服务端的运行配置
  silverwolf-cli logs [-f] [-n 200]     查看服务端输出，-f 持续跟随
  silverwolf-cli config [选项]          查看或修改配置
  silverwolf-cli version                显示版本

start --mode private 会依次完成:
  版本闸门 → 起服务端 → 等 TCP/UDP → 起本地 MITM 代理
  → 注入 CyreneHook（开启模型注入时再注入 SRMI 的 d3d11.dll）
  → 启动 StarRail.exe → 等游戏退出 → 停代理

  需要管理员权限（客户端清单要求），未提权时会自动用 UAC 重新拉起自己。
  全程只用 127.0.0.1，不读写 Clash 配置，不改系统代理。
  退出时会打印统计，逐条请求记录在 %AppData%\SilverWolfLauncher\logs\proxy-*.jsonl

config 选项:
  --show              打印当前配置（默认行为）
  --game PATH         设置客户端目录
  --server PATH       设置服务端目录
  --http-port N       设置 dispatch/gateway 端口
  --game-port N       设置游戏 UDP 端口
  --ca DIR            设置根证书目录
  --hook PATH         设置注入 DLL
  --proxy-port N      设置代理端口（0 = 随机）
  --srmi DIR          设置 SRMI / 3DMigoto 根目录
  --enable-mods on|off 是否注入模型
  --save              保存到配置文件
`)
}

// ---------------------------------------------------------------- status

func cmdStatus() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfgPath, _ := config.Path()

	fmt.Printf("Silver Wolf Launcher CLI %s\n", version)
	fmt.Printf("配置        %s\n", cfgPath)

	// 会话状态：与界面共用 session.Active()，避免两边判断不一致
	if st, ok := session.Active(); ok {
		fmt.Printf("会话        %s · %s（PID %d）%s\n", st.Mode, st.Phase, st.PID, st.Message)
	} else {
		fmt.Printf("会话        无\n")
	}

	// 客户端
	clientOK := config.ValidateGame(cfg.GamePath) == nil
	clientVer := ""
	if clientOK {
		clientVer, _ = hsr.ClientVersion(cfg.GamePath)
	}
	fmt.Printf("客户端      %s\n", orDash(cfg.GamePath))
	fmt.Printf("  版本      %s\n", orDash(clientVer))

	// 服务端
	serverOK := config.ValidateServer(cfg.ServerPath) == nil
	serverVer, declared := "", ""
	var srvInfo hsr.Server
	var rtInfo hsr.Runtime
	var portErr error
	if serverOK {
		srvInfo = hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
		serverVer = srvInfo.ProductVersion()
		declared = srvInfo.DeclaredVersion()
		if rt, err := srvInfo.Runtime(); err == nil {
			rtInfo = rt
			portErr = rt.CheckPorts(cfg.HTTPPort, cfg.GamePort)
		}
	}
	fmt.Printf("服务端      %s\n", orDash(cfg.ServerPath))
	fmt.Printf("  版本      %s\n", orDash(serverVer))
	fmt.Printf("  声明支持  %s\n", orDash(declared))
	fmt.Printf("  兼容      %s\n", compatLine(clientVer, declared))
	if rtInfo.HTTPPort != 0 {
		fmt.Printf("  监听      %s  游戏端口 %d\n", rtInfo.Address(), rtInfo.GamePort)
	}
	if portErr != nil {
		fmt.Printf("  端口      与服务端 Config.json 不一致\n")
	}
	fmt.Printf("  可选版本  %s\n", serverVersionsSummary(cfg))

	// 私服链路组件：缺任何一项，start --mode private 都会在 preflight 拦下
	caErr := config.ValidateCA(cfg.CAPath)
	hookErr := config.ValidateHookDLL(cfg.HookDLL)
	fmt.Printf("私服链路\n")
	fmt.Printf("  根证书    %s\n", orDash(cfg.CAPath))
	fmt.Printf("  注入 DLL  %s\n", orDash(cfg.HookDLL))
	if cfg.SRMIDir == "" {
		fmt.Printf("  SRMI      <未设置>\n")
	} else if pkg, err := srmi.Locate(cfg.SRMIDir); err != nil {
		fmt.Printf("  SRMI      %s\n", cfg.SRMIDir)
		fmt.Printf("            不可用: %v\n", err)
	} else {
		mods, _ := pkg.Mods()
		fixes, _ := pkg.ShaderFixes()
		fmt.Printf("  SRMI      %s\n", pkg.Dir)
		fmt.Printf("            mods %d / shaderfixes %d\n", len(mods), len(fixes))
	}
	fmt.Printf("  模型注入  %s\n", onOff(cfg.EnableMods))
	switch {
	case caErr != nil:
		fmt.Printf("  就绪      否 —— %v\n", caErr)
	case hookErr != nil:
		fmt.Printf("  就绪      否 —— %v\n", hookErr)
	default:
		fmt.Printf("  就绪      是\n")
	}

	// 进程
	game, _ := proc.FindByName("StarRail")
	srv, _ := proc.FindByName("March7thHoney")
	hyp, _ := proc.FindByName("HYP")
	fmt.Printf("进程\n")
	fmt.Printf("  StarRail        %s\n", pids(game))
	fmt.Printf("  March7thHoney   %s\n", pids(srv))
	fmt.Printf("  米哈游启动器    %s\n", pids(hyp))

	// 端口
	fmt.Printf("端口\n")
	fmt.Printf("  TCP %-6d     %s\n", cfg.HTTPPort, openClosed(hsr.TCPOpen(cfg.HTTPPort, 500*time.Millisecond)))
	fmt.Printf("  UDP %-6d     %s\n", cfg.GamePort, openClosed(hsr.UDPListening(cfg.GamePort)))

	// 网络环境。TUN 模式的代理客户端会在网络层抢走公网流量，系统代理则接管
	// 遵守它的应用；两种情况下「改 hosts / 改 WinHTTP」这类手段的效力都不同。
	// 报出来，是为了让排障从「看见事实」开始，而不是从「猜」开始。
	env := netenv.Detect()
	fmt.Printf("网络环境\n")
	for _, note := range env.Notes() {
		fmt.Printf("  %s\n", note)
	}
	// 固有约束，与上面的环境无关：M7H 的 dispatch/gateway 都在 127.0.0.1。
	fmt.Printf("  私服链路        只用 loopback 字面量，出口不经代理\n")

	if !clientOK || !serverOK {
		fmt.Println()
		fmt.Println("提示: 路径未就绪，用 `silverwolf-cli config --game ... --server ... --save` 指定")
	}
	if caErr != nil || hookErr != nil {
		fmt.Println("提示: 私服链路组件未就绪，用 `silverwolf-cli config --ca ... --hook ... --save` 指定")
	}
	if portErr != nil {
		fmt.Println()
		fmt.Println("提示: 端口不一致，启动会挂到超时。")
		fmt.Printf("      %v\n", portErr)
	}
	return nil
}

func compatLine(client, server string) string {
	if client == "" || server == "" {
		return "无法判断（缺版本）"
	}
	if hsr.Compatible(client, server) {
		return "是（" + hsr.Major(client) + " 线）"
	}
	return fmt.Sprintf("否（客户端 %s vs 服务端 %s）", hsr.Major(client), hsr.Major(server))
}

func pids(list []proc.Info) string {
	if len(list) == 0 {
		return "未运行"
	}
	var parts []string
	for _, p := range list {
		parts = append(parts, strconv.Itoa(p.Pid))
	}
	return "运行中 PID " + strings.Join(parts, ", ")
}

func openClosed(open bool) string {
	if open {
		return "监听中"
	}
	return "未监听"
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "<未设置>"
	}
	return s
}

func onOff(v bool) string {
	if v {
		return "开"
	}
	return "关"
}

// ---------------------------------------------------------------- start

func cmdStart(args []string) error {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	mode := fs.String("mode", "", "official 或 private")
	timeout := fs.Duration("timeout", 5*time.Minute, "等待服务端就绪的最长时间")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *mode == "" {
		return errors.New("必须指定 --mode official|private")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	m := lifecycle.New()

	// 互斥：任何模式下都不允许已有游戏在跑
	game, _ := proc.FindByName("StarRail")
	if len(game) > 0 {
		return fmt.Errorf("StarRail.exe 已在运行（PID %d）。同一客户端只能有一个实例，请先退出游戏", game[0].Pid)
	}

	switch *mode {
	case string(lifecycle.ModeOfficial):
		if err := m.Begin(lifecycle.ModeOfficial); err != nil {
			return err
		}
		if err := m.To(lifecycle.StateStarting); err != nil {
			return err
		}
		return startOfficial(cfg, m)
	case string(lifecycle.ModePrivate):
		// 私服会话的状态机由 session 包自己持有：它同时管服务端、代理、
		// 注入与游戏生命周期，这里只负责转发参数。
		return session.StartPrivate(session.PrivateOptions{
			Cfg:     cfg,
			Timeout: *timeout,
		})
	default:
		return fmt.Errorf("未知模式: %s", *mode)
	}
}

func startOfficial(cfg config.Config, m *lifecycle.Machine) error {
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return fmt.Errorf("客户端未就绪: %w", err)
	}
	launcher := filepath.Join(filepath.Dir(filepath.Dir(cfg.GamePath)), "launcher.exe")
	if _, err := os.Stat(launcher); err != nil {
		return fmt.Errorf("找不到官方启动器: %s", launcher)
	}
	cmd := exec.Command(launcher)
	cmd.Dir = filepath.Dir(launcher)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动官方启动器失败: %w", err)
	}
	go cmd.Wait()
	m.Record("打开 miHoYo Launcher")

	if err := m.To(lifecycle.StateRunning); err != nil {
		return err
	}

	fmt.Println("已请求启动 miHoYo Launcher。")
	fmt.Println("官方模式不做任何代理或注入改动。")

	// launcher.exe 只是引导器：把窗口交给 HYP.exe 后立刻退出，
	// 因此不能靠它的退出状态判断成败。
	time.Sleep(2 * time.Second)
	if hyp, _ := proc.FindByName("HYP"); len(hyp) > 0 {
		fmt.Printf("米哈游启动器已就绪（HYP.exe PID %d）。请在窗口里点「开始游戏」。\n", hyp[0].Pid)
	} else {
		fmt.Println("未检测到 HYP.exe；若窗口没出现，请手动打开 miHoYo Launcher。")
	}
	return nil
}

// ---------------------------------------------------------------- stop

func cmdStop() error {
	list, err := proc.FindByName("March7thHoney")
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Println("服务端未在运行。")
		return nil
	}
	for _, p := range list {
		fmt.Printf("请求停止 PID %d ...\n", p.Pid)
		mode, err := hsr.StopGraceful(p.Pid, 20*time.Second)
		if err != nil {
			return err
		}
		// 必须把实际用到的那一级和它的代价说清楚：强制结束会丢最近 5 分钟的进度，
		// 只打一句「已退出」是在替用户隐瞒风险。
		fmt.Printf("PID %d 已退出（%s）\n", p.Pid, mode.Describe())
	}
	return nil
}

// ---------------------------------------------------------------- config

func cmdConfig(args []string) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	show := fs.Bool("show", false, "打印当前配置")
	game := fs.String("game", "", "客户端目录")
	server := fs.String("server", "", "服务端目录")
	httpPort := fs.Int("http-port", 0, "dispatch/gateway 端口")
	gamePort := fs.Int("game-port", 0, "游戏 UDP 端口")
	caPath := fs.String("ca", "", "根证书目录（含 cyrene-ca.pem 与 cyrene-ca-key.pem）")
	hookDLL := fs.String("hook", "", "注入用的网络重定向 DLL")
	proxyPort := fs.Int("proxy-port", 0, "本地代理端口，0 表示随机")
	srmiDir := fs.String("srmi", "", "SRMI / 3DMigoto 根目录（含 d3d11.dll 与 d3dx.ini）")
	enableMods := fs.String("enable-mods", "", "是否注入模型：on / off")
	save := fs.Bool("save", false, "保存到配置文件")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	changed := false
	if *game != "" {
		if err := config.ValidateGame(*game); err != nil {
			return err
		}
		cfg.GamePath = filepath.Clean(*game)
		changed = true
	}
	if *server != "" {
		if err := config.ValidateServer(*server); err != nil {
			return err
		}
		cfg.ServerPath = filepath.Clean(*server)
		changed = true
	}
	if *httpPort != 0 {
		cfg.HTTPPort = *httpPort
		changed = true
	}
	if *gamePort != 0 {
		cfg.GamePort = *gamePort
		changed = true
	}
	if *caPath != "" {
		if err := config.ValidateCA(*caPath); err != nil {
			return err
		}
		cfg.CAPath = filepath.Clean(*caPath)
		changed = true
	}
	if *hookDLL != "" {
		if err := config.ValidateHookDLL(*hookDLL); err != nil {
			return err
		}
		cfg.HookDLL = filepath.Clean(*hookDLL)
		changed = true
	}
	if *proxyPort != 0 {
		cfg.ProxyPort = *proxyPort
		changed = true
	}
	if *srmiDir != "" {
		if _, err := srmi.Locate(*srmiDir); err != nil {
			return err
		}
		cfg.SRMIDir = filepath.Clean(*srmiDir)
		changed = true
	}
	switch strings.ToLower(*enableMods) {
	case "on", "true", "1":
		if _, err := srmi.Locate(cfg.SRMIDir); err != nil {
			return fmt.Errorf("开启模型注入前需先设置 SRMI 目录: %w", err)
		}
		cfg.EnableMods = true
		changed = true
	case "off", "false", "0":
		cfg.EnableMods = false
		changed = true
	case "":
		// 不改
	default:
		return fmt.Errorf("--enable-mods 只接受 on/off，收到 %q", *enableMods)
	}

	if *save {
		if err := cfg.Save(); err != nil {
			return err
		}
		path, _ := config.Path()
		fmt.Printf("已保存: %s\n\n", path)
	} else if changed {
		fmt.Println("（未加 --save，改动不会写入配置文件）")
		fmt.Println()
	}

	if *show || changed || !*save {
		path, _ := config.Path()
		fmt.Printf("配置文件  %s\n", path)
		fmt.Printf("客户端    %s\n", orDash(cfg.GamePath))
		fmt.Printf("服务端    %s\n", orDash(cfg.ServerPath))
		fmt.Printf("HTTP 端口 %d\n", cfg.HTTPPort)
		fmt.Printf("UDP 端口  %d\n", cfg.GamePort)
		fmt.Printf("根证书    %s\n", orDash(cfg.CAPath))
		fmt.Printf("注入 DLL  %s\n", orDash(cfg.HookDLL))
		if cfg.SRMIDir == "" {
			fmt.Printf("SRMI      <未设置>\n")
		} else if pkg, err := srmi.Locate(cfg.SRMIDir); err != nil {
			fmt.Printf("SRMI      %s（不可用：%v）\n", cfg.SRMIDir, err)
		} else {
			mods, _ := pkg.Mods()
			fmt.Printf("SRMI      %s（mods %d 个）\n", pkg.Dir, len(mods))
		}
		fmt.Printf("模型注入  %s\n", onOff(cfg.EnableMods))
		fmt.Printf("代理端口  %s\n", func() string {
			if cfg.ProxyPort == 0 {
				return "随机"
			}
			return strconv.Itoa(cfg.ProxyPort)
		}())
	}
	return nil
}
