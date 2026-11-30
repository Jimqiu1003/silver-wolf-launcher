//go:build windows

package session

import (
	"net"
	"os"
	"testing"
)

// 端口归属：自己绑一个监听，冒充「陌生进程占着端口」。
func TestPortOwnerCheckDetectsForeignProcess(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// 认定为「没有服务端在跑」→ 端口有人监听但不是我们的 → 必须报错
	if err := portOwnerCheck(port, 0, 0, false); err == nil {
		t.Fatal("端口被陌生进程占用时应报错")
	}

	// 认定持有者就是我们 → 通过
	if err := portOwnerCheck(port, 0, os.Getpid(), false); err != nil {
		t.Fatalf("持有者匹配时不应报错: %v", err)
	}

	// 启动后校验：端口无人监听必须报错
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := closed.Addr().(*net.TCPAddr).Port
	closed.Close()
	if err := portOwnerCheck(closedPort, 0, os.Getpid(), true); err == nil {
		t.Fatal("启动后端口没监听应报错")
	}
}

// 端口空闲时启动前检查应放行（稍后由会话自己启动服务端）。
func TestPortOwnerCheckAllowsFreePort(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	if err := portOwnerCheck(port, 0, 0, false); err != nil {
		t.Fatalf("空闲端口应放行: %v", err)
	}
}
