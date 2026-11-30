package hsr

import "testing"

func BenchmarkFindServers(b *testing.B) {
	dir := `D:\06_Game-Lab\PrivateServers\HSR\Sandbox`
	for i := 0; i < b.N; i++ {
		_, _ = FindServers(dir)
	}
}

func BenchmarkServerRuntime(b *testing.B) {
	s := Server{Dir: `D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.7.0`}
	for i := 0; i < b.N; i++ {
		_, _ = s.Runtime()
	}
}
