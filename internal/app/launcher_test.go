package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/config"
)

func TestTailFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")
	content := "a\nb\nc\nd\ne\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		n    int
		want string
	}{
		{2, "d\ne"},
		{5, "a\nb\nc\nd\ne"},
		{0, "a\nb\nc\nd\ne"},  // 0 = 不截断
		{99, "a\nb\nc\nd\ne"}, // 超过总行数
	}
	for _, c := range cases {
		got, err := tailFile(p, c.n)
		if err != nil {
			t.Fatalf("tailFile(%d): %v", c.n, err)
		}
		if got != c.want {
			t.Errorf("tailFile(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

// 日志是 Windows 行尾时也要切对，否则尾部会带上 \r。
func TestTailFileCRLF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")
	if err := os.WriteFile(p, []byte("x\r\ny\r\nz\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := tailFile(p, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "y\nz" {
		t.Fatalf("tailFile = %q", got)
	}
	if strings.ContainsRune(got, '\r') {
		t.Fatal("输出不应包含 \\r")
	}
}

func TestTailFileMissing(t *testing.T) {
	if _, err := tailFile(filepath.Join(t.TempDir(), "nope"), 10); err == nil {
		t.Fatal("文件不存在应报错")
	}
}

// SaveSettings 必须先校验再落盘：不合法的路径不能写进配置，
// 否则下次启动会在 preflight 才炸。
func TestSaveSettingsRejectsInvalidPaths(t *testing.T) {
	l := &Launcher{}
	base := config.Default()

	bad := []struct {
		name string
		cfg  config.Config
	}{
		{"客户端目录不存在", func() config.Config { c := base; c.GamePath = `Z:\nope\Star Rail Game`; return c }()},
		{"服务端目录不存在", func() config.Config { c := base; c.ServerPath = `Z:\nope\March7thHoney-4.7.0`; return c }()},
		{"证书目录缺 pem", func() config.Config { c := base; c.CAPath = t.TempDir(); return c }()},
		{"注入 DLL 不存在", func() config.Config { c := base; c.HookDLL = `Z:\nope\CyreneHook.dll`; return c }()},
		{"端口越界", func() config.Config { c := base; c.ProxyPort = 99999; return c }()},
	}

	for _, c := range bad {
		if _, err := l.SaveSettings(c.cfg); err == nil {
			t.Errorf("%s: 应被拒绝", c.name)
		}
	}
}
