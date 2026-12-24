package session

import (
	"strings"
	"testing"

	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/netenv"
)

// 系统代理 / VPN 开启时给出提醒但不阻断启动（启动器不修改用户设置）。
func TestSystemProxyWarning(t *testing.T) {
	if got := systemProxyWarning(netenv.Report{ProxyOn: false}); got != "" {
		t.Fatalf("未开启系统代理时不应提醒，实际: %q", got)
	}
	got := systemProxyWarning(netenv.Report{ProxyOn: true, ProxyAddr: "127.0.0.1:7897"})
	if !strings.Contains(got, "127.0.0.1:7897") || !strings.Contains(got, "系统代理") {
		t.Fatalf("应说明系统代理地址与影响，实际: %q", got)
	}
	if got := systemProxyWarning(netenv.Report{ProxyOn: true, ProxyUnknown: true}); got != "" {
		t.Fatalf("读取失败时不应提醒，实际: %q", got)
	}
}

// BuildEnv 的每个键都对应一个真实故障模式，漏一个就登不上。
func TestBuildEnv(t *testing.T) {
	env := BuildEnv("127.0.0.1:58191", "http://127.0.0.1:21000", `C:\temp\ClientSecretKey.ec2b`)

	want := map[string]string{
		"CYRENE_PROXY":      "127.0.0.1:58191",
		"CYRENE_WEB_TARGET": "http://127.0.0.1:21000",
		"CYRENE_EC2B_FILE":  `C:\temp\ClientSecretKey.ec2b`,
		"HTTP_PROXY":        "http://127.0.0.1:58191",
		"HTTPS_PROXY":       "http://127.0.0.1:58191",
	}
	for k, v := range want {
		if env[k] != v {
			t.Errorf("%s = %q, want %q", k, env[k], v)
		}
	}

	if value, ok := env["ALL_PROXY"]; !ok || value != "" {
		t.Fatal("游戏不应继承父进程的 ALL_PROXY")
	}
	// NO_PROXY 必须覆盖 loopback：否则客户端请求 127.0.0.1:21000 上的
	// gateway 会先发给自己再绕回来，变成 HEAD/405 之类的错误请求。
	for _, must := range []string{"127.0.0.1", "localhost", "::1"} {
		if !strings.Contains(env["NO_PROXY"], must) {
			t.Errorf("NO_PROXY 缺少 %s: %q", must, env["NO_PROXY"])
		}
	}
}

// 服务端 stdout 绝不能写进它自己的 Config/Logs，否则它会因打包该目录而退出。
func TestServerLogPathAvoidsServerConfigDir(t *testing.T) {
	serverDir := `D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.7.0`
	got := hsr.ServerLogPath(serverDir)

	if strings.Contains(strings.ToLower(got), "config") {
		t.Fatalf("日志路径不应落在服务端 Config 目录: %s", got)
	}
	if !strings.Contains(got, "March7thHoney-4.7.0") {
		t.Fatalf("日志名应能区分服务端版本: %s", got)
	}
}
