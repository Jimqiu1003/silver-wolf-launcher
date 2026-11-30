//go:build windows

package patchproxy

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

// 首次运行（目录为空）允许生成；此后任何「有文件但不可用」都必须报错，
// 且**不得**静默覆盖成一张不受信任的新证书。
func TestCARefusesBrokenState(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cyrene-ca.pem")
	keyPath := filepath.Join(dir, "cyrene-ca-key.pem")

	// 1. 空目录：允许生成
	if err := SetCADir(dir); err != nil {
		t.Fatalf("空目录应允许生成: %v", err)
	}
	if _, err := os.Stat(certPath); err != nil {
		t.Fatalf("应生成证书: %v", err)
	}
	certBefore, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}

	// 2. 私钥缺失：必须报错，且不得补一张新私钥、不得覆盖证书
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if err := SetCADir(dir); err == nil {
		t.Fatal("私钥缺失时应报错，而不是静默重新生成")
	}
	if _, err := os.Stat(keyPath); err == nil {
		t.Fatal("不得静默生成新私钥")
	}
	certAfter, _ := os.ReadFile(certPath)
	if !bytes.Equal(certBefore, certAfter) {
		t.Fatal("证书被覆盖了")
	}

	// 3. 证书与私钥不匹配：必须报错
	otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(otherKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetCADir(dir); err == nil {
		t.Fatal("证书与私钥不匹配时应报错")
	}
	certAfter2, _ := os.ReadFile(certPath)
	if !bytes.Equal(certBefore, certAfter2) {
		t.Fatal("证书不应被覆盖")
	}
}

// DiagnoseCA 不得写任何文件。
func TestDiagnoseCADoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	if _, err := DiagnoseCA(dir); err == nil {
		t.Fatal("空目录应返回 ErrCANotFound 类错误")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("诊断不应写文件，目录里有 %d 个条目", len(entries))
	}
}

// 用真实证书目录做一次完整诊断：配对 + 当前用户信任。
// 需要 SW_CA_DIR，默认跳过。
func TestDiagnoseRealCA(t *testing.T) {
	dir := os.Getenv("SW_CA_DIR")
	if dir == "" {
		t.Skip("未设置 SW_CA_DIR")
	}
	st, err := DiagnoseCA(dir)
	if err != nil {
		t.Fatalf("真实证书应可用: %v", err)
	}
	if !st.KeyMatches {
		t.Error("证书与私钥应配对")
	}
	if st.Thumbprint == "" {
		t.Error("应能算出指纹")
	}
	if !st.TrustedUser {
		t.Errorf("当前用户应信任该证书（指纹 %s）", st.Thumbprint)
	}
	t.Logf("subject=%s thumbprint=%s notAfter=%s trustedUser=%v trustedMachine=%v",
		st.Subject, st.Thumbprint, st.NotAfter, st.TrustedUser, st.TrustedMach)

	if ok, detail, aclErr := KeyFileACLIsPrivate(st.KeyPath); aclErr == nil {
		t.Logf("私钥 ACL: private=%v (%s)", ok, detail)
	}
}
