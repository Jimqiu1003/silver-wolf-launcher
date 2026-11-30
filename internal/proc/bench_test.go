//go:build windows

package proc

import "testing"

// 界面每 2 秒刷新一次状态，原来对每个目标各做一次全表扫描。
// 这里量清楚「一次扫描找多个名字」能省多少。
func BenchmarkFindByNameTwoCalls(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = FindByName("StarRail")
		_, _ = FindByName("March7thHoney")
	}
}

func BenchmarkFindByNameOneCall(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = FindByName("StarRail", "March7thHoney")
	}
}
