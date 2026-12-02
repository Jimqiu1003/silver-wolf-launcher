package hsr

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"silver-wolf-launcher/internal/proc"
)

// 停止服务端的三级降级必须真的落在地上：要么进程确实没了，要么返回明确的错误。
//
// 替身进程不硬编码任何外部路径：直接用测试二进制自己（-test.run 只跑
// TestStopVictim），因此不会碰真实游戏，也不依赖服务端装在哪儿。
//
// 为什么不用 cmd /c ping 当替身（最初的写法）：实测它对 CTRL_BREAK 不响应，
// 永远只会走到强制结束，把第 1 级掩盖成"不可用"。

// TestStopVictim 是替身进程本体：等信号，收到就留标记并退出。
//
// Windows 上 CTRL_BREAK 会被 Go 映射成 os.Interrupt，所以它同时也证明了
// "第 1 级真的把信号送到了目标进程"，而不只是 API 返回了成功。
func TestStopVictim(t *testing.T) {
	if os.Getenv("SW_TEST_VICTIM") != "1" {
		t.Skip("仅作为停止测试的替身进程")
	}
	dir := os.Getenv("SW_TEST_VICTIM_DIR")
	if err := os.WriteFile(filepath.Join(dir, "ready"), []byte("1"), 0o644); err != nil {
		os.Exit(4)
	}

	ch := make(chan os.Signal, 2)
	signal.Notify(ch, os.Interrupt)
	select {
	case s := <-ch:
		_ = os.WriteFile(filepath.Join(dir, "signal-"+s.String()), []byte("1"), 0o644)
		os.Exit(0)
	case <-time.After(90 * time.Second):
		_ = os.WriteFile(filepath.Join(dir, "timeout"), []byte("1"), 0o644)
		os.Exit(3)
	}
}

type victim struct {
	pid  int
	dir  string
	done chan struct{}
}

