package hsr

import (
	"testing"
	"time"
)

// 状态展示每两秒查一次端口，这里量清楚两种方式的真实成本。
// 注意：loopback 上端口未监听时 connect 会立刻被拒绝，不是等超时——
// 所以「查表更快」的收益主要来自少一次连接，而不是省掉等待。
func BenchmarkTCPListeningClosed(b *testing.B) {
	for i := 0; i < b.N; i++ {
		TCPListening(1)
	}
}

func BenchmarkTCPOpenClosed(b *testing.B) {
	for i := 0; i < b.N; i++ {
		TCPOpen(1, 300*time.Millisecond)
	}
}
