//go:build windows

package patchproxy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// 文件不存在与「读不出来」必须分开。
//
// 只有能确认「不存在」时，调用方才可以决定初始化；权限问题必须让它看到错误。
func TestKeyFileACLMissingFileIsNotExist(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nope.key")
	ok, detail, err := KeyFileACLIsPrivate(p)
	if err == nil {
		t.Fatal("文件不存在应返回错误")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("应可用 os.IsNotExist 判定，实际 %v", err)
	}
	if ok {
		t.Fatal("读不到文件时不得报告为私密")
	}
	if detail != "" {
		t.Logf("说明: %s", detail)
	}
}

// 正常文件的判定必须是明确结论之一，且不能把读不出来说成私密。
func TestKeyFileACLOnNormalFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k.key")
	if err := os.WriteFile(p, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, detail, err := KeyFileACLIsPrivate(p)
	if err != nil {
		t.Fatalf("正常文件应可判定: %v", err)
	}
	if detail == "" {
		t.Fatal("应给出判定说明")
	}
	// 这里不断言一定 private：结果取决于该机器的临时目录 ACL。
	// 但要保证「判为私密」时确实拿到了一个结论，而不是默认值。
	t.Logf("verdict private=%v detail=%s", ok, detail)
}

// 证书路径上的读取错误不能被当成「文件缺失」而触发重新生成。
//
// 用「同名目录」制造一个非 not-exist 的读取失败。
func TestLoadCANotTreatDirectoryAsMissing(t *testing.T) {
	dir := t.TempDir()
	// 让 caCertPath() 是一个目录 → os.ReadFile 失败，但不是 IsNotExist
	if err := os.MkdirAll(filepath.Join(dir, "cyrene-ca.pem"), 0o700); err != nil {
		t.Fatal(err)
	}
	// 私钥正常存在，确保不会因为「两个都缺」而走进首次运行分支
	if err := os.WriteFile(filepath.Join(dir, "cyrene-ca-key.pem"), []byte("dummy"), 0o600); err != nil {
		t.Fatal(err)
	}

	prev := caDir
	defer func() { caDir = prev }()
	caDir = dir

	_, err := loadCA()
	if err == nil {
		t.Fatal("读取证书失败应报错")
	}
	if errors.Is(err, ErrCANotFound) {
		t.Fatalf("不能把读取失败当成首次运行（会导致覆盖既有私钥）: %v", err)
	}
}

// 目录创建失败必须传播，不能静默返回一个「生成成功」的假象。
func TestGenerateCAPropagatesMkdirFailure(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "patch")
	// 用文件占住本该是目录的位置
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	prev := caDir
	defer func() { caDir = prev }()
	caDir = blocker

	if _, err := generateCA(); err == nil {
		t.Fatal("目录无法创建时应报错")
	}
}

// 空目录 = 首次运行，允许生成；生成后证书与私钥都应存在。
func TestGenerateCAInEmptyDir(t *testing.T) {
	dir := t.TempDir()
	prev := caDir
	defer func() { caDir = prev }()
	caDir = dir

	ca, err := generateCA()
	if err != nil {
		t.Fatalf("空目录应允许生成: %v", err)
	}
	if ca.cert == nil || ca.key == nil {
		t.Fatal("应得到证书与私钥")
	}
	if _, err := os.Stat(filepath.Join(dir, "cyrene-ca.pem")); err != nil {
		t.Fatal("证书未落盘")
	}
	if _, err := os.Stat(filepath.Join(dir, "cyrene-ca-key.pem")); err != nil {
		t.Fatal("私钥未落盘")
	}
}

// 已有证书时不得被覆盖（第二次生成必须拒绝，而不是默默换一份）。
func TestGenerateDoesNotHappenWhenFilesExist(t *testing.T) {
	dir := t.TempDir()
	prev := caDir
	defer func() { caDir = prev }()
	caDir = dir

	if err := SetCADir(dir); err != nil {
		t.Fatalf("首次应可生成: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "cyrene-ca.pem"))
	if err != nil {
		t.Fatal(err)
	}

	// 再走一次加载路径，必须读到同一份
	if err := SetCADir(dir); err != nil {
		t.Fatalf("再次加载应成功: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "cyrene-ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("证书被覆盖了")
	}
}
