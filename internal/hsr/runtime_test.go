package hsr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleConfig = `{
  "HttpServer": {
    "BindAddress": "127.0.0.1",
    "PublicAddress": "127.0.0.1",
    "Port": 21000,
    "UseSSL": false
  },
  "GameServer": {
    "BindAddress": "127.0.0.1",
    "PublicAddress": "127.0.0.1",
    "Port": 23301,
    "GameServerId": "March7th_Honey",
    "GameServerName": "Jim HSR 4.7 Sandbox"
  },
  "Path": { "DatabasePath": "Config/Database" },
  "Database": { "DatabaseType": "sqlite", "DatabaseName": "March7thHoney.db" }
}`

func writeServer(t *testing.T, cfg string) Server {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "March7thHoney.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return Server{Dir: dir, Name: "March7thHoney-4.7.0"}
}

func TestRuntimeParsesServerConfig(t *testing.T) {
	s := writeServer(t, sampleConfig)

	rt, err := s.Runtime()
	if err != nil {
		t.Fatalf("Runtime: %v", err)
	}
	if rt.HTTPPort != 21000 || rt.GamePort != 23301 {
		t.Fatalf("端口解析错误: %+v", rt)
	}
	if rt.GameServerID != "March7th_Honey" {
		t.Fatalf("GameServerID = %q", rt.GameServerID)
	}
	if rt.DatabaseType != "sqlite" || rt.DatabaseName != "March7thHoney.db" {
		t.Fatalf("数据库字段错误: %+v", rt)
	}
	if rt.Address() != "127.0.0.1:21000" {
		t.Fatalf("Address = %q", rt.Address())
	}
	if rt.DatabaseDir != filepath.Join(s.Dir, "Config", "Database") {
		t.Fatalf("DatabaseDir = %q", rt.DatabaseDir)
	}
}

func TestRuntimeMissingConfig(t *testing.T) {
	dir := t.TempDir()
	s := Server{Dir: dir, Name: "x"}
	if _, err := s.Runtime(); err == nil {
		t.Fatal("缺 Config.json 应报错")
	}
}

// 端口不一致必须报错并给出两个具体数字：它的实际表现是「服务端没起来」，
// 不给数字的话根本没法归因。
func TestCheckPorts(t *testing.T) {
	s := writeServer(t, sampleConfig)
	rt, err := s.Runtime()
	if err != nil {
		t.Fatal(err)
	}

	if err := rt.CheckPorts(21000, 23301); err != nil {
		t.Fatalf("一致时不应报错: %v", err)
	}
	if err := rt.CheckPorts(0, 0); err != nil {
		t.Fatalf("0 表示不检查: %v", err)
	}

	err = rt.CheckPorts(21001, 23301)
	if err == nil {
		t.Fatal("HTTP 端口不一致应报错")
	}
	for _, want := range []string{"21001", "21000", "http-port"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息缺少 %q: %v", want, err)
		}
	}

	err = rt.CheckPorts(21000, 23302)
	if err == nil {
		t.Fatal("游戏端口不一致应报错")
	}
	if !strings.Contains(err.Error(), "game-port") {
		t.Errorf("错误信息缺少修复提示: %v", err)
	}
}

// PublicAddress 是否 loopback 决定了客户端要不要改写地址。
func TestLoopbackPublic(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1":    true,
		"localhost":    true,
		"::1":          true,
		"0.0.0.0":      false,
		"192.168.1.10": false,
		"":             false,
	}
	for addr, want := range cases {
		rt := Runtime{PublicAddress: addr}
		if got := rt.LoopbackPublic(); got != want {
			t.Errorf("LoopbackPublic(%q) = %v, want %v", addr, got, want)
		}
	}
}

func TestServerLogPathOutsideConfigDir(t *testing.T) {
	serverDir := filepath.Join(t.TempDir(), "Sandbox", "March7thHoney-4.7.0")
	got := ServerLogPath(serverDir)
	if !filepath.IsAbs(got) || !strings.EqualFold(filepath.Dir(got), filepath.Clean(os.TempDir())) {
		t.Fatalf("日志应直接写入系统临时目录，实际为 %s", got)
	}
	if !strings.Contains(got, "March7thHoney-4.7.0") {
		t.Fatalf("日志名应能区分版本: %s", got)
	}
}
