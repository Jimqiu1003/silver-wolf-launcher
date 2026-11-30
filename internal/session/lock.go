//go:build windows

package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	Mode    string `json:"mode"`    // private / official
	Phase   string `json:"phase"`   // starting / running / cleaning / failed
	PID     int    `json:"pid"`     // 会话进程 PID
	Since   string `json:"since"`   // RFC3339，进入该阶段的时间
	Message string `json:"message"` // 可选的人话说明
	GamePID int    `json:"gamePid"` // 游戏进程 PID，未启动为 0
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
func WriteStatus(s Status) error {
	path, err := statusPath()
	if err != nil {
		return err
	}
	if s.Since == "" {
		s.Since = time.Now().Format(time.RFC3339)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("写会话状态失败: %w", err)
	}
	// Windows 上 Rename 覆盖已存在文件会失败，先删再改名。
	_ = os.Remove(path)
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("提交会话状态失败: %w", err)
	}
	return nil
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
		// 读到自己写坏的半截文件时按「没有状态」处理，不打断界面刷新。
		return Status{}, false, nil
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
