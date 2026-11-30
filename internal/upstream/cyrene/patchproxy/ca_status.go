//go:build windows

package patchproxy

import (
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// ErrCANotFound 表示证书目录里没有 CA 文件（首次运行）。
//
// 只有这种情况允许自动生成。其余一切「有文件但不可用」的情形都必须报错，
// 否则就会静默换上一张不受信任的新证书，MITM 全线 TLS 失败而没人知道原因。
var ErrCANotFound = errors.New("证书目录里没有 CA")

// CAStatus 是根证书的诊断结果，供启动前闸门与界面使用。
type CAStatus struct {
	Path        string
	KeyPath     string
	Subject     string
	Thumbprint  string
	NotAfter    string
	KeyMatches  bool
	TrustedUser bool
	TrustedMach bool
	Problem     string
}

// ThumbprintOf 返回证书 DER 的 SHA-1 指纹（大写十六进制），
// 与 Windows 证书管理器和 certutil 显示的一致。
func ThumbprintOf(cert *x509.Certificate) string {
	sum := sha1.Sum(cert.Raw)
	return strings.ToUpper(fmt.Sprintf("%X", sum))
}

// DiagnoseCA 检查某个目录下的根证书是否可用。**不做任何写操作。**
//
// 这是启动前必须过的一步：证书不配对或不受信任时，游戏侧只表现为 TLS 握手失败，
// 现象是「卡在登录」，极难归因。
func DiagnoseCA(dir string) (CAStatus, error) {
	if dir == "" {
		dir = caDir
	}
	st := CAStatus{
		Path:    filepath.Join(dir, "cyrene-ca.pem"),
		KeyPath: filepath.Join(dir, "cyrene-ca-key.pem"),
	}

	certPEM, err := os.ReadFile(st.Path)
	if err != nil {
		return st, fmt.Errorf("%w: %s", ErrCANotFound, st.Path)
	}
	keyPEM, err := os.ReadFile(st.KeyPath)
	if err != nil {
		st.Problem = "证书存在但私钥缺失：" + st.KeyPath
		return st, errors.New(st.Problem)
	}

	block, _ := pem.Decode(certPEM)
	if block == nil {
		st.Problem = "证书文件不是合法 PEM：" + st.Path
		return st, errors.New(st.Problem)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		st.Problem = "证书解析失败：" + err.Error()
		return st, errors.New(st.Problem)
	}

	st.Subject = cert.Subject.CommonName
	st.Thumbprint = ThumbprintOf(cert)
	st.NotAfter = cert.NotAfter.Format("2006-01-02")

	// 证书与私钥是否配对：交给标准库判定，比手写比对可靠。
	if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
		st.Problem = "证书与私钥不匹配：" + err.Error()
		return st, errors.New(st.Problem)
	}
	st.KeyMatches = true

	if !time.Now().Before(cert.NotAfter.Add(-48 * time.Hour)) {
		st.Problem = "根证书即将过期或已过期（" + st.NotAfter + "）"
		return st, errors.New(st.Problem)
	}

	st.TrustedUser = certTrustedIn(registry.CURRENT_USER, cert)
	st.TrustedMach = certTrustedIn(registry.LOCAL_MACHINE, cert)
	if !st.TrustedUser {
		st.Problem = "根证书未被当前用户信任，MITM 会因证书不受信任而失败"
	}
	return st, nil
}

// certTrustedIn 通过系统证书注册表判断某张证书是否被信任为根证书。
//
// 用注册表而不是 CryptoAPI：根证书库在注册表里有稳定布局，
// 读它不需要打开证书存储，也不会引入新的 syscall 封装。
func certTrustedIn(root registry.Key, cert *x509.Certificate) bool {
	path := `Software\Microsoft\SystemCertificates\Root\Certificates\` + ThumbprintOf(cert)
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	_ = k.Close()
	return true
}

// KeyFileACLIsPrivate 检查私钥文件是否只允许当前用户访问。
//
// 私钥可被其他用户读取，等于本机任何进程都能伪造任意域名的证书。
// 这里只做检查与报告，不自动改 ACL——改权限属于系统操作，由调用方决定。
func KeyFileACLIsPrivate(path string) (bool, string, error) {
	sd, err := windowsFileSecurity(path)
	if err != nil {
		return false, "", err
	}
	return sd.private, sd.detail, nil
}
