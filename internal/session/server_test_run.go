//go:build windows

package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/proc"
)

// TestLocalServer 只使用已配置的本机服务端，不复用其他进程，不引导首次配置，
// 也不启动客户端。锁一直持有到收尾结束，防止启动会话复用临时进程。
func TestLocalServer(ctx context.Context) (result string, err error) {
	lock, err := AcquireLock()
	if err != nil {
		return "", err
	}
	defer lock.Release()
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	srv, ver, err := testTarget(cfg)
	if err != nil {
		return "", err
	}
	if running, found, err := FindServer(); err != nil {
		return "", err
	} else if found {
		return "", fmt.Errorf("服务端已在运行（PID %d），请先结束当前会话", running.Pid)
	}
	if games, err := proc.FindByName("StarRail"); err != nil {
		return "", err
	} else if len(games) > 0 {
		return "", fmt.Errorf("游戏正在运行，请退出后再测试")
	}
	if err := portOwnerCheck(cfg.HTTPPort, cfg.GamePort, 0, false); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	start := time.Now()
	logPath := hsr.ServerLogPath(srv.Dir)
	boot := newServerTail(logPath)
	cmd, err := srv.Start(hsr.StartOptions{LogPath: logPath, Hidden: true})
	if err != nil {
		return "", err
	}
	pid := cmd.Process.Pid
	// 保留进程句柄，防止 Windows 在收尾期间重用 PID。
	defer cmd.Process.Release()
	defer func() {
		if !proc.Alive(pid) {
			err = errors.Join(err, fmt.Errorf("服务端 PID %d 提前退出，请检查服务端日志", pid))
			result = ""
			return
		}
		mode, stopErr := hsr.StopNonDestructive(pid, 20*time.Second)
		if stopErr != nil {
			err = errors.Join(err, stopErr)
			result = ""
			return
		}
		if err == nil {
			result += fmt.Sprintf(" · 已正常停止 (%s)", mode)
		}
	}()
	const timeout = 4 * time.Minute
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	go watchServer(ctx, pid, cancel)
	if err := hsr.WaitPorts(ctx, cfg.HTTPPort, cfg.GamePort, timeout); err != nil {
		return "", err
	}
	if err := verifyPortOwnership(cfg.HTTPPort, cfg.GamePort, pid); err != nil {
		return "", err
	}
	if err := waitInitialized(ctx, boot); err != nil {
		return "", fmt.Errorf("未确认服务端初始化完成：%w", err)
	}
	if err := hsr.WaitDispatchReady(ctx, cfg.HTTPPort, 2*time.Minute); err != nil {
		return "", fmt.Errorf("本地调度接口未就绪：%w", err)
	}
	if err := verifyPortOwnership(cfg.HTTPPort, cfg.GamePort, pid); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s · TCP %d / UDP %d 归属 PID %d · 初始化与本地调度通过（%.1f 秒）", ver, cfg.HTTPPort, cfg.GamePort, pid, time.Since(start).Seconds()), nil
}

func testTarget(cfg config.Config) (hsr.Server, string, error) {
	srv := hsr.Server{Dir: cfg.ServerPath, Name: filepath.Base(cfg.ServerPath)}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return srv, "", err
	}
	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return srv, "", err
	}
	client, err := hsr.ClientVersion(cfg.GamePath)
	if err != nil {
		return srv, "", err
	}
	ver, err := srv.DeclaredVersionStrict()
	if err != nil {
		return srv, "", err
	}
	if client == "" || srv.ProductVersion() == "" || !hsr.Compatible(client, ver) {
		return srv, "", fmt.Errorf("无法确认客户端 %s 与服务端 %s 兼容", client, ver)
	}
	rt, err := srv.Runtime()
	if err != nil {
		return srv, "", err
	}
	if err := rt.Validate(); err != nil {
		return srv, "", err
	}
	if err := rt.ValidateLoopback(); err != nil {
		return srv, "", err
	}
	return srv, ver, rt.CheckPorts(cfg.HTTPPort, cfg.GamePort)
}
