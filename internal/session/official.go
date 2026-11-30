//go:build windows

// 官方模式也走「会话进程」，理由与私服相同：
//   - 两个模式必须互斥，而互斥靠的是同一把会话锁，锁必须由会话进程持有
//   - 界面要显示 Running.Session，需要一个能活到游戏退出的进程来写状态
//
// 如果让界面自己持锁，界面一关锁就没了，游戏还在跑却能被再启动一次。
package session

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/lifecycle"
	"silver-wolf-launcher/internal/proc"
)

// OfficialOptions 是一次官方模式会话的输入。
type OfficialOptions struct {
	Cfg config.Config
	Out io.Writer
}

// StartOfficial 打开官方启动器并持有会话锁，直到启动器与游戏都退出。
//
// 官方模式不注入、不改代理、不装证书，只负责「把官方启动器打开」并占用会话。
func StartOfficial(o OfficialOptions) (err error) {
	out := o.Out
	if out == nil {
		out = os.Stdout
	}
	cfg := o.Cfg

	if err := config.ValidateGame(cfg.GamePath); err != nil {
		return fmt.Errorf("客户端未就绪: %w", err)
	}
	// 与私服互斥：同一份客户端只能有一个 StarRail.exe。
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		return fmt.Errorf("StarRail.exe 已在运行（PID %d），请先退出游戏", g[0].Pid)
	}

	launcher := filepath.Join(filepath.Dir(filepath.Dir(cfg.GamePath)), "launcher.exe")
	if _, statErr := os.Stat(launcher); statErr != nil {
		return fmt.Errorf("找不到官方启动器: %s", launcher)
	}

	lock, lockErr := AcquireLock()
	if lockErr != nil {
		return lockErr
	}
	defer lock.Release()

	self := os.Getpid()
	report := func(phase, msg string, gamePID int) {
		_ = WriteStatus(Status{
			Mode: string(lifecycle.ModeOfficial), Phase: phase,
			PID: self, Message: msg, GamePID: gamePID,
		})
	}
	defer func() {
		if err != nil {
			report("failed", err.Error(), 0)
			return
		}
		_ = ClearStatus()
	}()

	report("starting", "正在打开官方启动器", 0)

	cmd := exec.Command(launcher)
	cmd.Dir = filepath.Dir(launcher)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动官方启动器失败: %w", err)
	}
	fmt.Fprintf(out, "官方启动器已打开（PID %d）：%s\n", cmd.Process.Pid, launcher)
	report("running", "官方启动器已打开", 0)

	_, _ = cmd.Process.Wait()

	// 启动器退出不代表游戏退出（有时点完「开始游戏」就关掉窗口）。
	// 继续持有会话，直到 StarRail.exe 也消失。
	for {
		if g, _ := proc.FindByName("StarRail"); len(g) == 0 {
			break
		}
		report("running", "官方启动器已关闭，游戏仍在运行", 0)
		time.Sleep(2 * time.Second)
	}

	report("cleaning", "官方模式结束", 0)
	fmt.Fprintln(out, "官方模式会话结束。")
	return nil
}
