//go:build windows

package proc

import (
	"os"
	"strings"
	"testing"
)

// 我们自己一定在进程表里。这条用例同时守住两件事：
//   - 快照遍历能读到名字（曾经只调 Process32Next 会漏掉第一条）
//   - 名字匹配不区分大小写、且自动去掉 .exe
func TestFindByNameFindsSelf(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(strings.ToLower(baseName(exe)), ".exe")

	found, err := FindByName(base)
	if err != nil {
		t.Fatalf("FindByName: %v", err)
	}

	want := os.Getpid()
	for _, p := range found {
		if p.Pid == want {
			return
		}
	}
	t.Fatalf("没找到自身 pid=%d（查询名 %q，命中 %d 个）", want, base, len(found))
}

func TestFindByNameIsCaseInsensitive(t *testing.T) {
	exe, _ := os.Executable()
	base := strings.TrimSuffix(baseName(exe), ".exe")

	if _, err := FindByName(strings.ToUpper(base)); err != nil {
		t.Fatalf("大写名应可用: %v", err)
	}
	// 带 .exe 后缀也应能匹配
	if _, err := FindByName(base + ".exe"); err != nil {
		t.Fatalf(".exe 后缀应可用: %v", err)
	}
}

func TestFindByNameNoNames(t *testing.T) {
	found, err := FindByName()
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("不传名字应返回空, got %v", found)
	}
}

func TestFindByNameMiss(t *testing.T) {
	found, err := FindByName("this-process-does-not-exist-9f3a")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("不应命中, got %v", found)
	}
}

func TestAlive(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Fatal("自身应判定为存活")
	}
	if Alive(0) {
		t.Fatal("pid 0 不应判定为存活")
	}
}

func baseName(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// ImagePath 必须返回真实存在的 exe 路径——R2 靠它判断「跑的是哪个版本的服务端」。
func TestImagePath(t *testing.T) {
	p, err := ImagePath(os.Getpid())
	if err != nil {
		t.Fatalf("读取自身路径失败: %v", err)
	}
	if !strings.HasSuffix(strings.ToLower(p), ".exe") {
		t.Fatalf("路径不像可执行文件: %q", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("返回的路径不存在: %v", err)
	}
}

func TestImagePathInvalidPID(t *testing.T) {
	if _, err := ImagePath(0); err == nil {
		t.Fatal("pid 0 应报错")
	}
}
