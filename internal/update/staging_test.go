package update

import (
	"os"
	"path/filepath"
	"testing"
)

// R6-06 的核心回归：目录里的版本选择必须按语义版本，不能按字符串。
// 字符串比较会认为 "0.9.0" > "0.10.0"，从而把旧版本当成新版本。
func TestBestApplicableUsesSemanticOrder(t *testing.T) {
	root := t.TempDir()

	for _, v := range []string{"0.9.0", "0.10.0", "0.8.1"} {
		dir := filepath.Join(root, v)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		rec := StagedRecord{Version: v, Verified: true, ExePath: filepath.Join(dir, "SilverWolf.exe")}
		if err := WriteRecord(dir, rec); err != nil {
			t.Fatal(err)
		}
	}

	got, ok, err := BestApplicable(root, "0.8.0")
	if err != nil || !ok {
		t.Fatalf("应选出一个: ok=%v err=%v", ok, err)
	}
	if got.Version != "0.10.0" {
		t.Fatalf("应选 0.10.0（语义最高），实际 %q —— 说明又回到字符串比较了", got.Version)
	}
}

// 低于或等于当前版本的记录不得被选为可应用（拒绝隐式降级）。
func TestBestApplicableRejectsDowngrade(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "0.9.0")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteRecord(dir, StagedRecord{Version: "0.9.0", Verified: true, ExePath: "x"}); err != nil {
		t.Fatal(err)
	}

	if _, ok, _ := BestApplicable(root, "1.0.0"); ok {
		t.Fatal("低于当前版本的记录不应可应用")
	}
}

// 未经校验的记录不得被选为可应用。
func TestBestApplicableSkipsUnverified(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "0.9.0")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteRecord(dir, StagedRecord{Version: "0.9.0", Verified: false, ExePath: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := BestApplicable(root, "0.8.0"); ok {
		t.Fatal("未校验的记录不应可应用")
	}
}

// 记录损坏时不得静默当成有效。
func TestCorruptRecordIsSkipped(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "0.9.0")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(RecordPath(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := BestApplicable(root, "0.8.0"); ok {
		t.Fatal("损坏记录不应可应用")
	}
}

// 应用前复验：文件被换掉后必须拒绝。
func TestVerifyStagedDetectsTampering(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "SilverWolf.exe")
	if err := os.WriteFile(exe, syntheticPE([]byte("original")), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := StagedRecord{Version: "0.9.0", Verified: true, ExePath: exe, ExeSHA256: "deadbeef"}
	if err := VerifyStaged(rec); err == nil {
		t.Fatal("摘要不符应拒绝")
	}
}
