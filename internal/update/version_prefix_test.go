package update

import "testing"

// 版本比较必须能处理真实世界的 tag 形态。
//
// 这组测试来自一个真实缺陷：早期 splitVersion 先按 "-" 截断后缀，
// 于是 "prod-4.7.0" 被切成 "prod" 并按 0 处理，
// prod-4.7.0 与 prod-4.6.0 被判为相等 —— March7thHoney 的 prod-* 通道
// 会永远显示"已是最新"，U4 的双通道就完全失效。
func TestComparePrefixedVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int // -1 / 0 / 1
	}{
		// 普通形态
		{"1.2.3", "1.2.3", 0},
		{"1.2.3", "1.2.4", -1},
		{"1.10.0", "1.9.0", 1},
		{"v1.2.3", "1.2.3", 0},
		{"v1.3.0", "v1.2.9", 1},

		// prod-* 前缀：March7thHoney 的实际 tag 形态
		{"prod-4.7.0", "prod-4.6.0", 1},
		{"prod-4.6.0", "prod-4.7.0", -1},
		{"prod-4.7.0", "prod-4.7.0", 0},
		{"prod-4.10.0", "prod-4.9.0", 1},

		// 其他前缀
		{"release-2.0.1", "release-2.0.0", 1},
		{"beta-1.0.0", "1.0.0", 0},

		// 预发布后缀仍要被忽略
		{"4.7.0-rc1", "4.7.0", 0},
		{"4.7.0+build5", "4.7.0", 0},
		{"prod-4.7.0-rc1", "prod-4.7.0", 0},

		// 位数不同
		{"1.2", "1.2.0", 0},
		{"1.2.1", "1.2", 1},
	}

	for _, c := range cases {
		got := Compare(c.a, c.b)
		// 归一化到 -1/0/1 比较
		norm := 0
		switch {
		case got < 0:
			norm = -1
		case got > 0:
			norm = 1
		}
		if norm != c.want {
			t.Errorf("Compare(%q, %q) = %d（归一化 %d），期望 %d", c.a, c.b, got, norm, c.want)
		}
	}
}

// 解析结果本身也要正确（防止 Compare 恰好相等却是因为两边都解析失败）。
func TestSplitVersionParsesPrefixes(t *testing.T) {
	cases := map[string][]int{
		"1.2.3":          {1, 2, 3},
		"v1.2.3":         {1, 2, 3},
		"prod-4.7.0":     {4, 7, 0},
		"release-2.0.1":  {2, 0, 1},
		"prod-4.7.0-rc1": {4, 7, 0},
		"1.2.beta":       {1, 2, 0},
	}
	for in, want := range cases {
		got := splitVersion(in)
		if len(got) != len(want) {
			t.Errorf("splitVersion(%q) = %v，期望 %v", in, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("splitVersion(%q) = %v，期望 %v", in, got, want)
				break
			}
		}
	}
}

// 极端输入不能 panic。
func TestSplitVersionEdgeCases(t *testing.T) {
	for _, in := range []string{"", "   ", "abc", "-1", "+", "v", "...", "prod-", "0.0.0"} {
		_ = splitVersion(in) // 不 panic 即通过
	}
}
