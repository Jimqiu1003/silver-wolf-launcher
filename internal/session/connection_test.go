//go:build windows

package session

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"silver-wolf-launcher/internal/netenv"
	patchproxy "silver-wolf-launcher/internal/upstream/cyrene/patchproxy"
)

func TestBootNeedsNewCompleteLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.log")
	write := func(s string) {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err = f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	write("[12:00:00][Program] 启动完成！\n")
	marker := newServerTail(p)
	write("[12:01:00][DispatchServer] Client request: query_dispatch\n[12:01:01][Program] 启动完")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if waitInitialized(ctx, marker) == nil {
		t.Fatal("不能采信旧启动记录或未完成行")
	}
	write("成！用时 4.23s\r\n")
	ctx2, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := waitInitialized(ctx2, marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, 0); err != nil {
		t.Fatal(err)
	}
	if marker.read(func(string) {}) == nil {
		t.Fatal("截断后不应重读旧数据")
	}
}

func TestConnectionRequiresSameLocalPlayer(t *testing.T) {
	e := evidence{}
	for _, line := range []string{
		"[22:45:43][DispatchServer] Client request: query_dispatch",
		"[22:45:43][Program] 启动完成！",
		"[22:45:44][GameServer] Accepting game handshake from 127.0.0.1:12345. conv_id=1",
		"[22:45:44][GameServer] PlayerGetToken accepted. remote=127.0.0.1:123456 uid=0",
		"[22:45:44][GameServer] 127.0.0.1:12345 key exchange successful",
		"[22:45:44][GameServer] PlayerGetToken accepted. remote=127.0.0.1:12345 uid=0",
		"[22:45:44][GameServer] 127.0.0.1:12346 key exchange successful",
	} {
		e.observe(line)
		if e.confirmed {
			t.Fatalf("误报 %s", line)
		}
	}
	e.observe("[22:45:45][GameServer] 127.0.0.1:12345 key exchange successful")
	if !e.confirmed || e.result(time.Minute, true, true).Stage != "confirmed" {
		t.Fatal("遗漏已确认的连接")
	}
	if e.result(time.Minute, true, false).Stage != "offline" {
		t.Fatal("服务端已退出")
	}
}

// 4.8.0 默认日志级别下只有 Info 级的「玩家 N 已从 127.0.0.1:port 连接」
// （或 CHT / 英文）；旧 Debug 行不再输出。必须能据此确认本地玩家连接，
// 但不能把非回环地址当成确认。
func TestConnectionConfirmsFromPlayerConnectedLog(t *testing.T) {
	for _, line := range []string{
		"[18:51:04][GameServer] 玩家 10002 已从 127.0.0.1:49788 连接。",
		"[18:51:04][GameServer] 玩家 10002 已從 127.0.0.1:49788 連線。",
		"[18:51:04][GameServer] Player 10002 connected from 127.0.0.1:49788.",
	} {
		e := evidence{}
		e.observe(line)
		if !e.confirmed || e.result(time.Minute, true, true).Stage != "confirmed" {
			t.Fatalf("应确认本地玩家连接: %s", line)
		}
	}
	e := evidence{}
	e.observe("[18:51:04][GameServer] 玩家 10002 已从 192.168.1.20:49788 连接。")
	if e.confirmed {
		t.Fatal("非回环地址不应确认本地连接")
	}
}

func TestNoFalseSuccessFromProbes(t *testing.T) {
	r := &runner{out: io.Discard}
	for _, v := range []patchproxy.Event{
		{Route: patchproxy.RouteRedirect, Method: http.MethodHead, Path: "/query_dispatch", Status: 200},
		{Route: patchproxy.RouteRedirect, Method: http.MethodGet, Path: "/query_dispatch", Status: 404},
		{Route: patchproxy.RouteRedirect, Method: http.MethodPost, Path: "/logs", Status: 200},
	} {
		r.handleEvent(v)
	}
	if r.clientDispatch.Load() {
		t.Fatal("探测、失败或日志请求不能视为分发")
	}
	r.handleEvent(patchproxy.Event{Route: patchproxy.RouteRedirect, Method: "GET", Path: "/query_dispatch", Status: 200})
	if !r.clientDispatch.Load() {
		t.Fatal("未识别客户端请求")
	}
	e := evidence{}
	if e.result(time.Minute, true, true).Stage != "delayed" {
		t.Fatal("延迟未报告")
	}
	if e.result(time.Minute, false, true).Stage != "unknown" {
		t.Fatal("缺日志应为未知")
	}
	e.dispatch = true
	if c := e.result(time.Minute, true, true); c.Confirmed || c.Stage != "dispatch" {
		t.Fatal(c)
	}
}

func TestProxyPorts(t *testing.T) {
	addr := "http=127.0.0.1:7900; https=localhost:7897;socks=10.0.0.1:9000;127.0.0.1:99999"
	if len(proxyPorts(netenv.Report{ProxyAddr: addr})) > 0 {
		t.Fatal("proxy disabled")
	}
	p := proxyPorts(netenv.Report{ProxyOn: true, ProxyAddr: addr})
	if len(p) != 2 || p[0] != 7900 || p[1] != 7897 {
		t.Fatal(p)
	}
}
