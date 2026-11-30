package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"silver-wolf-launcher/internal/platform/win"

	"silver-wolf-launcher/internal/components"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/update"
	"silver-wolf-launcher/internal/version"
)

// updateChecker 按组件登记表里的 launcher 条目构造检查器。
//
// 上游仓库不写死在代码里：登记表已经声明了「我们是谁、从哪来」，
// 再从别处重复一遍就会出现两处不一致。
func (l *Launcher) updateChecker() *update.Checker {
	repo := ""
	if m, err := components.Default(); err == nil {
		for _, c := range m.Components {
			if c.ID == "launcher" {
				if r, ok := c.SourceRepo(); ok {
					repo = r
				}
				break
			}
		}
	}

	cache := ""
	if dir, err := config.Dir(); err == nil {
		cache = filepath.Join(dir, "update-check.json")
	}
	return &update.Checker{
		Repo:    repo,
		Current: version.Version,
		Cache:   cache,
		TTL:     6 * time.Hour,
		Trust:   update.DefaultTrust(),
	}
}

// updateStatus 只读缓存，不发起网络请求。
//
// 界面每两秒刷新一次快照，这条路必须是无 I/O 的。
func (l *Launcher) updateStatus() update.Status {
	st := l.updateChecker().Cached()
	// 缓存里存的是「检查那一刻」的结论。当前版本可能已经变了（刚更新过），
	// 所以 Available 必须按现在的版本重算，不能直接沿用。
	st.Current = version.Version
	st.Available = st.Latest != "" && update.Compare(st.Latest, st.Current) > 0
	return st
}

// CheckUpdate 显式检查一次更新（会发网络请求，最长约 10 秒）。
//
// 只做检测：不下载、不替换。下载与替换是独立的、需要用户确认的动作。
func (l *Launcher) CheckUpdate() (update.Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return l.updateChecker().Refresh(ctx), nil
}

// UpdateProgress 是一次下载/替换的结果，供界面展示。
type UpdateProgress struct {
	Version string `json:"version"`
	Stage   string `json:"stage"` // downloaded / applying / error
	Message string `json:"message"`
}

// updatesDir 是暂存目录。
func updatesDir() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "updates"), nil
}

// DownloadUpdate 下载并校验最新版本，解压到暂存目录。
//
// 只做「取到本地并验证」这一步，不替换任何东西。
// 校验和不符、清单缺失、包里没有可执行文件，都会在这里失败。
func (l *Launcher) DownloadUpdate() (UpdateProgress, error) {
	c := l.updateChecker()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	st := c.Status(ctx)
	if st.Error != "" {
		return UpdateProgress{Stage: "error", Message: st.Error}, nil
	}
	if !st.Available || st.Latest == "" {
		return UpdateProgress{Stage: "error", Message: "当前已是最新版本"}, nil
	}

	rel, err := c.ReleaseDetail(ctx, st.Latest)
	if err != nil {
		return UpdateProgress{}, err
	}
	plan, err := update.PlanFrom(rel, st.Latest)
	if err != nil {
		return UpdateProgress{}, err
	}

	dir, err := updatesDir()
	if err != nil {
		return UpdateProgress{}, err
	}
	staged, err := update.Fetch(ctx, c, plan, dir)
	if err != nil {
		return UpdateProgress{}, err
	}
	return UpdateProgress{
		Version: staged.Version,
		Stage:   "downloaded",
		Message: "已下载并校验通过：" + staged.Exe,
	}, nil
}

// ApplyUpdate 用已下载的版本替换当前程序，然后退出。
//
// 替换不可能在本进程内完成（Windows 不允许覆盖运行中的 exe），
// 所以拉起暂存目录里的新版本，由它的 --apply-update 分支在老进程退出后动手。
func (l *Launcher) ApplyUpdate() (UpdateProgress, error) {
	dir, err := updatesDir()
	if err != nil {
		return UpdateProgress{}, err
	}
	target, err := win.ExePath()
	if err != nil {
		return UpdateProgress{}, err
	}

	// 只认「下载并校验完成」的记录，不扫描目录猜版本。
	// 旧实现用 e.Name() > version 的字符串比较，0.9.0 会排在 0.10.0 前面。
	rec, ok, err := update.BestApplicable(dir, version.Version)
	if err != nil {
		return UpdateProgress{}, err
	}
	if !ok {
		return UpdateProgress{}, fmt.Errorf("没有可应用的更新：需要先下载并校验，且版本要高于当前 %s", version.Version)
	}

	// 真实性闸门：没有生产签名公钥时，应用更新整体禁用。
	// 这不是「跳过校验」，而是「这个功能当前不可用」——记录在 Issue #3。
	trust := l.updateChecker().Trust
	if !trust.Configured() {
		return UpdateProgress{}, fmt.Errorf(
			"%w（%s）。\n  下载与校验可用，替换需要先配置发布签名公钥；见 Issue #3",
			update.ErrNoTrustRoot, trust.Note)
	}
	if !rec.Signed {
		return UpdateProgress{}, fmt.Errorf("该下载未通过签名验证，拒绝替换程序")
	}

	// 应用前重新校验暂存产物：下载完成到现在可能已经过了很久
	if err := update.VerifyStaged(rec); err != nil {
		return UpdateProgress{}, err
	}
	ver := rec.Version
	newExe := rec.ExePath

	if err := win.LaunchDetached(newExe, "--apply-update", newExe, target, strconv.Itoa(os.Getpid())); err != nil {
		return UpdateProgress{}, fmt.Errorf("拉起更新程序失败: %w", err)
	}

	// 给界面一点时间收到返回，然后退出——更新程序在等我们退出。
	go func() {
		time.Sleep(1500 * time.Millisecond)
		os.Exit(0)
	}()

	return UpdateProgress{Version: ver, Stage: "applying", Message: "程序即将退出并完成更新"}, nil
}

// RollbackUpdate 用上一版的备份恢复，然后退出。
func (l *Launcher) RollbackUpdate() (UpdateProgress, error) {
	target, err := win.ExePath()
	if err != nil {
		return UpdateProgress{}, err
	}
	newExe := target + ".old"
	if _, err := os.Stat(newExe); err != nil {
		return UpdateProgress{}, fmt.Errorf("没有可回退的旧版本")
	}
	if err := win.LaunchDetached(newExe, "--rollback", target, strconv.Itoa(os.Getpid())); err != nil {
		return UpdateProgress{}, fmt.Errorf("拉起回退程序失败: %w", err)
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		os.Exit(0)
	}()
	return UpdateProgress{Stage: "applying", Message: "程序即将退出并回退上一版"}, nil
}
