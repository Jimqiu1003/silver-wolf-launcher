//go:build windows

package app

import "testing"

// 界面每 2 秒调用一次 Snapshot，它的耗时直接决定界面顺不顺。
// 这个基准跑在真实配置上（读本机的客户端/服务端/证书路径）。
func BenchmarkSnapshot(b *testing.B) {
	l := &Launcher{}
	// 预热缓存，量与稳定态一致
	if _, err := l.Snapshot(); err != nil {
		b.Fatalf("Snapshot: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := l.Snapshot(); err != nil {
			b.Fatal(err)
		}
	}
}

// 缓存未命中时的成本：每轮都重新解析三处版本信息。
func BenchmarkSnapshotColdCache(b *testing.B) {
	for i := 0; i < b.N; i++ {
		l := &Launcher{}
		if _, err := l.Snapshot(); err != nil {
			b.Fatal(err)
		}
	}
}
