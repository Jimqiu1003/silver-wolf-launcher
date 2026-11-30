//go:build windows

// Package patchproxy implements the Go-native March7thHoney patch:
// a loopback HTTPS MITM proxy that intercepts miHoYo-domain traffic and
// forwards it to a configurable private server, together with helpers for
// managing the proxy root CA and the Windows system proxy settings.
package patchproxy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	caCN = "Cyrene Launcher Proxy"
)

// caDir 是根证书与私钥所在目录。上游写死为 "./patch"（相对当前工作目录），
// 这里改为可配置，避免依赖进程启动目录。修改处标记为 SILVER-WOLF。
var caDir = "./patch"

// SetCADir 指定根证书目录，并立即加载（或生成）该目录下的 CA。
// 传空字符串恢复上游默认值。必须在 New 之前调用。
func SetCADir(dir string) error {
	if dir == "" {
		dir = "./patch"
	}
	caDir = dir
	_, err := getCA()
	return err
}

// CADir 返回当前生效的根证书目录。
func CADir() string { return caDir }

func caCertPath() string { return filepath.Join(caDir, "cyrene-ca.pem") }
func caKeyPath() string  { return filepath.Join(caDir, "cyrene-ca-key.pem") }

// caState holds the proxy root CA and a cache of per-hostname leaf certs.
type caState struct {
	cert    *x509.Certificate
	certPEM []byte
	key     *ecdsa.PrivateKey

	leafMu sync.Mutex
	leaves map[string]tls.Certificate
}

// getCA 加载根证书；**只有证书目录为空时才生成新的**。
//
// 改自上游：上游在「证书存在但解析失败 / 即将过期」时会静默生成一张新 CA 并覆盖文件。
// 那样做 MITM 会全线 TLS 失败——新证书不在任何信任库里，而调用方毫不知情。
// 现在只有 ErrCANotFound（首次运行）才允许生成，其余一律报错。
func getCA() (*caState, error) {
	ca, err := loadCA()
	if err == nil {
		return ca, nil
	}
	if !errors.Is(err, ErrCANotFound) {
		return nil, err
	}
	return generateCA()
}

// loadCA 从磁盘读取并校验既有 CA，不写任何文件。
func loadCA() (*caState, error) {
	certPEM, certErr := os.ReadFile(caCertPath())
	keyPEM, keyErr := os.ReadFile(caKeyPath())

	// 只有「确定不存在」才算首次运行。
	//
	// 原来的写法把任何读取失败都当成缺失：权限不足或路径被占时，
	// 会被误判成「首次运行」，进而走进生成新证书的分支——覆盖掉一份其实还在的私钥。
	if certErr != nil && !os.IsNotExist(certErr) {
		return nil, fmt.Errorf("读取根证书失败（不是「不存在」）: %w", certErr)
	}
	if keyErr != nil && !os.IsNotExist(keyErr) {
		return nil, fmt.Errorf("读取根证书私钥失败（不是「不存在」）: %w", keyErr)
	}

	if os.IsNotExist(certErr) && os.IsNotExist(keyErr) {
		return nil, fmt.Errorf("%w: %s", ErrCANotFound, caDir)
	}
	if os.IsNotExist(certErr) {
		return nil, fmt.Errorf("私钥存在但证书缺失（%s），拒绝自动生成新证书", caCertPath())
	}
	if os.IsNotExist(keyErr) {
		return nil, fmt.Errorf("证书存在但私钥缺失（%s），拒绝自动生成新证书", caKeyPath())
	}

	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("证书与私钥不匹配，拒绝自动生成新证书: %w", err)
	}
	cert, err := x509.ParseCertificate(tlsCert.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("证书解析失败，拒绝自动生成新证书: %w", err)
	}
	if !time.Now().Before(cert.NotAfter.Add(-48 * time.Hour)) {
		return nil, fmt.Errorf("根证书即将过期或已过期（%s），拒绝自动生成新证书",
			cert.NotAfter.Format("2006-01-02"))
	}
	key, ok := tlsCert.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("根证书私钥不是 ECDSA，拒绝使用")
	}
	return &caState{
		cert:    cert,
		certPEM: certPEM,
		key:     key,
		leaves:  make(map[string]tls.Certificate),
	}, nil
}

// generateCA 生成一张新的根证书并落盘。仅在证书目录为空时由 getCA 调用。
func generateCA() (*caState, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: caCN, Organization: []string{"Cyrene"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}

	// 写盘错误必须传播：静默失败会留下「以为生成了、其实没写成」的目录，
	// 下次启动又要重新生成，而调用方完全不知道中间出过问题。
	if err := os.MkdirAll(caDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建证书目录失败: %w", err)
	}
	if err := os.WriteFile(caCertPath(), certPEM, 0o644); err != nil {
		return nil, fmt.Errorf("写入根证书失败: %w", err)
	}
	if err := os.WriteFile(caKeyPath(), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return nil, fmt.Errorf("写入根证书私钥失败: %w", err)
	}

	// 写完立刻确认私钥权限没有过宽。此时是新生成的文件，继承了目录的 ACL，
	// 而目录 ACL 不一定只给当前用户——这里只报告，不擅自改系统权限。
	if ok, detail, aclErr := KeyFileACLIsPrivate(caKeyPath()); aclErr == nil && !ok {
		return nil, fmt.Errorf(
			"新生成的私钥权限过宽（%s）：%s\n  请把该文件限制为仅当前用户可读后重试",
			detail, caKeyPath())
	}

	return &caState{
		cert:    cert,
		certPEM: certPEM,
		key:     key,
		leaves:  make(map[string]tls.Certificate),
	}, nil
}

// leafCert returns a cached (or freshly-generated) TLS leaf certificate for
// hostname, signed by the proxy CA.
func (ca *caState) leafCert(hostname string) (tls.Certificate, error) {
	ca.leafMu.Lock()
	if c, ok := ca.leaves[hostname]; ok {
		ca.leafMu.Unlock()
		return c, nil
	}
	ca.leafMu.Unlock()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: hostname},
		DNSNames:     []string{hostname},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return tls.Certificate{}, err
	}
	c := tls.Certificate{Certificate: [][]byte{certDER}, PrivateKey: key}

	ca.leafMu.Lock()
	ca.leaves[hostname] = c
	ca.leafMu.Unlock()
	return c, nil
}
