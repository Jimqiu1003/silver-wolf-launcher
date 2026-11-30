package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/config"
)

// configLike 是一份能通过校验的最小配置（路径留空 = 不校验那几项）。
func configLike() config.Config {
	return config.Config{HTTPPort: 21000, GamePort: 23301}
}

// useTempConfigDir 把配置目录指到临时目录（config.Dir 走 %AppData%）。
func useTempConfigDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AppData", root)
	return filepath.Join(root, "SilverWolfLauncher")
}

// 配置读不出来时必须拒绝保存，不能用默认值覆盖掉一份还在的文件。
func TestSaveSettingsRefusesWhenExistingConfigUnreadable(t *testing.T) {
	dir := useTempConfigDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "silverwolf.json")
	// 写一个坏 JSON：ReadFile 成功，解析失败 → Load 返回错误
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	l := &Launcher{}
	_, err := l.SaveSettings(configLike())
	if err == nil {
		t.Fatal("现有配置读不出来时应拒绝保存")
	}
	if !strings.Contains(err.Error(), "拒绝保存") {
		t.Fatalf("错误信息应说明拒绝保存，实际: %v", err)
	}

	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("被拒绝时不得改动配置文件")
	}
}

// 配置文件不存在时允许保存（首次配置）。
func TestSaveSettingsAllowsWhenNoConfigFile(t *testing.T) {
	useTempConfigDir(t)
	l := &Launcher{}
	if _, err := l.SaveSettings(configLike()); err != nil {
		t.Fatalf("首次保存应允许: %v", err)
	}
}

// 子进程异常退出的报告规则。
func TestChildExitVerdict(t *testing.T) {
	cases := []struct {
		name    string
		code    int
		phase   string
		report  bool
		mustHas string
	}{
		{"正常退出不报告", 0, "starting", false, ""},
		{"还在 starting 就崩了 → 报告", 1, "starting", true, "退出码 1"},
		{"状态为空也报告", 2, "", true, "退出码 2"},
		{"子进程已接管并自己收尾 → 不覆盖", 1, "failed", false, ""},
		{"运行中退出 → 由子进程自己说明", 3, "running", false, ""},
	}
	for _, c := range cases {
		report, msg := childExitVerdict(c.code, c.phase)
		if report != c.report {
			t.Errorf("%s: report=%v，期望 %v", c.name, report, c.report)
		}
		if c.mustHas != "" && !strings.Contains(msg, c.mustHas) {
			t.Errorf("%s: 消息应含 %q，实际 %q", c.name, c.mustHas, msg)
		}
	}
}
