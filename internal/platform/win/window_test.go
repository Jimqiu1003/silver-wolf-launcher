package win

import "testing"

// CloseMainWindow 只负责"请求关闭"，不能假装成功。
//
// 这里的边界很要紧：StopServer 依赖它来决定"要不要等游戏退出"。
// 如果它对不存在的 PID 也返回成功，上层就会白等 45 秒然后报一个
// 与事实不符的错；如果它对 PID 0 返回成功，就会去枚举所有窗口。
func TestCloseMainWindowRejectsZeroPID(t *testing.T) {
	if _, err := CloseMainWindow(0); err == nil {
		t.Fatal("PID 0 必须报错")
	}
}

func TestCloseMainWindowFailsForMissingProcess(t *testing.T) {
	// 取一个几乎不可能存在的 PID（Windows PID 是 4 的倍数，且远小于这个值）。
	const bogus = 0x7FFFFFF0
	n, err := CloseMainWindow(bogus)
	if err == nil {
		t.Fatalf("不存在的进程必须报错，实际返回 n=%d", n)
	}
	if n != 0 {
		t.Fatalf("找不到窗口时计数必须为 0，实际 %d", n)
	}
}

// 当前进程自己可能没有可见顶层窗口（测试里通常如此）。
// 无论有没有，函数都必须有明确返回值而不是 panic。
func TestCloseMainWindowOnSelfDoesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("不能 panic: %v", r)
		}
	}()
	_, _ = CloseMainWindow(uint32(0x00000001)) // 系统空闲进程，必然没有窗口
}
