//go:build windows

package win

import (
	"strings"
	"testing"
)

func TestSplitEnv(t *testing.T) {
	cases := []struct {
		in  string
		key string
		val string
		ok  bool
	}{
		{"PATH=C:\\Windows", "PATH", `C:\Windows`, true},
		{"NO_PROXY=127.0.0.1,localhost", "NO_PROXY", "127.0.0.1,localhost", true},
		{"CYRENE_PROXY=", "CYRENE_PROXY", "", true},
		{"novalue", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		k, v, ok := splitEnv(c.in)
		if ok != c.ok || k != c.key || v != c.val {
			t.Errorf("splitEnv(%q) = (%q,%q,%v), want (%q,%q,%v)",
				c.in, k, v, ok, c.key, c.val, c.ok)
		}
	}
}

// 关键行为：overrides 必须替换同名变量而不是追加一份。
// 追加会让进程同时看到两个 CYRENE_PROXY，取值取决于实现细节。
func TestBuildEnvBlockOverrides(t *testing.T) {
	// 放一个与 override 同名的变量进当前进程环境
	key := "SILVERWOLF_TEST_OVERRIDE"
	t.Setenv(strings.ToLower(key), "old-value")

	block := buildEnvBlock(map[string]string{key: "new-value"})
	if len(block) == 0 {
		t.Fatal("环境块为空")
	}

	var found []string
	var cur []rune
	for _, u := range block {
		if u == 0 {
			if len(cur) > 0 {
				found = append(found, string(cur))
				cur = cur[:0]
			}
			continue
		}
		cur = append(cur, rune(u))
	}

	var matches []string
	for _, e := range found {
		if strings.HasPrefix(strings.ToUpper(e), key+"=") {
			matches = append(matches, e)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("同名变量出现 %d 次（应恰好 1 次）: %v", len(matches), matches)
	}
	if matches[0] != key+"=new-value" {
		t.Fatalf("取值为 %q, want %q", matches[0], key+"=new-value")
	}
}
