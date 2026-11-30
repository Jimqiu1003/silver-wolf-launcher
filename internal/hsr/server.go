package hsr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
)

// Server 描述一个本地 March7thHoney 服务端安装。
type Server struct {
	Dir  string
	Name string
}

// FindServers 列出沙盒目录下所有可用的服务端，按版本号升序返回。
// 同一个父目录下可能并存多个版本（如 4.6 与 4.7.0）。
func FindServers(sandboxDir string) ([]Server, error) {
	entries, err := os.ReadDir(sandboxDir)
	if err != nil {
		return nil, fmt.Errorf("读取服务端目录失败: %w", err)
	}
	var out []Server
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "March7thHoney-") {
			continue
		}
		dir := filepath.Join(sandboxDir, e.Name())
		if !isFile(filepath.Join(dir, "March7thHoney.exe")) {
			continue
		}
		out = append(out, Server{Dir: dir, Name: e.Name()})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("在 %s 下没有找到 March7thHoney-* 服务端", sandboxDir)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ServerLogPath 返回 CLI 捕获服务端 stdout/stderr 的日志路径。
//
// 必须避开服务端的 Config/Logs：服务端启动时会把那个目录打包成 zip，
// 父进程持有其中文件的句柄会导致它 IOException 退出（P1 踩过）。
func ServerLogPath(serverDir string) string {
	return filepath.Join(os.TempDir(), "silverwolf-"+filepath.Base(serverDir)+".out.log")
}

// Exe 返回服务端可执行文件路径。
func (s Server) Exe() string { return filepath.Join(s.Dir, "March7thHoney.exe") }

// ProductVersion 读取 exe 的 ProductVersion（形如 1.0.0+d729daba96）。
//
// 走 PE 版本资源而不是 powershell.exe：后者每次调用都会创建控制台进程，
// 在 GUI 里每刷新一次状态就弹一个黑框。
func (s Server) ProductVersion() string {
	return win.FileProductVersion(s.Exe())
}

// MatchesExe 报告某个可执行文件是否就是本服务端的可执行文件。
//
// 用来回答「正在跑的那个 March7thHoney 到底是哪一个目录里的」。
// 只比进程名无法区分 4.6 与 4.7.0，而那正是「静默复用错版本」的入口。
func (s Server) MatchesExe(exePath string) bool {
	if strings.TrimSpace(exePath) == "" {
		return false
	}
	runDir := filepath.Clean(filepath.Dir(exePath))
	return strings.EqualFold(runDir, filepath.Clean(s.Dir))
}

// DeclaredVersion 返回服务端声称支持的游戏版本，读不到时退回目录名。
//
// **只用于展示。** 启动闸门必须用 DeclaredVersionStrict：拿目录名顶替会让一个
// 版本不明的服务端静默通过检查。
func (s Server) DeclaredVersion() string {
	if v, err := s.DeclaredVersionStrict(); err == nil {
		return v
	}
	return strings.TrimPrefix(s.Name, "March7thHoney-")
}

// DeclaredVersionStrict 从运行期生成的 Config/Hotfix.json 读取声明版本。
//
// 其中的版本键形如 CNPRODWin4.7.0，是服务端自己认的客户端版本。
// 读不到、解析不了、或者里面没有可识别的版本号，一律返回错误。
func (s Server) DeclaredVersionStrict() (string, error) {
	hotfix := filepath.Join(s.Dir, "Config", "Hotfix.json")
	data, err := os.ReadFile(hotfix)
	if err != nil {
		return "", fmt.Errorf("读取服务端版本声明失败（%s）: %w", hotfix, err)
	}

	var raw struct {
		HotfixData map[string]json.RawMessage `json:"HotfixData"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("服务端版本声明不是合法 JSON（%s）: %w", hotfix, err)
	}

	var versions []string
	for key := range raw.HotfixData {
		if v, ok := parseProdVersion(key); ok {
			versions = append(versions, v)
		}
	}
	if len(versions) == 0 {
		return "", fmt.Errorf("服务端版本声明里没有可识别的版本号（%s）", hotfix)
	}
	sort.Slice(versions, func(i, j int) bool { return compareVersion(versions[i], versions[j]) > 0 })
	return versions[0], nil
}

// parseProdVersion 从 CNPRODWin4.7.0 这类键里取出 4.7.0。
func parseProdVersion(key string) (string, bool) {
	const marker = "PRODWin"
	idx := strings.Index(key, marker)
	if idx < 0 {
		return "", false
	}
	rest := key[idx+len(marker):]
	if rest == "" {
		return "", false
	}
	for _, r := range rest {
		if (r < '0' || r > '9') && r != '.' {
			return "", false
		}
	}
	return rest, true
}

func compareVersion(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

// StartOptions 控制服务端的启动方式。
type StartOptions struct {
	// LogPath 非空时把服务端 stdout/stderr 追加到该文件。
	//
	// 注意：该路径必须落在服务端 Config/Logs 之外。服务端启动时会把
	// Config/Logs 整个目录打包成 zip，若父进程仍持有其中某个文件的句柄，
	// 服务端会因 IOException 直接退出。
	LogPath string
}

// Start 启动服务端并立即返回进程句柄，不等待其就绪。
//
// 用 CREATE_NEW_PROCESS_GROUP 启动：服务端继承当前控制台，但拥有独立进程组，
// 这样 StopGraceful 可以用 GenerateConsoleCtrlEvent 精确地向它发 CTRL_BREAK。
func (s Server) Start(opts StartOptions) (*exec.Cmd, error) {
	cmd := exec.Command(s.Exe())
	cmd.Dir = s.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	if opts.LogPath != "" {
		if err := os.MkdirAll(filepath.Dir(opts.LogPath), 0o755); err != nil {
			return nil, fmt.Errorf("创建日志目录失败: %w", err)
		}
		f, err := os.OpenFile(opts.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, fmt.Errorf("打开日志文件失败: %w", err)
		}
		cmd.Stdout = f
		cmd.Stderr = f
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动服务端失败: %w", err)
	}
	return cmd, nil
}

// StopGraceful 请求服务端正常退出：向它所在的进程组发 CTRL_BREAK，等待自行结束。
//
// 不用 taskkill：控制台程序不接受 WM_CLOSE，taskkill 会要求 /F 强杀；而强杀会
// 跳过服务端的数据库保存与 ProcessExit 处理。这里依赖 Start 时的
// CREATE_NEW_PROCESS_GROUP，因此只对"由本 CLI 启动"的服务端有效。
func StopGraceful(pid int, timeout time.Duration) error {
	if err := sendCtrlBreak(pid); err != nil {
		return fmt.Errorf("发送停止信号失败（该服务端可能不是由本 CLI 启动）: %w", err)
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !proc.Alive(pid) {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return errors.New("服务端未在超时内退出，请在其控制台窗口手动按 Ctrl+C 以免丢失存档")
}

const ctrlBreakEvent = 1

var procGenerateConsoleCtrlEvent = windows.NewLazySystemDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")

func sendCtrlBreak(processGroupID int) error {
	r, _, err := procGenerateConsoleCtrlEvent.Call(uintptr(ctrlBreakEvent), uintptr(processGroupID))
	if r == 0 {
		return err
	}
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
