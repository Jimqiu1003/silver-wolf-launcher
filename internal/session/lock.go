//go:build windows

package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"silver-wolf-launcher/internal/config"
)

// ErrSessionBusy 表示已经有别的进程持有一场会话。
//
// 触发场景：连点两次启动、同时开 GUI 和 CLI、私服与官方服同时启动。
// 上层应把它当作「拒绝启动」而不是「启动失败」来展示。
var ErrSessionBusy = errors.New("已有会话在运行")

// Lock 是跨进程的会话独占锁。
//
// 实现方式：对 %AppData%\SilverWolfLauncher\session.lock 以共享模式 0 打开，
// 第二个进程会拿到 ERROR_SHARING_VIOLATION。选它而不是命名互斥体的理由：
//   - 进程被杀、崩溃、注销时由内核自动释放，不会留下需要人工清理的僵尸锁
//   - 句柄关闭即释放，defer 就能覆盖所有返回路径
type Lock struct {
	h    windows.Handle
	path string
}

// AcquireLock 尝试取得会话独占锁。失败时返回 ErrSessionBusy。
func AcquireLock() (*Lock, error) {
	path, err := lockPath()
	if err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	h, err := windows.CreateFile(
		p,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // 共享模式 0：独占
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return nil, ErrSessionBusy
		}
		return nil, fmt.Errorf("打开会话锁失败: %w", err)
	}
	return &Lock{h: h, path: path}, nil
}

// Release 关闭句柄，锁随之释放。重复调用安全。
func (l *Lock) Release() {
	if l == nil || l.h == 0 {
		return
	}
	_ = windows.CloseHandle(l.h)
	l.h = 0
}

func lockPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建配置目录失败: %w", err)
	}
	return filepath.Join(dir, "session.lock"), nil
}

// ---------------------------------------------------------------- 共享状态

// Status 是会话进程写给其它进程看的实时状态。
//
// 为什么需要它：会话跑在独立进程里（提权要求换进程），界面只能靠一份共享文件
// 知道「现在是 starting 还是 running」。之前界面的 Running.Session 永远是 false，
// 就是缺了这份状态。
type Status struct {
	Connection *Connection `json:"connection,omitempty"`
	Mode       string      `json:"mode"`    // private / official
	Phase      string      `json:"phase"`   // starting / running / cleaning / failed
	PID        int         `json:"pid"`     // 会话进程 PID
	Since      string      `json:"since"`   // RFC3339，进入该阶段的时间
	Message    string      `json:"message"` // 可选的人话说明
	GamePID    int         `json:"gamePid"` // 游戏进程 PID，未启动为 0

	// SessionID 是本次会话的唯一标识，用于区分「同一次会话的更新」与「另一场会话」。
	SessionID string `json:"sessionId"`
}

// newSessionID 生成会话标识：PID + 时间戳 + 随机后缀。
func newSessionID(pid int) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%d-%d-%s", pid, time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

// statusPath 与锁同目录。
func statusPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建配置目录失败: %w", err)
	}
	return filepath.Join(dir, "session.state.json"), nil
}

// WriteStatus 原子地写状态文件。
//
// 先写临时文件再改名：读者随时可能来读，不能让它看到半截 JSON。
// statusMu 串行化本进程内的状态写入。
//
// 跨进程靠「唯一临时名 + MoveFileEx 原子替换」；进程内还要一把锁，
// 否则并发 MOVEFILE_REPLACE_EXISTING 会撞上另一个 goroutine 正在读目标文件，
// 得到 ERROR_SHARING_VIOLATION。
var statusMu sync.Mutex

func WriteStatus(s Status) error {
	statusMu.Lock()
	defer statusMu.Unlock()

	path, err := statusPath()
	if err != nil {
		return err
	}
	if s.Since == "" {
		s.Since = time.Now().Format(time.RFC3339)
	}
	// 会话标识：同一进程反复更新时保持不变，换进程则生成新的。
	// 有了它才能区分「同一次会话的状态更新」和「另一场会话覆盖了记录」。
	if s.SessionID == "" {
		if prev, ok, err := ReadStatus(); err == nil && ok && prev.PID == s.PID && prev.SessionID != "" {
			s.SessionID = prev.SessionID
		} else {
			s.SessionID = newSessionID(s.PID)
		}
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	// 临时文件名必须唯一：固定 ".tmp" 会让两个同时写状态的进程互相踩，
	// 其中一个提交的可能是另一个写了一半的内容。
	tmp := fmt.Sprintf("%s.%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("写会话状态失败: %w", err)
	}

	// 原子替换，不做「先删再改名」。
	// 删除与改名之间存在一个窗口，此时状态文件不存在，读到它的进程会认为「空闲」——
	// 那正是 R6-07 要消掉的状态空窗。
	if err := replaceFile(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("提交会话状态失败: %w", err)
	}
	return nil
}

// replaceFile 用 MoveFileEx 完成原子替换（REPLACE_EXISTING）。
//
// os.Rename 在目标存在时失败，旧实现因此先 Remove 再 Rename；这里换成系统调用，
// 避免中间那个「文件不存在」的空窗。
func replaceFile(src, dst string) error {
	s, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	d, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(s, d, windows.MOVEFILE_REPLACE_EXISTING)
}

// ReadStatus 读取状态文件。文件不存在返回 (Status{}, false, nil)。
func ReadStatus() (Status, bool, error) {
	path, err := statusPath()
	if err != nil {
		return Status{}, false, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Status{}, false, nil
		}
		return Status{}, false, err
	}
	var s Status
	if err := json.Unmarshal(b, &s); err != nil {
		// 损坏不能当成「没有状态」。
		//
		// 旧实现这里返回 (false, nil)，于是「状态文件读不出来」会被上层理解成
		// 「当前空闲」，进而允许替换正在使用的程序（R6-07）。
		// 写入已经是 tmp + rename 的原子操作，正常情况不会出现半截文件；
		// 真出现了，说明有别的东西在动它，那时更需要让调用方知道。
		return Status{}, false, fmt.Errorf("会话状态文件损坏（%s）: %w", path, err)
	}
	return s, true, nil
}

// ClearStatus 删除状态文件。会话正常或失败收尾时调用。
func ClearStatus() error {
	path, err := statusPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// StatusPath 返回状态文件路径，供界面展示与排障。
func StatusPath() string {
	p, _ := statusPath()
	return p
}
