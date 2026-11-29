// silverwolf-cli 是 Silver Wolf Launcher 的无界面入口。
//
// P1 范围：配置、客户端/服务端探测、进程互斥、服务端起停与就绪等待。
// 不包含：网络重定向、DLL 注入、游戏本体启动（分别属于 P2 / P3）。
package main

import (
	"context"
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
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/lifecycle"
	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/proc"
)

const version = "0.2.0-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		return
	}

	var err error
	switch os.Args[1] {
	case "status":
		err = cmdStatus()
	case "start":
		err = cmdStart(os.Args[2:])
	case "stop":
		err = cmdStop()
	case "config":
		err = cmdConfig(os.Args[2:])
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
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`Silver Wolf Launcher CLI ` + version + `

用法:
  silverwolf-cli status                 查看客户端、服务端、进程与端口状态
  silverwolf-cli start --mode official  启动官方启动器
  silverwolf-cli start --mode private   启动服务端并等待端口就绪
  silverwolf-cli stop                   优雅停止服务端
  silverwolf-cli config [选项]          查看或修改配置
  silverwolf-cli version                显示版本

config 选项:
  --show              打印当前配置（默认行为）
  --game PATH         设置客户端目录
  --server PATH       设置服务端目录
  --http-port N       设置 dispatch/gateway 端口
  --game-port N       设置游戏 UDP 端口
  --save              保存到配置文件

说明:
  P1 只做到"服务端就绪"。游戏本体启动依赖 DLL 注入与网络重定向，
  分别在 P3 / P2 接入，本版本不会启动 StarRail.exe。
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
	if serverOK {
		s := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
		serverVer = s.ProductVersion()
		declared = s.DeclaredVersion()
	}
	fmt.Printf("服务端      %s\n", orDash(cfg.ServerPath))
	fmt.Printf("  版本      %s\n", orDash(serverVer))
	fmt.Printf("  声明支持  %s\n", orDash(declared))
	fmt.Printf("  兼容      %s\n", compatLine(clientVer, declared))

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
		if err := m.Begin(lifecycle.ModePrivate); err != nil {
			return err
		}
		if err := m.To(lifecycle.StateStarting); err != nil {
			return err
		}
		return startPrivate(cfg, m, *timeout)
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

func startPrivate(cfg config.Config, m *lifecycle.Machine, timeout time.Duration) error {
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return fmt.Errorf("服务端未就绪: %w", err)
	}

	// 版本闸门
	clientVer := ""
	if config.ValidateGame(cfg.GamePath) == nil {
		clientVer, _ = hsr.ClientVersion(cfg.GamePath)
	}
	s := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
	declared := s.DeclaredVersion()
	if clientVer != "" && declared != "" && !hsr.Compatible(clientVer, declared) {
		return fmt.Errorf("版本不匹配：客户端 %s，服务端声明 %s。请先对齐版本再启动",
			clientVer, declared)
	}

	// 已有服务端在跑则直接复用
	existing, _ := proc.FindByName("March7thHoney")
	if len(existing) > 0 {
		fmt.Printf("服务端已在运行（PID %d），跳过启动\n", existing[0].Pid)
		m.Record(fmt.Sprintf("复用已运行的服务端 PID %d", existing[0].Pid))
	} else {
		logPath := cliLogPath(cfg.ServerPath)
		cmd, err := s.Start(hsr.StartOptions{LogPath: logPath})
		if err != nil {
			_ = m.To(lifecycle.StateFailed)
			return err
		}
		pid := cmd.Process.Pid
		go cmd.Wait()
		m.Record(fmt.Sprintf("启动服务端 PID %d", pid))
		fmt.Printf("已启动服务端（PID %d）\n", pid)
		fmt.Printf("  CLI 捕获输出  %s\n", logPath)
		fmt.Printf("  服务端自身日志 %s\n", filepath.Join(cfg.ServerPath, "Config", "Logs"))
	}

	// 等端口
	ctx := context.Background()
	fmt.Printf("等待端口就绪（最多 %s）...\n", timeout)
	if err := hsr.WaitTCP(ctx, cfg.HTTPPort, timeout); err != nil {
		_ = m.To(lifecycle.StateFailed)
		return err
	}
	m.Record(fmt.Sprintf("TCP %d 就绪", cfg.HTTPPort))
	if err := hsr.WaitUDP(ctx, cfg.GamePort, timeout); err != nil {
		_ = m.To(lifecycle.StateFailed)
		return err
	}
	m.Record(fmt.Sprintf("UDP %d 就绪", cfg.GamePort))

	if err := m.To(lifecycle.StateRunning); err != nil {
		return err
	}

	fmt.Println()
	fmt.Println("服务端就绪：")
	fmt.Printf("  TCP 127.0.0.1:%-6d 监听中\n", cfg.HTTPPort)
	fmt.Printf("  UDP 127.0.0.1:%-6d 监听中\n", cfg.GamePort)
	fmt.Println()
	fmt.Println("P1 到此为止：游戏本体启动需要 DLL 注入（P3）与网络重定向（P2），本版本不会启动 StarRail.exe。")
	fmt.Println("现在可以手动用官方客户端验证 dispatch 是否可达，或用 curl 检查:")
	fmt.Printf("  curl \"http://127.0.0.1:%d/query_dispatch?version=CNPRODWin%s&language_type=3&platform_type=3&channel_id=1&sub_channel_id=1&is_new_format=1\"\n",
		cfg.HTTPPort, declared)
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
		if err := hsr.StopGraceful(p.Pid, 20*time.Second); err != nil {
			return err
		}
		fmt.Printf("PID %d 已退出\n", p.Pid)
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
	}
	return nil
}

// cliLogPath 返回 CLI 捕获服务端输出的日志路径。
//
// 必须避开服务端的 Config/Logs：服务端启动时会把那个目录打包成 zip，
// 父进程持有其中文件的句柄会导致它 IOException 退出。
func cliLogPath(serverDir string) string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = serverDir
	}
	return filepath.Join(base, "SilverWolfLauncher", "logs", "server.log")
}
