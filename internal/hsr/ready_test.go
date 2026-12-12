package hsr

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// 服务端在端口 listen 之后、应用就绪之前会回 404。闸门必须等到 200。
//
// 这组测试锁的是 2026-12-01 那次真机故障：如果 WaitDispatchReady 在 404 上
// 就返回成功（或者根本不探测），游戏就会在服务端未就绪时被拉起，客户端拿到
// 404 后回落到官服——表面上"私服起来了"，实际进的是官服。
func TestWaitDispatchReadyWaitsUntil200(t *testing.T) {
	var ready atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != dispatchProbePath {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if !ready.Load() {
			// 模拟"路由在了但资源还在加载"：真实服务端此时也回 404。
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("YmFzZTY0"))
	}))
	defer srv.Close()

	port := srv.Listener.Addr().(*net.TCPAddr).Port

	// 先让它 404 一段时间，再放行。探测必须能跨过这个窗口。
	go func() {
		time.Sleep(1200 * time.Millisecond)
		ready.Store(true)
	}()

	start := time.Now()
	if err := WaitDispatchReady(context.Background(), port, 15*time.Second); err != nil {
		t.Fatalf("服务端就绪后应成功返回，实际: %v", err)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Fatalf("不该在服务端就绪前就返回，耗时 %s 说明没有真的等待", elapsed)
	}
}

func TestWaitDispatchReadyFailsWhenNeverReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port

	err := WaitDispatchReady(context.Background(), port, 2500*time.Millisecond)
	if err == nil {
		t.Fatal("一直 404 必须报错：否则游戏会在服务端未就绪时被拉起")
	}
}

// 200 但 body 为空，说明路由通了、数据还没准备好，仍算未就绪。
func TestWaitDispatchReadyRejectsEmptyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK) // 故意不写 body
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port

	if err := WaitDispatchReady(context.Background(), port, 2500*time.Millisecond); err == nil {
		t.Fatal("空响应体不应判定为就绪")
	}
}

// 端口没配时立刻报错，不要默默等 5 分钟。
func TestWaitDispatchReadyRejectsZeroPort(t *testing.T) {
	if err := WaitDispatchReady(context.Background(), 0, time.Second); err == nil {
		t.Fatal("端口为 0 应立刻报错")
	}
}

// 端口没进程在听时也必须失败，而不是当成"就绪"。
func TestWaitDispatchReadyFailsOnClosedPort(t *testing.T) {
	// 取一个刚释放的端口，保证没人监听。
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("无法取端口: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	if err := WaitDispatchReady(context.Background(), port, 2*time.Second); err == nil {
		t.Fatal("没有监听者时必须失败")
	}
}

func TestDispatchNeverFollowsRedirect(t *testing.T) {
	var hits atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("ok"))
	}))
	defer dest.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL, http.StatusFound)
	}))
	defer srv.Close()
	if dispatchAnswers(context.Background(), srv.Listener.Addr().(*net.TCPAddr).Port) || hits.Load() != 0 {
		t.Fatal("不能跟随重定向")
	}
}

func TestDispatchRespectsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()
	before := time.Now()
	if WaitDispatchReady(ctx, srv.Listener.Addr().(*net.TCPAddr).Port, time.Minute) == nil || time.Since(before) > 2*time.Second {
		t.Fatal("取消后未及时退出")
	}
}
