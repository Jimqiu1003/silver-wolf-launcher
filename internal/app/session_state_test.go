//go:build windows

package app

import (
	"os"
	"testing"

	"silver-wolf-launcher/internal/session"
)

// 状态文件里记的进程已经死了（会话被强杀、UAC 取消、崩溃），
// 必须判为「没有会话」，并把陈旧文件清掉——否则界面会被永久锁死。
func TestActiveSessionIgnoresDeadPID(t *testing.T) {
	// 用临时 AppData：会话状态与锁都在 config.Dir() 下，碰真实目录会让
	// 测试依赖机器状态（真实目录被占用时连打开都失败）。
	useTempConfigDir(t)
	t.Cleanup(func() { _ = session.ClearStatus() })
	_ = session.ClearStatus()

	// 999999 几乎不可能是活着的进程
	if err := session.WriteStatus(session.Status{Mode: "private", Phase: "running", PID: 999999}); err != nil {
		t.Fatal(err)
	}

	l := &Launcher{}
	if _, ok := l.activeSession(); ok {
		t.Fatal("PID 已死不应判为活跃会话")
	}
	if _, exists, _ := session.ReadStatus(); exists {
		t.Fatal("陈旧状态应被清除")
	}
}

func TestActiveSessionRecognizesLivePID(t *testing.T) {
	useTempConfigDir(t)
	t.Cleanup(func() { _ = session.ClearStatus() })
	_ = session.ClearStatus()

	if err := session.WriteStatus(session.Status{
		Mode: "official", Phase: "running", PID: os.Getpid(), Message: "测试",
	}); err != nil {
		t.Fatal(err)
	}

	l := &Launcher{}
	st, ok := l.activeSession()
	if !ok {
		t.Fatal("活着的 PID 应判为活跃会话")
	}
	if st.Mode != "official" || st.Phase != "running" {
		t.Fatalf("会话内容不对: %+v", st)
	}
}

// 没有状态文件时就是没有会话，不能因为读失败就当成有会话。
func TestActiveSessionWithoutStatus(t *testing.T) {
	useTempConfigDir(t)
	t.Cleanup(func() { _ = session.ClearStatus() })
	_ = session.ClearStatus()

	l := &Launcher{}
	if _, ok := l.activeSession(); ok {
		t.Fatal("无状态文件时不应判为活跃会话")
	}
}
