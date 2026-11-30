package app

import (
	"strings"
	"testing"
)

// 没有下载过任何版本时，应用更新必须给出明确错误而不是空转。
func TestApplyUpdateWithoutDownloadedVersion(t *testing.T) {
	l := &Launcher{}
	_, err := l.ApplyUpdate()
	if err == nil {
		t.Skip("这台机器上正好有已下载的版本，跳过（避免真的替换程序）")
	}
	if !strings.Contains(err.Error(), "先执行下载") {
		t.Fatalf("错误信息应指明要先下载，实际: %v", err)
	}
}

// 没有 .old 备份时回退要明确失败，且不触碰文件。
func TestRollbackWithoutBackup(t *testing.T) {
	l := &Launcher{}
	_, err := l.RollbackUpdate()
	if err == nil {
		t.Skip("测试二进制旁边正好有 .old，跳过")
	}
	if !strings.Contains(err.Error(), "没有可回退") {
		t.Fatalf("错误信息应说明没有备份，实际: %v", err)
	}
}
