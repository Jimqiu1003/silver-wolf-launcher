package hsr

import (
	"os"
	"path/filepath"
	"testing"
)

// 版本闸门必须用严格读取：读不到就不能放行，
// 否则一个版本不明的服务端会拿目录名顶替、静默通过检查。
func TestDeclaredVersionStrict(t *testing.T) {
	dir := t.TempDir()
	srv := Server{Dir: dir, Name: "March7thHoney-4.7.0"}

	// 1. 没有 Hotfix.json
	if _, err := srv.DeclaredVersionStrict(); err == nil {
		t.Fatal("缺少 Hotfix.json 时应报错")
	}
	// 展示用的宽松版本此时退回目录名
	if got := srv.DeclaredVersion(); got != "4.7.0" {
		t.Fatalf("宽松读取应退回目录名，实际 %q", got)
	}

	// 2. 不是合法 JSON
	cfgDir := filepath.Join(dir, "Config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hotfix := filepath.Join(cfgDir, "Hotfix.json")
	if err := os.WriteFile(hotfix, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.DeclaredVersionStrict(); err == nil {
		t.Fatal("非法 JSON 应报错")
	}

	// 3. 合法但没有可识别版本号
	if err := os.WriteFile(hotfix, []byte(`{"HotfixData":{"SomethingElse":{}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.DeclaredVersionStrict(); err == nil {
		t.Fatal("无可识别版本号应报错")
	}

	// 4. 正常
	body := `{"HotfixData":{"CNPRODWin4.7.0":{},"CNPRODWin4.6.0":{}}}`
	if err := os.WriteFile(hotfix, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := srv.DeclaredVersionStrict()
	if err != nil {
		t.Fatalf("应能读出: %v", err)
	}
	if got != "4.7.0" {
		t.Fatalf("应取最高版本 4.7.0，实际 %q", got)
	}
}

// 服务端配置里端口无效时必须拒绝，而不是等到「等端口就绪」超时。
func TestRuntimeValidate(t *testing.T) {
	cases := []struct {
		name string
		rt   Runtime
		bad  bool
	}{
		{"正常", Runtime{HTTPPort: 21000, GamePort: 23301}, false},
		{"HTTP 为 0", Runtime{HTTPPort: 0, GamePort: 23301}, true},
		{"UDP 为 0", Runtime{HTTPPort: 21000, GamePort: 0}, true},
		{"HTTP 越界", Runtime{HTTPPort: 70000, GamePort: 23301}, true},
		{"UDP 负数", Runtime{HTTPPort: 21000, GamePort: -1}, true},
	}
	for _, c := range cases {
		err := c.rt.Validate()
		if c.bad && err == nil {
			t.Errorf("%s: 应报错", c.name)
		}
		if !c.bad && err != nil {
			t.Errorf("%s: 不应报错，实际 %v", c.name, err)
		}
	}
}

// 身份比对必须忽略大小写与末尾分隔符，否则 Windows 上会误判成「不一致」。
func TestMatchesExe(t *testing.T) {
	srv := Server{Dir: `D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.7.0`}

	if !srv.MatchesExe(`D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.7.0\March7thHoney.exe`) {
		t.Error("同目录应匹配")
	}
	if !srv.MatchesExe(`d:\06_game-lab\privateservers\hsr\sandbox\march7thhoney-4.7.0\March7thHoney.exe`) {
		t.Error("应忽略大小写")
	}
	if srv.MatchesExe(`D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.6\March7thHoney.exe`) {
		t.Error("另一个版本目录不应匹配")
	}
	if srv.MatchesExe("") {
		t.Error("空路径不应匹配")
	}
}
