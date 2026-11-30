//go:build windows

package win

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakePE 造一个结构上够用的 PE 头；win 包只查 MZ + PE 签名。
func fakePE(tag string) []byte {
	const peOff = 0x80
	buf := make([]byte, 512)
	buf[0], buf[1] = 'M', 'Z'
	buf[0x3C] = peOff
	copy(buf[peOff:], "PE\x00\x00")
	copy(buf[peOff+8:], tag)
	return buf
}

func writeFile(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败: %v", path, err)
	}
	return b
}

// 替换成功后：目标是新版，备份是旧版，事务停在「等健康确认」。
func TestApplySwapKeepsBackupAndPendingHealth(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "SilverWolf.exe")
	newExe := filepath.Join(dir, "staged", "SilverWolf.exe")
	if err := os.MkdirAll(filepath.Dir(newExe), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, target, fakePE("OLD"))
	writeFile(t, newExe, fakePE("NEW"))

	if err := ApplySwap(target, newExe, "0.8.0", "0.9.0"); err != nil {
		t.Fatalf("替换应成功: %v", err)
	}

	if got := string(read(t, target)[0x88:0x8B]); got != "NEW" {
		t.Fatalf("目标应为新版本，实际标记 %q", got)
	}
	// 备份必须还在——这是「最后一个可用版本」
	backup := target + ".old"
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("应保留备份: %v", err)
	}
	if got := string(read(t, backup)[0x88:0x8B]); got != "OLD" {
		t.Fatalf("备份应为旧版本，实际 %q", got)
	}

	tx, ok, err := ReadTx(dir)
	if err != nil || !ok {
		t.Fatalf("应写下事务记录: ok=%v err=%v", ok, err)
	}
	if tx.State != TxPending {
		t.Fatalf("状态应为 pending-health，实际 %q", tx.State)
	}
	if tx.OldSHA256 == "" || tx.NewSHA256 == "" {
		t.Fatal("记录里应有新旧两个哈希")
	}
}

// 新文件不是 PE：在动现有安装之前就该拒绝，且不留 .old。
func TestApplySwapRejectsBadNewFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "SilverWolf.exe")
	newExe := filepath.Join(dir, "bad.exe")
	old := fakePE("OLD")
	writeFile(t, target, old)
	writeFile(t, newExe, []byte("MZ not really a pe"))

	if err := ApplySwap(target, newExe, "0.8.0", "0.9.0"); err == nil {
		t.Fatal("非 PE 的新文件应被拒绝")
	}
	if got := read(t, target); string(got) != string(old) {
		t.Fatal("被拒绝时不得改动现有安装")
	}
	if _, err := os.Stat(target + ".old"); err == nil {
		t.Fatal("没替换就不该产生备份")
	}
}

// 回退：拿回旧版本，出问题的版本留 .bad。
func TestRollbackToRestoresBackup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "SilverWolf.exe")
	newExe := filepath.Join(dir, "staged.exe")
	writeFile(t, target, fakePE("OLD"))
	writeFile(t, newExe, fakePE("NEW"))

	if err := ApplySwap(target, newExe, "0.8.0", "0.9.0"); err != nil {
		t.Fatal(err)
	}
	if err := RollbackTo(target); err != nil {
		t.Fatalf("回退应成功: %v", err)
	}

	if got := string(read(t, target)[0x88:0x8B]); got != "OLD" {
		t.Fatalf("回退后应为旧版本，实际 %q", got)
	}
	bad := target + ".bad"
	if _, err := os.Stat(bad); err != nil {
		t.Fatalf("应保留被换下的版本: %v", err)
	}
	if got := string(read(t, bad)[0x88:0x8B]); got != "NEW" {
		t.Fatalf(".bad 应为新版本，实际 %q", got)
	}
}

// 没有备份时回退必须失败，且不改动现有安装。
func TestRollbackToWithoutBackup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "SilverWolf.exe")
	old := fakePE("CURRENT")
	writeFile(t, target, old)

	if err := RollbackTo(target); err == nil {
		t.Fatal("没有备份应报错")
	}
	if string(read(t, target)) != string(old) {
		t.Fatal("失败时不得改动目标文件")
	}
}

// 备份与记录不符：拒绝回退（回滚目标必须是可验证的已知备份）。
func TestRollbackToRejectsMismatchedBackup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "SilverWolf.exe")
	writeFile(t, target, fakePE("CURRENT"))
	writeFile(t, target+".old", fakePE("SOMETHING-ELSE"))

	if err := WriteTx(dir, Tx{State: TxFailed, OldSHA256: "deadbeef", Target: target}); err != nil {
		t.Fatal(err)
	}
	if err := RollbackTo(target); err == nil {
		t.Fatal("备份哈希与记录不符应拒绝")
	}
}

// 启动时：当前跑的就是新版本 → 提交。
func TestCommitOnStartCommitsNewVersion(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "SilverWolf.exe")
	body := fakePE("NEW")
	writeFile(t, exe, body)

	h, err := fileHash(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteTx(dir, Tx{State: TxPending, ToVersion: "0.9.0", NewSHA256: h}); err != nil {
		t.Fatal(err)
	}

	msg, err := CommitOnStart(dir)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if msg == "" {
		t.Fatal("应报告更新已确认")
	}
	tx, _, _ := ReadTx(dir)
	if tx.State != TxCommitted {
		t.Fatalf("应提交，实际 %q", tx.State)
	}
}

// 启动时：跑的还是旧版本 → 替换没生效，标记失败。
func TestCommitOnStartDetectsIneffectiveSwap(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "SilverWolf.exe")
	writeFile(t, exe, fakePE("OLD"))

	oldHash, _ := fileHash(exe)
	if err := WriteTx(dir, Tx{State: TxPending, OldSHA256: oldHash, NewSHA256: "somethingelse"}); err != nil {
		t.Fatal(err)
	}

	if _, err := CommitOnStart(dir); err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	tx, _, _ := ReadTx(dir)
	if tx.State != TxFailed {
		t.Fatalf("应标记失败，实际 %q", tx.State)
	}
}

// 启动时：哈希都对不上 → 状态不明，不猜也不删备份。
func TestCommitOnStartHandlesUnknownState(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "SilverWolf.exe")
	writeFile(t, exe, fakePE("WEIRD"))
	writeFile(t, exe+".old", fakePE("OLD"))

	if err := WriteTx(dir, Tx{State: TxApplying, OldSHA256: "aaa", NewSHA256: "bbb"}); err != nil {
		t.Fatal(err)
	}
	msg, err := CommitOnStart(dir)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if msg == "" {
		t.Fatal("应提示需要人工确认")
	}
	if _, err := os.Stat(exe + ".old"); err != nil {
		t.Fatal("状态不明时不得删除备份")
	}
}

// 等待超时必须报错，而不是悄悄继续（旧实现丢弃了等待结果）。
func TestWaitProcessExitTimesOut(t *testing.T) {
	err := WaitProcessExit(os.Getpid(), 100*time.Millisecond)
	if err == nil {
		t.Fatal("等待自己退出必然超时，应返回错误")
	}
}

// 进程不存在时视为已退出，不算错误。
func TestWaitProcessExitMissingProcess(t *testing.T) {
	if err := WaitProcessExit(999999, 100*time.Millisecond); err != nil {
		t.Fatalf("不存在的进程应视为已退出: %v", err)
	}
}
