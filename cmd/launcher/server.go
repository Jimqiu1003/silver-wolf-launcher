package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"silver-wolf-launcher/internal/session"
	"strconv"
	"strings"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/proc"
)

// ---------------------------------------------------------------- server

func cmdServer(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: silverwolf-cli server list|use <版本>|info|test")
	}
	switch args[0] {
	case "list", "ls":
		return serverList()
	case "use":
		if len(args) < 2 {
			return errors.New("用法: silverwolf-cli server use <版本>，例如 4.6")
		}
		return serverUse(args[1])
	case "test":
		if len(args) != 1 {
			return errors.New("用法: silverwolf-cli server test")
		}
		result, err := session.TestLocalServer(context.Background())
		if err == nil {
			fmt.Println(result)
		}
		return err
	case "info":
		return serverInfo()
	default:
		return fmt.Errorf("未知的 server 子命令: %s", args[0])
	}
}

// sandboxDir 返回服务端所在的父目录，用于枚举所有版本。
func sandboxDir(cfg config.Config) string {
	if strings.TrimSpace(cfg.ServerPath) == "" {
		return ""
	}
	return filepath.Dir(cfg.ServerPath)
}

func serverList() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	sandbox := sandboxDir(cfg)
	if sandbox == "" {
		return errors.New("未设置服务端目录，无法枚举版本")
	}
	servers, err := hsr.FindServers(sandbox)
	if err != nil {
		return err
	}

	fmt.Printf("服务端目录  %s\n\n", sandbox)
	fmt.Printf("    %-24s %-10s %-24s %s\n", "目录", "声明支持", "端口", "数据库")
	for i := len(servers) - 1; i >= 0; i-- { // 高版本在前
		s := servers[i]
		note := ""
		if filepath.Clean(s.Dir) == filepath.Clean(cfg.ServerPath) {
			note = "  ← 当前"
		}
		db, ports := "-", "-"
		if rt, err := s.Runtime(); err == nil {
			ports = fmt.Sprintf("HTTP %d / UDP %d", rt.HTTPPort, rt.GamePort)
			db = rt.DatabaseType
		}
		fmt.Printf("    %-24s %-10s %-24s %s%s\n", s.Name, orDash(s.DeclaredVersion()), ports, db, note)
	}
	return nil
}

// serverUse 切换服务端，并把端口对齐到目标服务端自己的 Config.json。
//
// 对齐端口不是顺手而为：私服会话会按配置里的端口等待就绪，端口一旦不一致，
// 表现就是「服务端没起来」并挂到超时。切换时就对齐，比事后排查便宜得多。
func serverUse(target string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	sandbox := sandboxDir(cfg)
	if sandbox == "" {
		return errors.New("未设置服务端目录，无法枚举版本")
	}
	servers, err := hsr.FindServers(sandbox)
	if err != nil {
		return err
	}

	var picked *hsr.Server
	for i := range servers {
		s := &servers[i]
		// 支持三种写法：完整目录名、去掉前缀的版本号、声明版本前缀
		if strings.EqualFold(s.Name, target) ||
			strings.EqualFold(strings.TrimPrefix(s.Name, "March7thHoney-"), target) ||
			strings.HasPrefix(s.DeclaredVersion(), target) {
			picked = s
			break
		}
	}
	if picked == nil {
		var names []string
		for _, s := range servers {
			names = append(names, strings.TrimPrefix(s.Name, "March7thHoney-"))
		}
		return fmt.Errorf("没有匹配 %q 的服务端。可用: %s", target, strings.Join(names, ", "))
	}

	cfg.ServerPath = filepath.Clean(picked.Dir)
	portsNote := ""
	if rt, err := picked.Runtime(); err == nil {
		if rt.HTTPPort != 0 && rt.HTTPPort != cfg.HTTPPort {
			portsNote += fmt.Sprintf("  HTTP 端口 %d → %d\n", cfg.HTTPPort, rt.HTTPPort)
			cfg.HTTPPort = rt.HTTPPort
		}
		if rt.GamePort != 0 && rt.GamePort != cfg.GamePort {
			portsNote += fmt.Sprintf("  UDP 端口 %d → %d\n", cfg.GamePort, rt.GamePort)
			cfg.GamePort = rt.GamePort
		}
	}

	if err := cfg.Save(); err != nil {
		return err
	}
	fmt.Printf("已切换到 %s\n", picked.Name)
	if portsNote != "" {
		fmt.Printf("端口已按该服务端的 Config.json 对齐:\n%s", portsNote)
	}
	fmt.Printf("客户端声明支持 %s\n", orDash(picked.DeclaredVersion()))
	return nil
}

