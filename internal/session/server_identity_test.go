//go:build windows

package session

import (
	"errors"
	"testing"

	"silver-wolf-launcher/internal/proc"
)

func fakeList(items ...proc.Info) func() ([]proc.Info, error) {
	return func() ([]proc.Info, error) { return items, nil }
}

func okPath(p string) func(int) (string, error) {
	return func(int) (string, error) { return p, nil }
}

// 没有服务端 → 不是错误，只是「没在跑」。
func TestFindServerNone(t *testing.T) {
	p, running, err := findServerIn(fakeList(), okPath("x"))
	if err != nil || running || p != nil {
		t.Fatalf("应返回 (nil,false,nil)，实际 (%v,%v,%v)", p, running, err)
	}
}

func TestFindServerSingle(t *testing.T) {
	p, running, err := findServerIn(
		fakeList(proc.Info{Name: "March7thHoney", Pid: 123}),
		okPath(`D:\x\March7thHoney.exe`),
	)
	if err != nil || !running {
		t.Fatalf("应找到: running=%v err=%v", running, err)
	}
	if p.Pid != 123 || p.Path != `D:\x\March7thHoney.exe` {
		t.Fatalf("结果不对: %+v", p)
	}
}

// 多个同名进程 → 必须拒绝选择，而不是随便挑第一个。
func TestFindServerAmbiguous(t *testing.T) {
	_, running, err := findServerIn(
		fakeList(
			proc.Info{Name: "March7thHoney", Pid: 1},
			proc.Info{Name: "March7thHoney", Pid: 2},
		),
		okPath("x"),
	)
	if err == nil {
		t.Fatal("多个同名进程应报错")
	}
	if !errors.Is(err, ErrAmbiguousServer) {
		t.Fatalf("应返回 ErrAmbiguousServer，实际 %v", err)
	}
	if !running {
		t.Fatal("应报告「有服务端在跑」")
	}
}

// 读不到路径 → 同样拒绝：身份不明就不该继续。
func TestFindServerUnreadablePath(t *testing.T) {
	_, running, err := findServerIn(
		fakeList(proc.Info{Name: "March7thHoney", Pid: 7}),
		func(int) (string, error) { return "", errors.New("拒绝访问") },
	)
	if err == nil {
		t.Fatal("读不到路径应报错")
	}
	if !running {
		t.Fatal("应报告「有服务端在跑」")
	}
}

// 路径为空也算身份不明。
func TestFindServerEmptyPath(t *testing.T) {
	if _, _, err := findServerIn(
		fakeList(proc.Info{Name: "March7thHoney", Pid: 7}),
		func(int) (string, error) { return "", nil },
	); err == nil {
		t.Fatal("空路径应报错")
	}
}
