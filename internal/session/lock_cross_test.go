//go:build windows

package session

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

// 子进程模式：拿到锁后写一份状态当「已持有」的标记，然后睡一会儿。
// 父进程靠这份标记确认锁确实被别的进程占住了。
const lockHolderEnv = "SW_LOCK_HOLDER"

func TestLockAcrossProcesses(t *testing.T) {
	if os.Getenv(lockHolderEnv) == "1" {
		// 子进程不再设 AppData：必须沿用父进程给的临时目录，
		// 否则两边操作的不是同一把锁，测试会「通过」但什么也没验证。
		l, err := AcquireLock()
		if err != nil {
			os.Exit(3) // 子进程自己都抢不到，父进程会看到并报错
		}
		_ = WriteStatus(Status{Mode: "private", Phase: "holding", PID: os.Getpid()})
		time.Sleep(5 * time.Second)
		l.Release()
		_ = ClearStatus()
		os.Exit(0)
	}

	useTempStatusDir(t)
	t.Cleanup(func() { _ = ClearStatus() })
	_ = ClearStatus()

	child := exec.Command(os.Args[0], "-test.run=TestLockAcrossProcesses", "-test.v")
	child.Env = append(os.Environ(), lockHolderEnv+"=1")
	if err := child.Start(); err != nil {
		t.Fatalf("无法启动子进程: %v", err)
	}
	defer func() {
		_ = child.Process.Kill()
		_, _ = child.Process.Wait()
	}()

	// 等子进程确认持有
	deadline := time.Now().Add(10 * time.Second)
	held := false
	for time.Now().Before(deadline) {
		if st, ok, _ := ReadStatus(); ok && st.Phase == "holding" {
			held = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !held {
		t.Fatal("子进程未能在超时内取得锁")
	}

	// 关键断言：另一个进程持锁时，本进程必须拿不到
	if l, err := AcquireLock(); err == nil {
		l.Release()
		t.Fatal("子进程持锁期间，本进程不应取得锁")
	} else if !errors.Is(err, ErrSessionBusy) {
		t.Fatalf("应返回 ErrSessionBusy，实际 %v", err)
	}
}
