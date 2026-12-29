package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/components"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/session"
	"silver-wolf-launcher/internal/update"
	"silver-wolf-launcher/internal/version"
)

// 服务端（March7thHoney）正式服更新。
//
// 流程与启动器自更新并列但分开：上游没有签名清单，校验依赖 GitHub Releases
// 的资产摘要（见 internal/update/prod.go）。这里只负责：
//   - 把「上游最新正式服 / 当前配置指向的版本」做成可缓存的状态给界面；
//   - 用户点击后下载、校验、解压到 <Sandbox>/March7thHoney-<ver>，再切换配置；
//   - 用与手动切换相同的闸门挡住运行中的服务端 / 游戏 / 会话。

// TestLocalServer 与安装服务端互斥，整个测试不启动游戏。
func (l *Launcher) TestLocalServer() (string, error) {
	if !l.srvUpdateMu.TryLock() {
		return "", fmt.Errorf("正在更新或测试服务端")
	}
	defer l.srvUpdateMu.Unlock()
	result, err := session.TestLocalServer(context.Background())
	if err == nil {
		l.recordOperation(OpKindServerTest, hsradapter.GameID, result)
	}
	return result, err
}

// ServerUpdateStatus 是服务端更新检查的结果，也是缓存文件的内容。
type ServerUpdateStatus struct {
	CheckedAt time.Time `json:"checkedAt"`
	Current   string    `json:"current"`
	Latest    string    `json:"latest"`
	Tag       string    `json:"tag"`
	Available bool      `json:"available"`
	Installed bool      `json:"installed"`
	URL       string    `json:"url"`
	Notes     string    `json:"notes"`
	Published time.Time `json:"published"`
	AssetName string    `json:"assetName"`
	AssetURL  string    `json:"assetUrl"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Error     string    `json:"error"`
}

// ServerUpdateProgress 是下载 / 安装服务端更新的结果，形状与 UpdateProgress 一致。
type ServerUpdateProgress struct {
	Version string `json:"version"`
	Stage   string `json:"stage"` // downloading / verifying / extracting / switching / done
	Message string `json:"message"`
}

// serverUpdateGate 允许测试替换运行状态闸门（真实环境检查会话、进程）。
var serverUpdateGate = guardServerUpdateGate

const serverUpdateRepoID = "server"

// serverUpdateRepo 从组件登记表取服务端仓库。登记表是唯一来源，不重复写死。
func serverUpdateRepo() string {
	m, err := components.Default()
	if err != nil {
		return ""
	}
	for _, c := range m.Components {
		if c.ID == serverUpdateRepoID {
			if repo, ok := c.SourceRepo(); ok {
				return repo
			}
			return ""
		}
	}
	return ""
}

func (l *Launcher) serverUpdateChecker() *update.Checker {
	return &update.Checker{
		Repo:    serverUpdateRepo(),
		Current: version.Version,
		APIBase: l.srvAPIBase,
	}
}

func serverUpdateCachePath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "server-update.json"), nil
}

func readServerUpdateCache() (ServerUpdateStatus, error) {
	path, err := serverUpdateCachePath()
	if err != nil {
		return ServerUpdateStatus{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ServerUpdateStatus{}, err
	}
	var st ServerUpdateStatus
	if err := json.Unmarshal(data, &st); err != nil {
		return ServerUpdateStatus{}, err
	}
	return st, nil
}

func writeServerUpdateCache(st ServerUpdateStatus) error {
	path, err := serverUpdateCachePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

// installedServerVersion 取一个服务端目录对应的游戏版本号。
//
// 优先读 Hotfix.json 的声明（服务端启动过才有）；没启动过的新目录按
// March7thHoney-<ver> 命名约定取版本。两者都取不到返回空串，不猜。
func installedServerVersion(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	s := hsr.Server{Dir: dir, Name: filepath.Base(dir)}
	if v, err := s.DeclaredVersionStrict(); err == nil && update.IsVersionNumber(v) {
		return v
	}
	name := strings.TrimPrefix(filepath.Base(filepath.Clean(dir)), "March7thHoney-")
	if update.IsVersionNumber(name) {
		return name
	}
	return ""
}

// serverUpdateTargetDir 返回安装目标版本目录（尚未安装时也可算出路径）。
func serverUpdateTargetDir(sandbox, version string) string {
	return filepath.Join(sandbox, "March7thHoney-"+version)
}

func serverExeExists(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "March7thHoney.exe"))
	return err == nil && info.Mode().IsRegular()
}

// serverUpdateStatus 只读缓存，不发起网络请求（快照每两秒调用一次）。
//
// Current / Available / Installed 按「此刻的配置与磁盘」重算，不沿用检查那一刻的结论：
// 刚切换过版本或刚装完目标目录后，界面必须立刻反映新状态。
func (l *Launcher) serverUpdateStatus() ServerUpdateStatus {
	st, err := readServerUpdateCache()
	if err != nil {
		st = ServerUpdateStatus{}
	}
	cfg, cfgErr := config.Load()
	if cfgErr != nil {
		return st
	}
	st.Current = installedServerVersion(cfg.ServerPath)
	st.Available = serverUpdateAvailable(st.Latest, st.Current)
	if strings.TrimSpace(st.Latest) != "" && cfgErr == nil && strings.TrimSpace(cfg.ServerPath) != "" {
		sandbox := filepath.Dir(cfg.ServerPath)
		st.Installed = serverExeExists(serverUpdateTargetDir(sandbox, st.Latest))
	}
	return st
}

func serverUpdateAvailable(latest, current string) bool {
	if strings.TrimSpace(latest) == "" {
		return false
	}
	if strings.TrimSpace(current) == "" {
		return true // 读不到本地版本时允许重新安装，不假装「已是最新」
	}
	return update.Compare(latest, current) > 0
}

// CheckServerUpdate 显式检查一次上游最新正式服发布（会联网，最长约 25 秒）。
//
// 查询失败不丢弃上次成功结论，只写入 Error；与启动器自更新的缓存策略一致。
func (l *Launcher) CheckServerUpdate() (ServerUpdateStatus, error) {
	cfg, err := config.Load()
	if err != nil {
		return ServerUpdateStatus{}, err
	}
	c := l.serverUpdateChecker()
	if c.Repo == "" {
		return ServerUpdateStatus{}, fmt.Errorf("组件登记表里没有服务端上游仓库")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	rel, fetchErr := c.LatestProd(ctx, c.Repo)

	prev, _ := readServerUpdateCache()
	st := prev
	if fetchErr != nil {
		st.Error = fetchErr.Error()
		st.CheckedAt = time.Now()
	} else {
		st = ServerUpdateStatus{
			CheckedAt: time.Now(),
			Latest:    rel.Version,
			Tag:       rel.Tag,
			URL:       rel.URL,
			Notes:     rel.Notes,
			Published: rel.Published,
			AssetName: rel.AssetName,
			AssetURL:  rel.AssetURL,
			Size:      rel.Size,
			SHA256:    rel.SHA256,
		}
	}
	st.Current = installedServerVersion(cfg.ServerPath)
	st.Available = serverUpdateAvailable(st.Latest, st.Current)
	st.Installed = false
	if st.Latest != "" && strings.TrimSpace(cfg.ServerPath) != "" {
		st.Installed = serverExeExists(serverUpdateTargetDir(filepath.Dir(cfg.ServerPath), st.Latest))
	}
	_ = writeServerUpdateCache(st)
	return st, nil
}

// setServerUpdateState 写入服务端更新的字节进度；nil 表示结束。
func (l *Launcher) setServerUpdateState(st *UpdateDownloadState) {
	l.srvUpdMu.Lock()
	defer l.srvUpdMu.Unlock()
	l.srvUpd = st
}

func (l *Launcher) serverUpdateDownloadState() *UpdateDownloadState {
	l.srvUpdMu.Lock()
	defer l.srvUpdMu.Unlock()
	if l.srvUpd == nil {
		return nil
	}
	cp := *l.srvUpd
	return &cp
}

// guardServerUpdateGate 是安装 / 切换服务端前的统一闸门。
//
// 比启动器替换更宽的是：旧服务端目录不会被覆盖（新版本落到新目录），
// 但切换配置时不允许有会话、运行中的服务端或游戏——否则正在跑的进程
// 与新配置不再对应。
func guardServerUpdateGate() error {
	st, state, probeErr := session.Probe()
	switch state {
	case session.StateActive:
		return fmt.Errorf("会话进行中（%s · %s，PID %d），请先结束会话再更新服务端",
			modeLabel(st.Mode), st.Phase, st.PID)
	case session.StateUnknown:
		if probeErr != nil {
			return fmt.Errorf("无法确定会话状态，为安全起见拒绝更新服务端: %w", probeErr)
		}
		return fmt.Errorf("当前会话状态未知，为安全起见拒绝更新服务端")
	}
	if pid, exe, running := session.RunningServer(); running {
		return fmt.Errorf("服务端正在运行（PID %d，%s），请先停止服务端再更新", pid, filepath.Dir(exe))
	}
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		return fmt.Errorf("游戏正在运行（PID %d），请先退出游戏再更新服务端", g[0].Pid)
	}
	return nil
}

// InstallServerUpdate 下载、校验、解压最新正式服服务端，并把配置切换到新目录。
//
// 目标目录（March7thHoney-<ver>）已经存在且可用时跳过下载，直接切换；
// 这正是「装过 4.8.0 后切回 4.7.0 再点更新」的路径。
func (l *Launcher) InstallServerUpdate() (ServerUpdateProgress, error) {
	if !l.srvUpdateMu.TryLock() {
		return ServerUpdateProgress{}, fmt.Errorf("已有服务端更新任务在进行中")
	}
	defer l.srvUpdateMu.Unlock()

	if err := serverUpdateGate(); err != nil {
		return ServerUpdateProgress{}, err
	}
	cfg, err := config.Load()
	if err != nil {
		return ServerUpdateProgress{}, err
	}
	if strings.TrimSpace(cfg.ServerPath) == "" {
		return ServerUpdateProgress{}, fmt.Errorf("尚未配置服务端目录；请先在「设置」中指定 March7thHoney 服务端目录")
	}
	if !filepath.IsAbs(cfg.ServerPath) {
		return ServerUpdateProgress{}, fmt.Errorf("服务端目录必须是绝对路径: %s", cfg.ServerPath)
	}
	sandbox := filepath.Dir(filepath.Clean(cfg.ServerPath))

	st, err := readServerUpdateCache()
	if err != nil || st.Latest == "" || st.AssetURL == "" || st.SHA256 == "" {
		// 还没检查过（或缓存坏了）：先查一次，别让「下载并更新」按钮变成空转。
		if st, err = l.CheckServerUpdate(); err != nil {
			return ServerUpdateProgress{}, err
		}
	}
	if st.Error != "" && st.Latest == "" {
		return ServerUpdateProgress{}, fmt.Errorf("检查服务端更新失败: %s", st.Error)
	}
	if st.Latest == "" {
		return ServerUpdateProgress{}, fmt.Errorf("尚未取得上游最新正式服版本，请先检查更新")
	}
	if !update.IsVersionNumber(st.Latest) {
		return ServerUpdateProgress{}, fmt.Errorf("上游版本号非法：%q", st.Latest)
	}

	current := installedServerVersion(cfg.ServerPath)
	if current != "" && update.Compare(st.Latest, current) <= 0 {
		return ServerUpdateProgress{}, fmt.Errorf("当前已是最新正式服版本 %s", current)
	}

	targetDir := serverUpdateTargetDir(sandbox, st.Latest)
	if !serverExeExists(targetDir) {
		c := l.serverUpdateChecker()
		rel := update.ProdRelease{
			Tag:       st.Tag,
			Version:   st.Latest,
			URL:       st.URL,
			Notes:     st.Notes,
			Published: st.Published,
			AssetName: st.AssetName,
			AssetURL:  st.AssetURL,
			Size:      st.Size,
			SHA256:    st.SHA256,
		}
		workDir, dirErr := serverUpdatesDir()
		if dirErr != nil {
			return ServerUpdateProgress{}, dirErr
		}

		// 与启动器更新相同的停滞超时：慢网只要还在收字节就继续，连续无进展才放弃。
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		stall := time.AfterFunc(downloadStallTimeout, cancel)
		defer stall.Stop()

		l.setServerUpdateState(&UpdateDownloadState{Stage: "downloading"})
		defer l.setServerUpdateState(nil)

		zipPath, dlErr := c.DownloadProdRelease(ctx, rel, workDir, func(done, total int64) {
			stall.Reset(downloadStallTimeout)
			stage := "downloading"
			if total > 0 && done >= total {
				stage = "verifying"
			}
			l.setServerUpdateState(&UpdateDownloadState{Stage: stage, Done: done, Total: total})
		})
		if dlErr != nil {
			if ctx.Err() != nil {
				return ServerUpdateProgress{}, fmt.Errorf(
					"下载停滞超过 %s，已放弃这次服务端更新；网络恢复后重试即可，不会留下半成品",
					downloadStallTimeout)
			}
			return ServerUpdateProgress{}, dlErr
		}
		defer os.Remove(zipPath)

		l.setServerUpdateState(&UpdateDownloadState{Stage: "extracting"})
		installed, instErr := update.InstallServerZip(zipPath, sandbox, st.Latest)
		if instErr != nil {
			return ServerUpdateProgress{}, instErr
		}
		targetDir = installed
	}

	// 新解压的服务端没有 Config.json / Hotfix.json，且上游默认 BindAddress=0.0.0.0：
	// 首次启动一次生成配置并把 BindAddress 归一为 127.0.0.1，装完即可被启动器拉起。
	// 失败（例如端口被其他程序占用）不阻止安装：下次启动时 StartPrivate 会重试。
	bootNote := ""
	l.setServerUpdateState(&UpdateDownloadState{Stage: "bootstrapping"})
	boot, bootErr := hsr.EnsureBootstrapped(targetDir)
	l.setServerUpdateState(nil)
	if bootErr != nil {
		bootNote = "；首次初始化未完成，启动时会重试: " + bootErr.Error()
	} else if boot.Generated || boot.Normalized {
		bootNote = "；已生成服务端运行配置并把 BindAddress 设为 127.0.0.1"
	}

	l.setServerUpdateState(&UpdateDownloadState{Stage: "switching"})
	cfg.ServerPath = filepath.Clean(targetDir)
	if rt, rtErr := (hsr.Server{Dir: targetDir, Name: filepath.Base(targetDir)}).Runtime(); rtErr == nil {
		if rt.HTTPPort != 0 {
			cfg.HTTPPort = rt.HTTPPort
		}
		if rt.GamePort != 0 {
			cfg.GamePort = rt.GamePort
		}
	}
	if err := cfg.Save(); err != nil {
		return ServerUpdateProgress{}, fmt.Errorf("服务端已就位（%s），但保存配置失败: %w", targetDir, err)
	}
	l.recordOperation(OpKindServerUpdate, hsradapter.GameID,
		fmt.Sprintf("服务端更新到 %s 并切换（%s）", st.Latest, cfg.ServerPath))
	return ServerUpdateProgress{
		Version: st.Latest,
		Stage:   "done",
		Message: "已更新并切换到 March7thHoney-" + st.Latest + bootNote,
	}, nil
}

// serverUpdatesDir 是服务端更新 zip 的暂存目录（解压在 Sandbox 内临时目录）。
func serverUpdatesDir() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "server-updates"), nil
}
