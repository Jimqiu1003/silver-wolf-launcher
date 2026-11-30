//go:build windows

package session

import (
	"os"
	"path/filepath"
	"testing"
)

// useTempStatusDir 把状态目录指到临时目录。
//
// 用 t.Setenv("AppData") 而不是给生产代码加测试钩子：
// config.Dir() 走 os.UserConfigDir()，Windows 上就是 %AppData%，
// 这样测试完全不碰用户真实的状态文件。
func useTempStatusDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AppData", root)
	dir := filepath.Join(root, "SilverWolfLauncher")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// 没有状态文件 = 空闲。
func TestProbeIdleWhenNoStatusFile(t *testing.T) {
	useTempStatusDir(t)
	_, state, err := Probe()
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if state != StateIdle {
		t.Fatalf("应判定为空闲，实际 %q", state)
	}
}

// 状态文件损坏 = 未知，不是空闲。
//
// 这条是 R6-07 的核心：旧实现把任何读取失败都当成 false（空闲），
// 于是「状态读不出来」会让人以为可以安全替换程序。
func TestProbeUnknownWhenStatusCorrupt(t *testing.T) {
	dir := useTempStatusDir(t)
	p := StatusPath()
	if err := os.WriteFile(p, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("写入损坏状态失败（路径 %s，目录 %s）: %v", p, dir, err)
	}
	_, state, err := Probe()
	if err == nil {
		t.Fatal("损坏的状态文件应返回错误")
	}
	if state != StateUnknown {
		t.Fatalf("应判定为未知，实际 %q", state)
	}
}

// PID 已不存在 = 陈旧状态，按空闲处理并清理。
func TestProbeIdleWhenProcessGone(t *testing.T) {
	useTempStatusDir(t)
	if err := WriteStatus(Status{Mode: "private", Phase: "running", PID: 999999}); err != nil {
		t.Fatal(err)
	}
	_, state, err := Probe()
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if state != StateIdle {
		t.Fatalf("进程已消失应判定为空闲，实际 %q", state)
	}
}

// PID 等于自己时**就是**活跃会话：CLI 的 start 是同进程跑会话的。
func TestProbeActiveWhenPidIsSelf(t *testing.T) {
	useTempStatusDir(t)
	if err := WriteStatus(Status{Mode: "private", Phase: "running", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	_, state, err := Probe()
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if state != StateActive {
		t.Fatalf("同进程会话应判为活跃，实际 %q", state)
	}
}

// PID 非法 = 未知（不是空闲）。
func TestProbeUnknownWhenPidInvalid(t *testing.T) {
	useTempStatusDir(t)
	if err := WriteStatus(Status{Mode: "private", Phase: "running", PID: 0}); err != nil {
		t.Fatal(err)
	}
	_, state, _ := Probe()
	if state != StateUnknown {
		t.Fatalf("非法 PID 应判定为未知，实际 %q", state)
	}
}
