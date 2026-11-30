//go:build windows

package patchproxy

import (
	"fmt"
	"net"
	"testing"
	"time"
)

// R3 的核心验收：空闲连接不能让 Stop 永久阻塞。
//
// 这条连接发完 TCP 握手就不再说话，正是浏览器/游戏的 keep-alive 连接形态。
// 旧实现只关监听器然后 wg.Wait()，这个 handler 会一直卡在 ReadRequest 上，
// Stop 就永远不返回，会话卡在「正在收尾」。
func TestStopClosesIdleConnections(t *testing.T) {
	p := &Proxy{}
	port, err := p.Start(0)
	if err != nil {
		t.Fatalf("启动失败: %v", err)
	}

	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()

	// 等 accept 把连接登记进 conns，否则 Stop 可能在登记前就跑完了
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		n := len(p.conns)
		p.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	done := make(chan struct{})
	start := time.Now()
	go func() {
		p.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(stopTimeout + 3*time.Second):
		t.Fatalf("Stop 被空闲连接阻塞超过 %s", stopTimeout+3*time.Second)
	}

	if elapsed := time.Since(start); elapsed > stopTimeout+2*time.Second {
		t.Fatalf("Stop 耗时 %s，超出预期", elapsed)
	}
}

func TestStopIsIdempotent(t *testing.T) {
	p := &Proxy{}
	if _, err := p.Start(0); err != nil {
		t.Fatal(err)
	}
	p.Stop()
	p.Stop() // 重复调用不应 panic，也不应再等一轮
}

// Stop 之后再进来的连接必须被直接关掉，而不是被登记进 wg。
func TestAcceptRejectsAfterStop(t *testing.T) {
	p := &Proxy{}
	port, err := p.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	p.Stop()

	// 监听器已关闭，连接会失败；这里只确认不会 panic 也不会挂住
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
	if err == nil {
		conn.Close()
	}
}
