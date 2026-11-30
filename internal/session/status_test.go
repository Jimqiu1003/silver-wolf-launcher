//go:build windows

package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// 并发写状态：最终文件必须是完整合法的 JSON，且不留下临时文件。
//
// 旧实现用固定的 "<path>.tmp"，两个进程同时写会互相踩，
// 其中一方提交的可能是另一方写了一半的内容。
func TestWriteStatusConcurrent(t *testing.T) {
	dir := useTempStatusDir(t)

	const writers = 20
	var wg sync.WaitGroup
	errs := make([]error, writers)

	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			errs[n] = WriteStatus(Status{
				Mode:    "private",
				Phase:   "running",
				PID:     1000 + n,
				Message: strings.Repeat("x", 200),
			})
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("第 %d 个写入失败: %v", i, err)
		}
	}

	// 最终内容必须可解析
	st, ok, err := ReadStatus()
	if err != nil {
		t.Fatalf("最终状态读不出来（写入过程产生了损坏文件）: %v", err)
	}
	if !ok {
		t.Fatal("应有最终状态")
	}
	if st.PID < 1000 || st.PID >= 1000+writers {
		t.Fatalf("最终状态的 PID 不在预期范围: %d", st.PID)
	}

	// 不应残留临时文件
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}

// 同一会话反复更新时，SessionID 必须保持不变。
func TestSessionIDIsStableWithinSession(t *testing.T) {
	useTempStatusDir(t)

	if err := WriteStatus(Status{Mode: "private", Phase: "starting", PID: 4242}); err != nil {
		t.Fatal(err)
	}
	first, _, _ := ReadStatus()
	if first.SessionID == "" {
		t.Fatal("应生成会话标识")
	}

	if err := WriteStatus(Status{Mode: "private", Phase: "running", PID: 4242}); err != nil {
		t.Fatal(err)
	}
	second, _, _ := ReadStatus()
	if second.SessionID != first.SessionID {
		t.Fatalf("同一会话的标识应稳定：%q → %q", first.SessionID, second.SessionID)
	}
}

// 不同进程写的时候，标识必须换新——否则无法分辨「另一场会话覆盖了记录」。
func TestSessionIDChangesAcrossProcesses(t *testing.T) {
	useTempStatusDir(t)

	if err := WriteStatus(Status{Mode: "private", Phase: "running", PID: 1111}); err != nil {
		t.Fatal(err)
	}
	a, _, _ := ReadStatus()

	if err := WriteStatus(Status{Mode: "private", Phase: "running", PID: 2222}); err != nil {
		t.Fatal(err)
	}
	b, _, _ := ReadStatus()

	if a.SessionID == b.SessionID {
		t.Fatal("不同 PID 应有不同的会话标识")
	}
}

// 状态文件被别的东西写坏之后，读取必须报错而不是静默当成空闲。
func TestReadStatusReportsCorruption(t *testing.T) {
	dir := useTempStatusDir(t)
	p := filepath.Join(dir, "session.state.json")
	if err := os.WriteFile(p, []byte(`{"mode":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadStatus(); err == nil {
		t.Fatal("损坏的状态文件应返回错误")
	}
}

// 大量写入后内容仍然自洽（顺带覆盖「先删后改名」改掉之后的原子性）。
func TestStatusRoundTripAfterManyWrites(t *testing.T) {
	useTempStatusDir(t)
	for i := 0; i < 50; i++ {
		if err := WriteStatus(Status{Mode: "official", Phase: "running", PID: 9000 + i, Message: fmt.Sprint(i)}); err != nil {
			t.Fatalf("第 %d 次写入失败: %v", i, err)
		}
	}
	st, ok, err := ReadStatus()
	if err != nil || !ok {
		t.Fatalf("应可读: ok=%v err=%v", ok, err)
	}
	if st.Message != "49" {
		t.Fatalf("最终应为最后一次写入，实际 %q", st.Message)
	}
}
