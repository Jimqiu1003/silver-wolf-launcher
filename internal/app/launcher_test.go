package app

import (
	"testing"

	"silver-wolf-launcher/internal/config"
)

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
