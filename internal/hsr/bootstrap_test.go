package hsr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeBindLoopbackRewritesWildcardOnly(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "Config.json")
	original := `{
  "HttpServer": {"BindAddress": "0.0.0.0", "PublicAddress": "127.0.0.1", "Port": 21000, "SendHotfix": true, "UseFetchRemoteHotfix": true},
  "GameServer": {"BindAddress": "::", "PublicAddress": "127.0.0.1", "Port": 23301, "GameServerId": "March7th_Honey"},
  "ServerOption": {"AutoCreateUser": true},
  "Custom": {"nested": [1, 2, 3]}
}`
	if err := os.WriteFile(cfg, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	changed, backup, err := normalizeBindLoopback(cfg)
	if err != nil || !changed {
		t.Fatalf("应改写通配 BindAddress: changed=%v err=%v", changed, err)
	}
	if backup == "" {
		t.Fatal("修改前必须留备份路径")
	}
	if b, err := os.ReadFile(backup); err != nil || string(b) != original {
		t.Fatalf("备份内容应与原文件一致: err=%v", err)
	}

	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HttpServer struct {
			BindAddress          string `json:"BindAddress"`
			PublicAddress        string `json:"PublicAddress"`
			Port                 int    `json:"Port"`
			SendHotfix           bool   `json:"SendHotfix"`
			UseFetchRemoteHotfix bool   `json:"UseFetchRemoteHotfix"`
		} `json:"HttpServer"`
		GameServer struct {
			BindAddress   string `json:"BindAddress"`
			PublicAddress string `json:"PublicAddress"`
			Port          int    `json:"Port"`
			GameServerID  string `json:"GameServerId"`
		} `json:"GameServer"`
		ServerOption struct {
			AutoCreateUser bool `json:"AutoCreateUser"`
		} `json:"ServerOption"`
		Custom struct {
			Nested []int `json:"nested"`
		} `json:"Custom"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("改写后的 Config.json 不是合法 JSON: %v", err)
	}
	if got.HttpServer.BindAddress != "127.0.0.1" || got.GameServer.BindAddress != "127.0.0.1" {
		t.Fatalf("BindAddress 应改为 127.0.0.1: %+v", got)
	}
	if got.HttpServer.PublicAddress != "127.0.0.1" || got.GameServer.PublicAddress != "127.0.0.1" {
		t.Fatal("PublicAddress 不应被改动")
	}
	if got.HttpServer.Port != 21000 || got.GameServer.Port != 23301 || !got.HttpServer.SendHotfix || !got.HttpServer.UseFetchRemoteHotfix {
		t.Fatalf("其余字段应原样保留: %+v", got)
	}
	if !got.ServerOption.AutoCreateUser || len(got.Custom.Nested) != 3 {
		t.Fatalf("无关段落应原样保留: %+v %+v", got.ServerOption, got.Custom)
	}
}

func TestNormalizeBindLoopbackNoopWhenAlreadyLoopback(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "Config.json")
	original := `{"HttpServer":{"BindAddress":"127.0.0.1","PublicAddress":"127.0.0.1"},"GameServer":{"BindAddress":"127.0.0.1"}}`
	if err := os.WriteFile(cfg, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, backup, err := normalizeBindLoopback(cfg)
	if err != nil || changed || backup != "" {
		t.Fatalf("已是回环地址时不应修改: changed=%v backup=%q err=%v", changed, backup, err)
	}
	if b, _ := os.ReadFile(cfg); string(b) != original {
		t.Fatal("未修改时文件字节应保持不变")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("未修改时不应产生备份/临时文件: %v", entries)
	}
}

func TestNormalizeBindLoopbackRejectsBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "Config.json")
	original := `{broken`
	if err := os.WriteFile(cfg, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := normalizeBindLoopback(cfg); err == nil {
		t.Fatal("损坏的 Config.json 应报错而不是被覆盖")
	}
	if b, _ := os.ReadFile(cfg); string(b) != original {
		t.Fatal("报错时不得改动原文件")
	}
}

func TestEnsureBootstrappedRequiresServerExe(t *testing.T) {
	if _, err := EnsureBootstrapped(t.TempDir()); err == nil || !strings.Contains(err.Error(), "March7thHoney.exe") {
		t.Fatalf("缺 exe 时应明确报错，实际: %v", err)
	}
}

func TestIsWildcardBind(t *testing.T) {
	for _, a := range []string{"", "0.0.0.0", "::", "[::]", "*", " 0.0.0.0 "} {
		if !isWildcardBind(a) {
			t.Errorf("%q 应视为通配地址", a)
		}
	}
	for _, a := range []string{"127.0.0.1", "localhost", "192.168.1.10"} {
		if isWildcardBind(a) {
			t.Errorf("%q 不应视为通配地址", a)
		}
	}
}
