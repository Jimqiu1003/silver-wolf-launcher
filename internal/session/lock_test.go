//go:build windows

package session

import (
	"errors"
	"os"
	"testing"
)

// 同一进程里连续取锁也必须互斥——共享模式 0 是进程级的，
// 换句话说连自己都抢不到，这正是我们要的语义。
func TestLockExclusive(t *testing.T) {
	useTempStatusDir(t)
	l1, err := AcquireLock()
	if err != nil {
		t.Fatalf("第一次取锁应成功: %v", err)
	}

	if _, err := AcquireLock(); !errors.Is(err, ErrSessionBusy) {
		l1.Release()
		t.Fatalf("第二次取锁应返回 ErrSessionBusy，实际 %v", err)
	}

	l1.Release()

	l2, err := AcquireLock()
	if err != nil {
		t.Fatalf("释放后应能再取: %v", err)
	}
	l2.Release()
}

func TestLockReleaseIsIdempotent(t *testing.T) {
	useTempStatusDir(t)
	l, err := AcquireLock()
	if err != nil {
		t.Fatal(err)
	}
	l.Release()
	l.Release() // 重复释放不应 panic
	var nilLock *Lock
	nilLock.Release() // 空指针也不应 panic
}

func TestStatusRoundTrip(t *testing.T) {
	useTempStatusDir(t)
	t.Cleanup(func() { _ = ClearStatus() })
	_ = ClearStatus()

	if _, ok, err := ReadStatus(); err != nil || ok {
		t.Fatalf("初始应无状态: ok=%v err=%v", ok, err)
	}

	want := Status{Mode: "private", Phase: "running", PID: os.Getpid(), Message: "测试", GamePID: 1234}
	if err := WriteStatus(want); err != nil {
		t.Fatal(err)
	}

	got, ok, err := ReadStatus()
	if err != nil || !ok {
		t.Fatalf("应能读到状态: ok=%v err=%v", ok, err)
	}
	if got.Mode != want.Mode || got.Phase != want.Phase || got.PID != want.PID || got.GamePID != want.GamePID {
		t.Fatalf("往返不一致: %+v", got)
	}
	if got.Since == "" {
		t.Fatal("Since 应自动填充")
	}

	// 覆盖写：状态文件是高频更新的，必须能原地替换
	want.Phase = "cleaning"
	if err := WriteStatus(want); err != nil {
		t.Fatalf("覆盖写失败: %v", err)
	}
	got, _, _ = ReadStatus()
	if got.Phase != "cleaning" {
		t.Fatalf("覆盖写未生效: %+v", got)
	}

	if err := ClearStatus(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := ReadStatus(); ok {
		t.Fatal("清除后不应还能读到")
	}
	// 重复清除不应报错
	if err := ClearStatus(); err != nil {
		t.Fatalf("重复清除应无错: %v", err)
	}
}

// 半截 JSON（比如上次写到一半被杀）不能让读取方崩，按「没有状态」处理。
// 损坏的状态文件必须**报错**，不能当成「没有状态」。
//
// 这条测试原先断言的是相反的语义（"按无状态处理"），那正是 R6-07 记录的缺陷：
// 把读取失败折叠成 false，会让「状态读不出来」被上层理解成「当前空闲」，
// 进而允许替换正在运行的程序。断言已按修正后的行为更新。
func TestReadStatusReportsCorruptFile(t *testing.T) {
	useTempStatusDir(t)
	t.Cleanup(func() { _ = ClearStatus() })
	p := StatusPath()
	if err := os.WriteFile(p, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, ok, err := ReadStatus()
	if err == nil {
		t.Fatal("损坏的状态文件应返回错误")
	}
	if ok {
		t.Fatal("损坏时不应报告为有效状态")
	}
}
