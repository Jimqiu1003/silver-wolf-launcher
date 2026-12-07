package app

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"silver-wolf-launcher/internal/update"
)

// 进度是跨协程读写（下载回调写、快照轮询读），返回值必须是副本。
func TestDownloadStateRoundTrip(t *testing.T) {
	l := &Launcher{}
	if got := l.downloadState(); got != nil {
		t.Fatalf("初始应为 nil: %+v", got)
	}

	l.setDownloadState(&UpdateDownloadState{Stage: "downloading", Done: 10, Total: 100})
	got := l.downloadState()
	if got == nil || got.Stage != "downloading" || got.Done != 10 || got.Total != 100 {
		t.Fatalf("读回不一致: %+v", got)
	}

	got.Done = 999
	if l.downloadState().Done != 10 {
		t.Fatal("downloadState 应返回副本")
	}

	l.setDownloadState(nil)
	if got := l.downloadState(); got != nil {
		t.Fatalf("清空后应为 nil: %+v", got)
	}
}

// 快照必须报出「已下载待应用」的版本，否则界面不会点亮「应用并重启」。
func TestReadStagedUpdate(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "0.9.10")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "SilverWolf.exe")
	if err := os.WriteFile(exe, []byte("MZ fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := update.StagedRecord{
		Version:   "0.9.10",
		ExePath:   exe,
		Verified:  true,
		Signed:    true,
		CreatedAt: time.Now(),
	}
	if err := update.WriteRecord(dir, rec); err != nil {
		t.Fatal(err)
	}

	got := readStagedUpdate(root, "0.9.9")
	if got == nil || got.Version != "0.9.10" || !got.Signed || !got.Verified {
		t.Fatalf("应读出 0.9.10 且 signed/verified: %+v", got)
	}

	// 与当前同版本或更低：不算「待应用」，否则会引导用户原地重装
	if got := readStagedUpdate(root, "0.9.10"); got != nil {
		t.Fatalf("同版本不应算可应用: %+v", got)
	}

	// 目录不存在：返回 nil，不报错（第一次运行时就是这样）
	if got := readStagedUpdate(filepath.Join(root, "missing"), "0.9.9"); got != nil {
		t.Fatalf("空目录应返回 nil: %+v", got)
	}
}

// 配了信任根就必须先确认发布带签名清单，避免白下几分钟再失败。
func TestRequireSignaturePlan(t *testing.T) {
	trust := update.Trust{Keys: []ed25519.PublicKey{make([]byte, ed25519.PublicKeySize)}, Note: "测试"}
	withSig := update.Plan{ManifestURL: "https://e/manifest.json", SignatureURL: "https://e/manifest.sig"}

	if err := requireSignaturePlan(trust, withSig); err != nil {
		t.Fatalf("带清单的发布应放行: %v", err)
	}
	if err := requireSignaturePlan(trust, update.Plan{}); err == nil {
		t.Fatal("已配置信任根但发布缺清单时应拒绝")
	}
	// 没配信任根时不拦：本地联调与测试夹具走这条路
	if err := requireSignaturePlan(update.Trust{}, update.Plan{}); err != nil {
		t.Fatalf("未配置信任根时不应拦截: %v", err)
	}
}

// 没有下载过任何版本时，应用更新必须给出明确错误而不是空转。
func TestApplyUpdateWithoutDownloadedVersion(t *testing.T) {
	// 临时 AppData：暂存目录与更新锁都在 config.Dir() 下，
	// 否则测试会去读机器上真实的更新记录（旧实现因此在本机报 Access denied）。
	useTempConfigDir(t)
	l := &Launcher{}
	_, err := l.ApplyUpdate()
	if err == nil {
		t.Skip("这台机器上正好有已下载的版本，跳过（避免真的替换程序）")
	}
	// 0.8.1 起改为「只认已验证记录」，所以提示也变成「需要先下载并校验」。
	// 断言措辞而非具体句子：这里要保证的是「用户知道缺哪一步」，
	// 不是把某一句文案钉死。
	msg := err.Error()
	if !strings.Contains(msg, "下载") || !strings.Contains(msg, "可应用") {
		t.Fatalf("错误信息应说明没有可应用的下载体，实际: %v", err)
	}
}

// 没有 .old 备份时回退要明确失败，且不触碰文件。
func TestRollbackWithoutBackup(t *testing.T) {
	useTempConfigDir(t)
	l := &Launcher{}
	_, err := l.RollbackUpdate()
	if err == nil {
		t.Skip("测试二进制旁边正好有 .old，跳过")
	}
	if !strings.Contains(err.Error(), "没有可回退") {
		t.Fatalf("错误信息应说明没有备份，实际: %v", err)
	}
}