// spawnVictim 起一个替身进程。
//
//   - ownConsole=false：继承测试进程的控制台（等同 CLI 模式下启动的服务端）；
//   - ownConsole=true：CREATE_NO_WINDOW，没有控制台（等同 GUI 父进程下无界面
//     进程，第 1、2 级都无从下手，只能靠强制结束收场）。
func spawnVictim(t *testing.T, ownConsole bool) *victim {
	t.Helper()

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestStopVictim")
	cmd.Env = append(os.Environ(), "SW_TEST_VICTIM=1", "SW_TEST_VICTIM_DIR="+dir)
	flags := uint32(windows.CREATE_NEW_PROCESS_GROUP)
	if ownConsole {
		flags |= windows.CREATE_NO_WINDOW
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}

	if err := cmd.Start(); err != nil {
		t.Fatalf("启动替身进程失败: %v", err)
	}
	v := &victim{pid: cmd.Process.Pid, dir: dir, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(v.done) }()
	t.Cleanup(func() {
		if proc.Alive(v.pid) {
			_ = cmd.Process.Kill()
		}
		select {
		case <-v.done:
		case <-time.After(5 * time.Second):
		}
	})

	// 等它就绪再动手：CreateProcess 刚返回时控制台可能还没建立（实测
	// 立即 AttachConsole 会拿到 The handle is invalid）。
	for i := 0; i < 200; i++ {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			return v
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("替身进程 %d 未就绪", v.pid)
	return nil
}

// v.marker 报告替身是否留下了某个标记文件。
func (v *victim) marker(name string) bool {
	_, err := os.Stat(filepath.Join(v.dir, name))
	return err == nil
}

// testHasConsole 报告测试进程自己有没有控制台。
//
// 这一条决定「共享控制台」用例走哪一级：有控制台时目标与本进程同一控制台，
// AttachConsole 会被拒绝，CTRL_BREAK 直接按进程组 ID 发；没有控制台时无从投递。
func testHasConsole() bool { return consoleProcessCount() > 0 }

// 第 1 级：共享控制台的子进程收到 CTRL_BREAK，自己走完退出流程。
//
// 这是 CLI 模式（在真实终端里跑 launcher）的路径，也是"最便宜"的一级。
func TestStopGracefulOnConsoleChild(t *testing.T) {
	if !testHasConsole() {
		t.Skip("测试进程没有控制台，CTRL_BREAK 无从投递（降级路径见无控制台用例）")
	}
	v := spawnVictim(t, false)

	mode, err := StopGraceful(v.pid, 15*time.Second)
	if err != nil {
		t.Fatalf("停止失败: %v", err)
	}
	if proc.Alive(v.pid) {
		t.Fatal("返回成功但进程还活着——不能假装停掉")
	}
	if mode != StopModeGraceful {
		t.Fatalf("同控制台的子进程应走第 1 级，实际报告 %q", mode)
	}
	if !v.marker("signal-interrupt") {
		t.Fatal("替身没有收到 CTRL_BREAK——第 1 级只是 API 返回成功，信号没送到")
	}
}

// 没有控制台的子进程：第 1、2 级都无从下手，必须如实降级到强制结束。
func TestStopGracefulFallsBackToForcedWithoutConsole(t *testing.T) {
	v := spawnVictim(t, true)

	mode, err := StopGraceful(v.pid, 15*time.Second)
	if err != nil {
		t.Fatalf("无控制台的进程也应能停掉: %v", err)
	}
	if proc.Alive(v.pid) {
		t.Fatal("返回成功但进程还活着")
	}
	if mode != StopModeForced {
		t.Fatalf("无控制台进程只能强制结束，实际报告 %q", mode)
	}
	if v.marker("signal-interrupt") {
		t.Fatal("报告强制结束，目标却收到了 CTRL_BREAK——返回值与事实不符")
	}
}

// StopMode 必须与实际发生的事一致：强制结束不能被包装成优雅退出，
// 而且代价（最多 5 分钟进度）必须出现在给用户看的文字里。
func TestStopModeDescribesForcedCost(t *testing.T) {
	v := spawnVictim(t, true)
	mode, err := StopGraceful(v.pid, 15*time.Second)
	if err != nil {
		t.Fatalf("停止失败: %v", err)
	}
	if mode != StopModeForced {
		t.Fatalf("实际走的是 %q，与预期不符", mode)
	}

	cost := StopModeForced.Describe()
	if !strings.Contains(cost, "5 分钟") {
		t.Fatalf("强制结束的文案必须写明最多丢 5 分钟进度，实际: %q", cost)
	}
	if strings.Contains(StopModeGraceful.Describe(), "丢失") {
		t.Fatal("优雅退出不该背强制结束的代价说明")
	}
	if !strings.Contains(StopModeGraceful.Describe(), "CTRL_BREAK") {
		t.Fatal("优雅退出的文案应说明用的是 CTRL_BREAK")
	}
}

// PID 已不存在：明确报错，不 panic，也不假装成功。
func TestStopGracefulMissingPID(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestStopVictim")
	cmd.Env = append(os.Environ(), "SW_TEST_VICTIM=1", "SW_TEST_VICTIM_DIR="+t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动临时进程失败: %v", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	if proc.Alive(pid) {
		t.Skip("PID 被系统复用，无法构造已死亡场景")
	}

	mode, err := StopGraceful(pid, 2*time.Second)
	if err == nil {
		t.Fatalf("对已退出的 PID 必须报错，实际返回 mode=%q", mode)
	}
	if mode != "" {
		t.Fatalf("失败时不该报告任何停止方式，实际 %q", mode)
	}
}

// PID 非法：立刻报错，不要拿 0/负数去 OpenProcess（0 会被当成"当前进程"）。
func TestStopGracefulInvalidPID(t *testing.T) {
	for _, pid := range []int{0, -1, -12345} {
		mode, err := StopGraceful(pid, time.Second)
		if err == nil {
			t.Fatalf("PID %d 必须报错", pid)
		}
		if mode != "" {
			t.Fatalf("PID %d 失败时不该报告停止方式，实际 %q", pid, mode)
		}
		if errors.Is(err, os.ErrNotExist) {
			t.Fatalf("PID %d 的错误不该被折叠成文件不存在: %v", pid, err)
		}
	}
}

// 停止同一个进程两次：第二次必须报"已经不在"，而不是假装又停了一次。
func TestStopGracefulSecondCallReportsGone(t *testing.T) {
	v := spawnVictim(t, true)
	if _, err := StopGraceful(v.pid, 15*time.Second); err != nil {
		t.Fatalf("第一次停止失败: %v", err)
	}
	mode, err := StopGraceful(v.pid, time.Second)
	if err == nil {
		t.Fatal("进程已经没了，第二次调用必须报错")
	}
	if mode != "" {
		t.Fatalf("第二次调用不该报告停止方式，实际 %q", mode)
	}
}

// 两个调用同时停同一个进程：进程必须真的没了，且不允许双双"成功"却没人动手。
func TestStopGracefulConcurrentIsConsistent(t *testing.T) {
	v := spawnVictim(t, true)

	var wg sync.WaitGroup
	modes := make([]StopMode, 2)
	errs := make([]error, 2)
	for i := range modes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			modes[i], errs[i] = StopGraceful(v.pid, 10*time.Second)
		}(i)
	}
	wg.Wait()

	if proc.Alive(v.pid) {
		t.Fatal("两个调用结束后进程仍然活着")
	}
	ok := 0
	for i := range modes {
		if errs[i] == nil {
			ok++
		}
	}
	if ok == 0 {
		t.Fatalf("至少要有一个调用成功: %v / %v", errs[0], errs[1])
	}
}
