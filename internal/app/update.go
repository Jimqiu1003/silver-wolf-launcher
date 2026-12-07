package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/session"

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

// UpdateDownloadState 是一次下载的实时进度。
//
// Stage 只有两个值：downloading（在收字节）与 verifying（字节收完了，
// 正在验签与解压）。后者不报百分比——这一步没有可细分的进度，
// 给一个假的百分比反而会让界面在 99% 停住不动。
type UpdateDownloadState struct {
	Stage string `json:"stage"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// setDownloadState 写入进度；传 nil 表示结束（成功或失败都清）。
func (l *Launcher) setDownloadState(st *UpdateDownloadState) {
	l.updMu.Lock()
	defer l.updMu.Unlock()
	l.upd = st
}

// downloadState 返回进度副本，避免调用方拿着指针读到一个正在被改的结构。
func (l *Launcher) downloadState() *UpdateDownloadState {
	l.updMu.Lock()
	defer l.updMu.Unlock()
	if l.upd == nil {
		return nil
	}
	cp := *l.upd
	return &cp
}

// DownloadUpdate 下载并校验最新版本，解压到暂存目录。
//
// 只做「取到本地并验证」这一步，不替换任何东西。
// 校验和不符、清单缺失、包里没有可执行文件，都会在这里失败。
//
// 超时策略是**停滞超时**而不是总时长：13 MB 的包在 100 KB/s 下要两分多钟，
// 固定 5 分钟总超时会让慢网在最后几百 KB 失败（0.9.9 实测过一次）。
// 只要还在收字节就一直等，连续 downloadStallTimeout 没有进展才放弃。
func (l *Launcher) DownloadUpdate() (UpdateProgress, error) {
	c := l.updateChecker()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stall := time.AfterFunc(downloadStallTimeout, cancel)
	defer stall.Stop()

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
	// 先看发布里有没有签名清单，再花几分钟下载：缺清单的包下载完也过不了闸门。
	if err := requireSignaturePlan(c.Trust, plan); err != nil {
		return UpdateProgress{}, err
	}

	dir, err := updatesDir()
	if err != nil {
		return UpdateProgress{}, err
	}
	l.setDownloadState(&UpdateDownloadState{Stage: "downloading"})
	defer l.setDownloadState(nil)

	staged, err := update.FetchWith(ctx, c, plan, dir, update.FetchOptions{
		Progress: func(done, total int64) {
			stall.Reset(downloadStallTimeout)
			stage := "downloading"
			// 字节收完后还有验签与解压：这一步没有可细分的进度，
			// 只报阶段，不报百分比。
			if total > 0 && done >= total {
				stage = "verifying"
			}
			l.setDownloadState(&UpdateDownloadState{Stage: stage, Done: done, Total: total})
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return UpdateProgress{}, fmt.Errorf(
				"下载停滞超过 %s，已放弃这次更新；网络恢复后重试即可，暂存目录不会留下半成品",
				downloadStallTimeout)
		}
		return UpdateProgress{}, err
	}
	return UpdateProgress{
		Version: staged.Version,
		Stage:   "downloaded",
		Message: "已下载并校验通过：" + staged.Exe,
	}, nil
}

// downloadStallTimeout 是「多久没有任何字节进展就放弃」。
//
// 取值兼顾两件事：慢网（100 KB/s 下每块都有 64 KiB 回调，远小于 90 秒）
// 与解压阶段（解压期间没有进度回调，512 MB 上限在慢盘上也要留出余量）。
const downloadStallTimeout = 90 * time.Second

// readStagedUpdate 找出「比当前版本新、且已校验」的下载记录。
//
// 没有就返回 nil：界面据此保持「应用并重启」禁用。
// 判定与 ApplyUpdate 用的是同一个 update.BestApplicable，不另立一套规则——
// 否则会出现「按钮可点、点了却被后端拒绝」的不一致。
func readStagedUpdate(dir, current string) *StagedUpdate {
	rec, ok, err := update.BestApplicable(dir, current)
	if err != nil || !ok {
		return nil
	}
	return &StagedUpdate{Version: rec.Version, Signed: rec.Signed, Verified: rec.Verified}
}

// hasRollbackBackup 判断程序旁边是否有上一版（<exe>.old）。
//
// 只读一次 stat，不读文件内容；快照每两秒跑一次，代价可以忽略。
func hasRollbackBackup() bool {
	exe, err := win.ExePath()
	if err != nil {
		return false
	}
	_, err = os.Stat(exe + ".old")
	return err == nil
}

// requireSignaturePlan 在配置了信任根时要求发布必须带签名清单。
//
// 这是「下载前」的闸门，和 Fetch 里的校验互补：
// 发布缺清单时不必先下 13 MB 再失败。
func requireSignaturePlan(trust update.Trust, plan update.Plan) error {
	if !trust.Configured() {
		return nil
	}
	if plan.ManifestURL == "" || plan.SignatureURL == "" {
		return fmt.Errorf("发布缺少 manifest.json / manifest.sig：客户端已内置发布公钥，无法验证真实性的包不下载")
	}
	return nil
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
	if err := guardDangerousFileOp(); err != nil {
		return UpdateProgress{}, err
	}

	// 拿跨进程更新锁：两个窗口同时点「应用」时只允许一个继续
	lock, err := win.AcquireUpdateLock(dir)
	if err != nil {
		return UpdateProgress{}, err
	}
	defer lock.Release()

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

	// 真实性闸门：没有可用的生产公钥时，应用更新整体禁用。
	// 公钥已随发布版本内置，这条只在二进制被改坏（公钥格式非法）时触发。
	trust := l.updateChecker().Trust
	if !trust.Configured() {
		return UpdateProgress{}, fmt.Errorf(
			"%w（%s）。\n  这是构建配置问题：正式发布的二进制必须内置有效的发布公钥",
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
	dir, err := updatesDir()
	if err != nil {
		return UpdateProgress{}, err
	}
	if err := guardDangerousFileOp(); err != nil {
		return UpdateProgress{}, err
	}
	lock, lockErr := win.AcquireUpdateLock(dir)
	if lockErr != nil {
		return UpdateProgress{}, lockErr
	}
	defer lock.Release()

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

// guardDangerousFileOp 是替换 / 回滚前的统一闸门。
//
// 三条独立理由，任一成立即拒绝：
//  1. 有活动会话（游戏或服务端在跑）
//  2. 会话状态读不出来（未知 → 保守拒绝，不当成空闲）
//  3. 另一次更新正在进行（跨进程锁）
//
// 这里是**后端**执行，不只是界面把按钮禁掉——按钮禁用只是提示，
// 真正拦住危险操作的是这段代码。
func guardDangerousFileOp() error {
	st, state, err := session.Probe()
	return decideUpdateGate(state, st, err)
}

// decideUpdateGate 是闸门的纯判定，便于单测覆盖三种状态。
func decideUpdateGate(state session.State, st session.Status, stateErr error) error {
	switch state {
	case session.StateActive:
		return fmt.Errorf(
			"有会话正在运行（%s · %s，PID %d），请先结束会话再替换程序",
			st.Mode, st.Phase, st.PID)
	case session.StateUnknown:
		// 读不出来就说读不出来，不猜成「没有会话」
		if stateErr != nil {
			return fmt.Errorf("无法确定当前会话状态，为安全起见拒绝替换程序: %w", stateErr)
		}
		return fmt.Errorf("当前会话状态未知，为安全起见拒绝替换程序")
	}
	return nil
}

// copyExecutable 复制自身到另一个位置（用于准备回退进程）。
func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
