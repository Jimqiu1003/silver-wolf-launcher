package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	dispatchURL = "http://127.0.0.1:8088"
	railAddress = "127.0.0.1:21000"
)

type Launcher struct {
	mu                               sync.RWMutex
	operation                        sync.Mutex
	configFile, exeDir, fallbackRoot string
}

type Settings struct {
	Root       string `json:"root"`
	GenshinDir string `json:"genshinDir"`
}

type Snapshot struct {
	AstaHTTP    bool   `json:"astaHttp"`
	AstaRegions bool   `json:"astaRegions"`
	Mongo       string `json:"mongo"`
	HSRPort     bool   `json:"hsrPort"`
	AstaScripts bool   `json:"astaScripts"`
	PowerShell7 bool   `json:"powerShell7"`
	HSRScripts  bool   `json:"hsrScripts"`
	Cyrene      bool   `json:"cyrene"`
	GenshinPath bool   `json:"genshinPath"`
}

func (l *Launcher) LoadSettings() (Settings, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	data, err := os.ReadFile(l.configFile)
	if errors.Is(err, os.ErrNotExist) {
		game := filepath.Join(filepath.VolumeName(l.fallbackRoot)+`\`, "02_Game", "miHoYo Launcher", "games", "Genshin Impact Game")
		if !isFile(filepath.Join(game, "YuanShen.exe")) {
			game = ""
		}
		return Settings{Root: l.fallbackRoot, GenshinDir: game}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, errors.New("设置文件无法读取。请重新填写工作根目录")
	}
	return settings, nil
}

func (l *Launcher) SaveSettings(root, genshinDir string) error {
	root, err := validateRoot(root)
	if err != nil {
		return err
	}
	genshinDir = strings.TrimSpace(genshinDir)
	if genshinDir != "" {
		genshinDir, err = validateRoot(genshinDir)
		if err != nil || !isFile(filepath.Join(genshinDir, "YuanShen.exe")) {
			return errors.New("原神目录下没有找到 YuanShen.exe")
		}
	}
	if !l.operation.TryLock() {
		return errors.New("请等当前操作完成")
	}
	defer l.operation.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	folder := filepath.Dir(l.configFile)
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(Settings{Root: root, GenshinDir: genshinDir})
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), l.configFile)
}

func validateRoot(root string) (string, error) {
	root = filepath.Clean(strings.TrimSpace(root))
	if !filepath.IsAbs(root) || len(filepath.VolumeName(root)) != 2 || strings.ContainsAny(root, "\r\n\x00") {
		return "", errors.New("请填写本机磁盘上的绝对目录")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || !isDir(resolved) || len(filepath.VolumeName(resolved)) != 2 {
		return "", errors.New("工作根目录不存在或不是本机目录")
	}
	return resolved, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func astaScripts(root string) string {
	return filepath.Join(root, "PrivateServers", "Genshin", "AstaPS-Operations", "scripts")
}

func railScripts(root string) string {
	return filepath.Join(root, "PrivateServers", "HSR", "Ops", "Scripts")
}

func (l *Launcher) findPowerShell7() string {
	installed, _ := exec.LookPath("pwsh.exe")
	for _, p := range []string{
		filepath.Join(l.exeDir, "tools", "PowerShell", "pwsh.exe"),
		filepath.Join(filepath.Dir(l.exeDir), "tools", "PowerShell", "pwsh.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe"),
		installed,
	} {
		if p != "" && filepath.IsAbs(p) && isFile(p) {
			return p
		}
	}
	return ""
}

func systemExe(relative ...string) string {
	return filepath.Join(append([]string{os.Getenv("SystemRoot"), "System32"}, relative...)...)
}

func hidden(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func (l *Launcher) Status() Snapshot {
	cfg, _ := l.LoadSettings()
	s := Snapshot{
		GenshinPath: cfg.GenshinDir != "" && isFile(filepath.Join(cfg.GenshinDir, "YuanShen.exe")),
		AstaScripts: isFile(filepath.Join(astaScripts(cfg.Root), "start.ps1")),
		PowerShell7: l.findPowerShell7() != "",
		HSRScripts:  isFile(filepath.Join(railScripts(cfg.Root), "Start-Sandbox.ps1")),
		Cyrene: isFile(filepath.Join(cfg.Root, "Launcher", "Start-Cyrene.cmd")) &&
			isFile(filepath.Join(cfg.Root, "Launcher", "Cyrene", "cyrene-launcher.exe")),
		Mongo: "unknown",
	}
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	s.AstaHTTP = healthOK(client, dispatchURL+"/")
	s.AstaRegions = healthOK(client, dispatchURL+"/query_region_list")
	if conn, err := net.DialTimeout("tcp", railAddress, 1500*time.Millisecond); err == nil {
		s.HSRPort = true
		conn.Close()
	}
	docker, err := exec.LookPath("docker.exe")
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, docker, "inspect", "--format", "{{.State.Health.Status}}", "astaps-mongodb-run-1")
		hidden(cmd)
		if out, err := cmd.Output(); err == nil {
			switch value := strings.TrimSpace(string(out)); value {
			case "healthy", "starting", "unhealthy":
				s.Mongo = value
			}
		}
	}
	return s
}

func healthOK(client *http.Client, url string) bool {
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (l *Launcher) Run(game, action string) (string, error) {
	if !l.operation.TryLock() {
		return "", errors.New("有另一项操作正在执行")
	}
	defer l.operation.Unlock()
	cfg, err := l.LoadSettings()
	if err != nil {
		return "", err
	}
	root, err := validateRoot(cfg.Root)
	if err != nil {
		return "", err
	}
	if game == "hsr" && action == "launcher" {
		folder := filepath.Join(root, "Launcher")
		entry := filepath.Join(folder, "Start-Cyrene.cmd")
		if !isFile(entry) || !isFile(filepath.Join(folder, "Cyrene", "cyrene-launcher.exe")) {
			return "", errors.New("未找到已配置的公共 Cyrene 启动入口")
		}
		cmd := exec.Command(systemExe("cmd.exe"), "/d", "/c", "Start-Cyrene.cmd")
		cmd.Dir = folder
		hidden(cmd)
		if err := cmd.Start(); err != nil {
			return "", err
		}
		go cmd.Wait()
		return "已请求打开现有 Cyrene。客户端连接状态以 Cyrene 和游戏内为准。", nil
	}
	folder, script, shell, err := l.scriptFor(root, game, action)
	if err != nil {
		return "", err
	}
	target := filepath.Join(folder, script)
	if !isFile(target) || !isFile(shell) {
		return "", errors.New("所需的运维脚本或 PowerShell 未安装")
	}
	cmd := exec.Command(shell, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "RemoteSigned", "-File", target)
	cmd.Dir = folder
	hidden(cmd)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	err = cmd.Run()
	if err != nil {
		if game == "hsr" {
			return "", fmt.Errorf("崩铁脚本执行失败（%s）。请从原有 HSR 运维入口查看详细错误", err)
		}
		return "", fmt.Errorf("AstaPS 运维脚本执行失败（%s）。请检查近期状态和运维日志", err)
	}
	if game == "asta" && action == "backup" {
		return "备份脚本完成。查看 Game-Lab 下的 Backups/AstaPS，可确认最新归档和验证清单。", nil
	}
	if game == "hsr" && action == "start" {
		return "已执行 HSR 启动脚本。端口可达后再打开 Cyrene。", nil
	}
	return "运维脚本执行完成。服务状态已刷新。", nil
}

func (l *Launcher) scriptFor(root, game, action string) (dir, script, shell string, err error) {
	switch game {
	case "asta":
		name := map[string]string{"start": "start.ps1", "stop": "stop.ps1", "backup": "backup.ps1"}[action]
		if name != "" {
			return astaScripts(root), name, l.findPowerShell7(), nil
		}
	case "hsr":
		name := map[string]string{"start": "Start-Sandbox.ps1", "stop": "Stop-SandboxGracefully.ps1"}[action]
		if name != "" {
			return railScripts(root), name, systemExe("WindowsPowerShell", "v1.0", "powershell.exe"), nil
		}
	}
	return "", "", "", errors.New("不支持的游戏或操作")
}

func (l *Launcher) AstaLog() (string, error) {
	cfg, err := l.LoadSettings()
	if err != nil {
		return "", err
	}
	path := filepath.Join(cfg.Root, "PrivateServers", "Genshin", "AstaPS", "docker_volumes", "astaps-run", "logs", "latest.log")
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("暂时找不到 AstaPS 日志")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	offset := max(0, info.Size()-128*1024)
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return "", err
	}
	s := bufio.NewScanner(io.LimitReader(f, 128*1024))
	s.Buffer(make([]byte, 4096), 128*1024)
	if offset > 0 {
		s.Scan()
	}
	var out []string
	for s.Scan() {
		if msg := logSummary(s.Text()); msg != "" {
			out = append(out, msg)
		}
	}
	return strings.Join(out[max(0, len(out)-80):], "\n"), s.Err()
}

func logSummary(line string) string {
	stamp, message, ok := strings.Cut(line, " ")
	if !ok {
		return ""
	}
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return ""
	}
	var summary string
	switch {
	case strings.Contains(message, "Finished loading resources."):
		summary = "资源加载完成"
	case strings.Contains(message, "Loading resources"):
		summary = "正在加载资源"
	case strings.Contains(message, "Dispatch server started"):
		summary = "Dispatch 已启动"
	case strings.Contains(message, "Game Server started"):
		summary = "游戏服务已启动"
	case strings.Contains(message, "Done!"):
		summary = "AstaPS 已就绪"
	case strings.Contains(message, "<ERROR:"):
		summary = "服务端记录了错误"
	case strings.Contains(message, "<WARN:"):
		summary = "服务端记录了警告"
	}
	if summary == "" {
		return ""
	}
	return at.Local().Format("01-02 15:04:05") + "  " + summary
}
