//go:build windows

// Package win —— 自我替换。
//
// Windows 不允许覆盖正在运行的可执行文件，所以替换必须由**另一个进程**完成。
// 做法：从暂存目录启动新版本的 exe，带上 --apply-update，由它等老进程退出后
// 把文件换掉再拉起。
//
// R6-03 把这里从「几行 rename」改成了带记录的事务：
//
//	Prepared → Applying → PendingHealth → Committed
//	              ↓             ↓
//	           Failed       Recovered
//
// 关键保证：
//   - 旧文件只改名、不删除（最后一份备份在提交前一直存在）
//   - 任一步失败都尝试还原，且还原失败不继续破坏
//   - 记录里存新旧两个哈希，下次启动能判断「我现在跑的是哪一版」
package win

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// TxState 是更新事务状态。
type TxState string

const (
	TxApplying  TxState = "applying"
	TxPending   TxState = "pending-health"
	TxCommitted TxState = "committed"
	TxFailed    TxState = "failed"
)

// Tx 是落在磁盘上的事务记录。
type Tx struct {
	State       TxState   `json:"state"`
	FromVersion string    `json:"fromVersion"`
	ToVersion   string    `json:"toVersion"`
	Target      string    `json:"target"`
	Backup      string    `json:"backup"`
	OldSHA256   string    `json:"oldSha256"`
	NewSHA256   string    `json:"newSha256"`
	StartedAt   time.Time `json:"startedAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Detail      string    `json:"detail"`
}

const txName = "selfupdate.txn.json"

// TxPath 返回目录下的事务记录路径。
func TxPath(dir string) string { return filepath.Join(dir, txName) }

// WriteTx 原子写入事务记录。
func WriteTx(dir string, tx Tx) error {
	tx.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(tx, "", "  ")
	if err != nil {
		return err
	}
	p := TxPath(dir)
	tmp := p + fmt.Sprintf(".%d.tmp", time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadTx 读取事务记录。第二个返回值为 false 表示没有记录。
func ReadTx(dir string) (Tx, bool, error) {
	data, err := os.ReadFile(TxPath(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return Tx{}, false, nil
		}
		return Tx{}, false, err
	}
	var tx Tx
	if err := json.Unmarshal(data, &tx); err != nil {
		return Tx{}, false, fmt.Errorf("更新记录损坏: %w", err)
	}
	return tx, true, nil
}

// WaitProcessExit 等待指定 PID 退出。
//
// 与旧实现的区别：**超时要返回错误**。旧版丢弃了 WaitForSingleObject 的结果，
// 超时之后仍然继续替换，而文件此时可能还被占用。
func WaitProcessExit(pid int, timeout time.Duration) error {
	if pid <= 0 {
		return nil
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// 拿不到句柄通常意味着进程已经没了，这正是我们想要的结果
		return nil
	}
	defer windows.CloseHandle(h)

	ms := uint32(timeout / time.Millisecond)
	ev, err := windows.WaitForSingleObject(h, ms)
	if err != nil {
		return fmt.Errorf("等待进程 %d 退出失败: %w", pid, err)
	}
	switch ev {
	case windows.WAIT_OBJECT_0:
		return nil
	case uint32(windows.WAIT_TIMEOUT):
		return fmt.Errorf("等待进程 %d 退出超时（%s），已中止替换", pid, timeout)
	default:
		return fmt.Errorf("等待进程 %d 返回意外状态 %#x", pid, ev)
	}
}

// ApplySwap 事务化地把 newExe 替换到 target。
//
// 顺序刻意如此：先在同卷暂存并校验新文件，再改名旧文件，最后换上新文件。
// 任何一步失败都会尝试还原，并且**在确认新文件可用之前不删除备份**。
func ApplySwap(target, newExe, fromVer, toVer string) (err error) {
	dir := filepath.Dir(target)
	backup := target + ".old"

	if InstallFileBusy(target) {
		return fmt.Errorf("目标程序仍被占用，无法替换")
	}

	staged := target + ".new"
	_ = os.Remove(staged)
	if err := copyFile(newExe, staged); err != nil {
		return fmt.Errorf("暂存新程序失败: %w", err)
	}
	// 暂存副本必须还像个可执行文件，否则不动现有安装
	if err := verifyPEBasic(staged); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("暂存的新程序不可用: %w", err)
	}

	newHash, err := fileHash(staged)
	if err != nil {
		_ = os.Remove(staged)
		return err
	}
	oldHash, _ := fileHash(target)

	tx := Tx{
		State:       TxApplying,
		FromVersion: fromVer,
		ToVersion:   toVer,
		Target:      target,
		Backup:      backup,
		OldSHA256:   oldHash,
		NewSHA256:   newHash,
		StartedAt:   time.Now(),
	}
	if err := WriteTx(dir, tx); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("无法写入更新记录: %w", err)
	}

	// 旧文件只改名，不删除——这是「最后一个可用版本」的载体
	if err := os.Rename(target, backup); err != nil {
		_ = os.Remove(staged)
		tx.State = TxFailed
		tx.Detail = "旧文件改名失败: " + err.Error()
		_ = WriteTx(dir, tx)
		return fmt.Errorf("无法把旧程序移开（可能仍被占用）: %w", err)
	}

	if err := os.Rename(staged, target); err != nil {
		// 换不上就把旧的放回去，绝不留一个没有 exe 的目录
		if rerr := os.Rename(backup, target); rerr != nil {
			tx.State = TxFailed
			tx.Detail = fmt.Sprintf("新程序就位失败(%v)，且还原失败(%v)；备份仍在 %s", err, rerr, backup)
			_ = WriteTx(dir, tx)
			return fmt.Errorf("替换失败且还原失败，请手工把 %s 改名为 %s: %w", backup, target, err)
		}
		_ = os.Remove(staged)
		tx.State = TxFailed
		tx.Detail = "新程序就位失败，已还原: " + err.Error()
		_ = WriteTx(dir, tx)
		return fmt.Errorf("新程序就位失败，已恢复旧程序: %w", err)
	}

	tx.State = TxPending
	if err := WriteTx(dir, tx); err != nil {
		// 记录写不下去也不能说成功——但文件已经换了，只能如实报告
		return fmt.Errorf("替换已完成，但记录健康检查状态失败: %w", err)
	}
	return nil
}

// RollbackTo 用备份恢复 target。
//
// 备份必须先验证：不存在、不是 PE、或与记录里的旧哈希不符，都不动现有文件。
func RollbackTo(target string) error {
	dir := filepath.Dir(target)
	backup := target + ".old"

	if _, err := os.Stat(backup); err != nil {
		return fmt.Errorf("没有可回退的备份（%s）", backup)
	}
	if err := verifyPEBasic(backup); err != nil {
		return fmt.Errorf("备份不是可用的程序，拒绝回退: %w", err)
	}
	if tx, ok, _ := ReadTx(dir); ok && tx.OldSHA256 != "" {
		h, err := fileHash(backup)
		if err != nil {
			return err
		}
		if h != tx.OldSHA256 {
			return fmt.Errorf("备份与记录不符（期望 %s，实际 %s），拒绝回退", tx.OldSHA256, h)
		}
	}

	// 当前版本先挪到 .bad，便于事后确认是哪一版出的问题
	bad := target + ".bad"
	_ = os.Remove(bad)
	if err := os.Rename(target, bad); err != nil {
		return fmt.Errorf("无法移开当前程序，回退中止: %w", err)
	}
	if err := copyFile(backup, target); err != nil {
		// 还原回当前版本，不能把程序弄丢
		if rerr := os.Rename(bad, target); rerr != nil {
			return fmt.Errorf("回退失败且还原失败，请手工把 %s 改名为 %s: %w", bad, target, err)
		}
		return fmt.Errorf("回退失败，已恢复: %w", err)
	}
	if err := verifyPEBasic(target); err != nil {
		_ = os.Remove(target)
		if rerr := os.Rename(bad, target); rerr != nil {
			return fmt.Errorf("回退产物损坏且还原失败，请手工把 %s 改名为 %s: %w", bad, target, err)
		}
		return fmt.Errorf("回退产物损坏，已恢复: %w", err)
	}

	tx, ok, _ := ReadTx(dir)
	if ok {
		tx.State = TxCommitted
		tx.Detail = "已回退到 " + tx.FromVersion
		_ = WriteTx(dir, tx)
	}
	return nil
}

// CommitOnStart 在程序启动时处理上一次更新留下的记录。
//
// 判定依据是「我现在跑的是哪一版」，而不是只看状态字段：
//   - 当前 exe 哈希 == 记录里的新哈希 → 新版本确实起来了，提交
//   - 当前 exe 哈希 == 记录里的旧哈希 → 替换没生效，标记失败并清理
//   - 两者都不符 → 状态不明，交给人工，同时保留备份
func CommitOnStart(dir string) (string, error) {
	tx, ok, err := ReadTx(dir)
	if err != nil || !ok {
		return "", nil
	}
	if tx.State == TxCommitted {
		return "", nil
	}

	cur, hashErr := fileHash(filepath.Join(dir, "SilverWolf.exe"))
	if hashErr != nil {
		return "", nil // 不是主程序在跑（例如 CLI），不动记录
	}

	switch {
	case tx.NewSHA256 != "" && cur == tx.NewSHA256:
		tx.State = TxCommitted
		tx.Detail = "新版本已启动，更新完成"
		return "已更新到 " + tx.ToVersion, WriteTx(dir, tx)

	case tx.OldSHA256 != "" && cur == tx.OldSHA256:
		// 还跑在旧版本上：替换没有真正生效
		tx.State = TxFailed
		tx.Detail = "启动的仍是旧版本，替换未生效"
		_ = os.Remove(filepath.Join(dir, "SilverWolf.exe.new"))
		return "", WriteTx(dir, tx)

	default:
		// 状态不明：不猜，也不删备份
		tx.State = TxFailed
		tx.Detail = "当前程序与记录中的新旧哈希都不符，需人工确认"
		return "更新状态异常，请检查 " + TxPath(dir), WriteTx(dir, tx)
	}
}

// verifyPEBasic 检查文件是 PE32+ 映像（不区分架构，架构由 update 包校验）。
func verifyPEBasic(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	head := make([]byte, 0x40)
	if _, err := io.ReadFull(f, head); err != nil {
		return fmt.Errorf("读取文件头失败: %w", err)
	}
	if head[0] != 'M' || head[1] != 'Z' {
		return fmt.Errorf("不是 PE 文件")
	}
	peOff := int64(uint32(head[0x3C]) | uint32(head[0x3D])<<8 | uint32(head[0x3E])<<16 | uint32(head[0x3F])<<24)
	if peOff < 0x40 {
		return fmt.Errorf("PE 头偏移非法")
	}
	sig := make([]byte, 4)
	if _, err := f.ReadAt(sig, peOff); err != nil {
		return fmt.Errorf("读取 PE 签名失败: %w", err)
	}
	if sig[0] != 'P' || sig[1] != 'E' || sig[2] != 0 || sig[3] != 0 {
		return fmt.Errorf("PE 签名缺失")
	}
	return nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string) error {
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
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// ExePath 返回当前进程的可执行文件完整路径。
func ExePath() (string, error) { return os.Executable() }

// DirOfExe 返回当前可执行文件所在目录。
func DirOfExe() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}

// detachedProcess：新进程不继承控制台，GUI 场景下不会闪黑框。
const detachedProcess = 0x00000008

// LaunchDetached 启动一个可执行文件并立刻返回，不等待。
//
// 与 inject_windows.go 里的 Launch 区分：那个负责挂起启动 + 注入，
// 这个只用于「把新版本拉起来」这种一次性动作。
func LaunchDetached(exePath string, args ...string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
