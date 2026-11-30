package netenv

import "testing"

func BenchmarkDetect(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Detect()
	}
}
