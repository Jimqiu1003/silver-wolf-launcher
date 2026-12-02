//go:build windows

package patchproxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// safeCacheKey 是路径安全边界：file_key 直接来自 URL 查询串，
// 放行 "../" 会让缓存写到目录外。
func TestSafeCacheKey(t *testing.T) {
	ok := []string{"CNPRODWin4.7.0", "CNPRODWin4_7_0", "abc-DEF.123", "4.7.0"}
	for _, k := range ok {
		if !safeCacheKey(k) {
			t.Errorf("应允许 %q", k)
		}
	}
	bad := []string{"", "..", "../etc/passwd", `..\win`, "a/b", "a\\b", "a:b", "a b", "a\x00b", "中文"}
	for _, k := range bad {
		if safeCacheKey(k) {
			t.Errorf("应拒绝 %q", k)
		}
	}
}

// storeSecurityBody 要同时写内存表与磁盘，且立刻可被读回。
func TestStoreSecurityBodyWritesCache(t *testing.T) {
	dir := t.TempDir()
	p, err := New("http://127.0.0.1:21000", PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.SetSecurityCacheDir(dir)

	const key = "CNPRODWin9.9.9"
	body := []byte(`{"CNPRODWin9.9.9":"blob","retcode":0}`)
	p.storeSecurityBody(key, body)

	if v, ok := securityBodies.Load(key); !ok {
		t.Fatal("内存表应记录该 key")
	} else if string(v.([]byte)) != string(body) {
		t.Fatal("内存内容不一致")
	}

	got, err := os.ReadFile(filepath.Join(dir, key+".json"))
	if err != nil {
		t.Fatalf("磁盘缓存应存在: %v", err)
	}
	if string(got) != string(body) {
		t.Fatalf("磁盘内容不一致: %q", got)
	}

	// 不应残留 .tmp；诊断日志文件不算缓存条目。
	var jsons, tmps int
	if entries, _ := os.ReadDir(dir); entries != nil {
		for _, e := range entries {
			switch {
			case strings.HasSuffix(e.Name(), ".tmp"):
				tmps++
			case strings.HasSuffix(e.Name(), ".json"):
				jsons++
			}
		}
	}
	if jsons != 1 {
		t.Fatalf("应只有一个 .json 缓存，实际 %d 个", jsons)
	}
	if tmps != 0 {
		t.Fatalf("不应残留 .tmp，实际 %d 个", tmps)
	}
}

// 非法 key 与空 body 都不得写入，避免污染缓存目录。
func TestStoreSecurityBodyRejectsUnsafe(t *testing.T) {
	dir := t.TempDir()
	p, err := New("http://127.0.0.1:21000", PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.SetSecurityCacheDir(dir)

	p.storeSecurityBody("../escape", []byte("x"))
	p.storeSecurityBody("", []byte("x"))
	p.storeSecurityBody("OK", nil)

	var jsons []string
	if entries, _ := os.ReadDir(dir); entries != nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				jsons = append(jsons, e.Name())
			}
		}
	}
	if len(jsons) != 0 {
		t.Fatalf("不应写入任何缓存文件，实际 %v", jsons)
	}
	// 目录外也不能出现被写出的文件
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.json")); err == nil {
		t.Fatal("非法 key 写出了目录外的文件")
	}
}

// 没有设置缓存目录时，只能写内存，不能 panic。
func TestStoreSecurityBodyMemoryOnly(t *testing.T) {
	p, err := New("http://127.0.0.1:21000", PatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p.storeSecurityBody("MEMONLY", []byte("y"))
	if _, ok := securityBodies.Load("MEMONLY"); !ok {
		t.Fatal("内存表应记录")
	}
}