func serverInfo() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return err
	}
	s := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}

	rt, err := s.Runtime()
	if err != nil {
		return err
	}

	fmt.Printf("服务端      %s\n", s.Dir)
	fmt.Printf("  目录名    %s\n", s.Name)
	fmt.Printf("  程序版本  %s\n", orDash(s.ProductVersion()))
	fmt.Printf("  声明支持  %s\n", orDash(s.DeclaredVersion()))
	fmt.Printf("  监听      %s  UseSSL=%v\n", rt.Address(), rt.UseSSL)
	fmt.Printf("  对外宣告  %s  %s\n", orDash(rt.PublicAddress), loopbackNote(rt))
	fmt.Printf("  游戏端口  %d\n", rt.GamePort)
	fmt.Printf("  服务器    %s / %s\n", orDash(rt.GameServerID), orDash(rt.GameServerName))
	fmt.Printf("  数据库    %s / %s\n", rt.DatabaseType, rt.DatabaseName)
	fmt.Printf("             %s\n", rt.DatabaseDir)
	fmt.Printf("  输出日志  %s\n", hsr.ServerLogPath(cfg.ServerPath))

	if err := rt.CheckPorts(cfg.HTTPPort, cfg.GamePort); err != nil {
		fmt.Printf("\n注意: %v\n", err)
	} else {
		fmt.Printf("\n端口与配置一致（HTTP %d / UDP %d）\n", cfg.HTTPPort, cfg.GamePort)
	}

	if list, _ := proc.FindByName("March7thHoney"); len(list) > 0 {
		fmt.Printf("进程状态  运行中 PID %d\n", list[0].Pid)
	} else {
		fmt.Printf("进程状态  未运行\n")
	}
	return nil
}

func loopbackNote(rt hsr.Runtime) string {
	if rt.LoopbackPublic() {
		return "（loopback，客户端无需改写地址）"
	}
	return "（非 loopback：私服链路要求 127.0.0.1，请改服务端 PublicAddress）"
}

// ---------------------------------------------------------------- logs

func cmdLogs(args []string) error {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	follow := fs.Bool("f", false, "持续跟随输出")
	n := fs.Int("n", 200, "先显示最后几行")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return err
	}
	path := hsr.ServerLogPath(cfg.ServerPath)
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("还没有服务端输出日志（%s）。先用 `silverwolf-cli start --mode private` 启一次", path)
	}

	if !*follow {
		return printTail(path, *n)
	}

	// 跟随模式：先打尾部，再按偏移量续读。服务端是用追加方式写这个文件的。
	if err := printTail(path, *n); err != nil {
		return err
	}
	offset, err := fileSize(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "—— 跟随 %s，Ctrl+C 退出 ——\n", path)
	for {
		time.Sleep(400 * time.Millisecond)
		size, err := fileSize(path)
		if err != nil || size <= offset {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		if _, err := f.Seek(offset, io.SeekStart); err == nil {
			_, _ = io.Copy(os.Stdout, f)
		}
		f.Close()
		offset = size
	}
}

func fileSize(path string) (int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// printTail 打印文件最后 n 行。按字节读全文再切行：服务端日志单次运行不过几百 KB，
// 不值得为它引入环形缓冲。
func printTail(path string, n int) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取日志失败: %w", err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}

	// 服务端输出是 UTF-8；Windows 控制台默认代码页可能不是，显式写字节。
	w := os.Stdout
	for _, l := range lines {
		_, _ = io.WriteString(w, l+"\n")
	}
	return nil
}

// 供上方 status 使用：把版本列表压成一行摘要。
func serverVersionsSummary(cfg config.Config) string {
	sandbox := sandboxDir(cfg)
	if sandbox == "" {
		return "未设置"
	}
	servers, err := hsr.FindServers(sandbox)
	if err != nil {
		return "无"
	}
	var parts []string
	for _, s := range servers {
		v := strings.TrimPrefix(s.Name, "March7thHoney-")
		if filepath.Clean(s.Dir) == filepath.Clean(cfg.ServerPath) {
			v = "*" + v
		}
		parts = append(parts, v)
	}
	return strconv.Itoa(len(servers)) + " 个：" + strings.Join(parts, " / ")
}
