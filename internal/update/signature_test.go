package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"testing"
)

// testTrust 造一对测试密钥。**只用于测试**，绝不能成为生产信任根。
func testTrust(t *testing.T) (Trust, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return Trust{Keys: []ed25519.PublicKey{pub}, Note: "测试夹具"}, priv
}

func sampleManifest() Manifest {
	return Manifest{
		Schema:    ManifestSchema,
		Product:   ProductID,
		Version:   "0.9.0",
		Platform:  "windows",
		Arch:      "amd64",
		AssetName: "SilverWolfLauncher-0.9.0-win-x64.zip",
		AssetSize: 12345,
		SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
}

// 没有信任根时必须明确失败，而不是「跳过校验」。
func TestVerifyManifestWithoutTrustRoot(t *testing.T) {
	raw, _ := CanonicalJSON(sampleManifest())
	if _, err := VerifyManifest(raw, make([]byte, ed25519.SignatureSize), Trust{}); err == nil {
		t.Fatal("没有信任根应返回错误")
	} else if err != ErrNoTrustRoot {
		t.Fatalf("应返回 ErrNoTrustRoot，实际: %v", err)
	}
}

func TestSignAndVerifyManifest(t *testing.T) {
	trust, priv := testTrust(t)
	m := sampleManifest()

	raw, err := CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := SignManifest(m, priv)
	if err != nil {
		t.Fatal(err)
	}

	got, err := VerifyManifest(raw, sig, trust)
	if err != nil {
		t.Fatalf("合法签名应通过: %v", err)
	}
	if got.Version != m.Version || got.SHA256 != m.SHA256 {
		t.Fatalf("解析结果不符: %+v", got)
	}
}

// 清单被改一个字节，签名就失效。
func TestVerifyManifestRejectsTamperedManifest(t *testing.T) {
	trust, priv := testTrust(t)
	m := sampleManifest()
	sig, _ := SignManifest(m, priv)

	tampered := m
	tampered.AssetSize = 999
	raw, _ := CanonicalJSON(tampered)

	if _, err := VerifyManifest(raw, sig, trust); err == nil {
		t.Fatal("被篡改的清单应拒绝")
	}
}

// 用别人的私钥签名：验证必须失败。
func TestVerifyManifestRejectsForeignKey(t *testing.T) {
	trust, _ := testTrust(t)
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)

	m := sampleManifest()
	raw, _ := CanonicalJSON(m)
	sig, _ := SignManifest(m, otherPriv)

	if _, err := VerifyManifest(raw, sig, trust); err == nil {
		t.Fatal("非信任密钥签名的清单应拒绝")
	}
}

// 字段层面的拒绝：产品、平台、架构、schema、版本、摘要都要卡。
func TestManifestFieldValidation(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Manifest)
	}{
		{"schema", func(m *Manifest) { m.Schema = 99 }},
		{"product", func(m *Manifest) { m.Product = "other-product" }},
		{"platform", func(m *Manifest) { m.Platform = "linux" }},
		{"arch", func(m *Manifest) { m.Arch = "arm64" }},
		{"version", func(m *Manifest) { m.Version = "not-a-version" }},
		{"sha256", func(m *Manifest) { m.SHA256 = "short" }},
		{"assetSize", func(m *Manifest) { m.AssetSize = 0 }},
		{"assetName", func(m *Manifest) { m.AssetName = "" }},
	}
	for _, c := range cases {
		m := sampleManifest()
		c.mod(&m)
		if err := m.validate(); err == nil {
			t.Errorf("%s: 应被拒绝", c.name)
		}
	}
}

// 清单与下载物必须对得上，不能只比摘要。
func TestMatchAsset(t *testing.T) {
	m := sampleManifest()
	if err := m.MatchAsset(m.AssetName, m.AssetSize, m.SHA256); err != nil {
		t.Fatalf("一致时应通过: %v", err)
	}
	if err := m.MatchAsset("other.zip", m.AssetSize, m.SHA256); err == nil {
		t.Error("资产名不符应拒绝")
	}
	if err := m.MatchAsset(m.AssetName, m.AssetSize+1, m.SHA256); err == nil {
		t.Error("大小不符应拒绝")
	}
	if err := m.MatchAsset(m.AssetName, m.AssetSize, "ff"+m.SHA256[2:]); err == nil {
		t.Error("摘要不符应拒绝")
	}
}

// 生产信任根当前必须为空——没配就是没配，不能悄悄放行。
func TestDefaultTrustIsNotConfigured(t *testing.T) {
	tr := DefaultTrust()
	if tr.Configured() {
		t.Fatal("仓库里不应存在生产签名公钥；生成密钥需要所有者授权")
	}
	if tr.Note == "" {
		t.Fatal("应说明为什么不可用")
	}
}

func TestValidateSourceURL(t *testing.T) {
	ok := []string{
		"https://github.com/x/y/releases/download/v1/a.zip",
		"http://127.0.0.1:8080/a.zip",
		"http://localhost:8080/a.zip",
	}
	for _, u := range ok {
		if err := ValidateSourceURL(u); err != nil {
			t.Errorf("%s 应允许: %v", u, err)
		}
	}
	bad := []string{
		"",
		"http://example.com/a.zip",
		"ftp://example.com/a.zip",
		"file:///C:/a.zip",
	}
	for _, u := range bad {
		if err := ValidateSourceURL(u); err == nil {
			t.Errorf("%s 应拒绝", u)
		}
	}
}

func TestDecodeSignature(t *testing.T) {
	trust, priv := testTrust(t)
	m := sampleManifest()
	sig, _ := SignManifest(m, priv)

	if got, err := DecodeSignature(sig); err != nil || len(got) != ed25519.SignatureSize {
		t.Fatalf("裸二进制应可解析: %v", err)
	}
	if _, err := DecodeSignature([]byte("too short")); err == nil {
		t.Fatal("非法内容应拒绝")
	}
	_ = trust
}

// 下载产物与签名清单都校验通过后，记录里才允许标记 Signed。
func TestFetchWithSignedManifest(t *testing.T) {
	zipBody := makeZip(t, syntheticPE(nil))
	sums := sha256hex(zipBody) + "  pkg.zip\n"
	trust, priv := testTrust(t)

	m := Manifest{
		Schema: ManifestSchema, Product: ProductID, Version: "0.9.0",
		Platform: "windows", Arch: "amd64",
		AssetName: "pkg.zip", AssetSize: int64(len(zipBody)), SHA256: sha256hex(zipBody),
	}
	raw, _ := CanonicalJSON(m)
	sig, _ := SignManifest(m, priv)

	mux := http.NewServeMux()
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(raw) })
	mux.HandleFunc("/manifest.sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sig) })
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(zipBody) })
	srv := newTestServer(t, mux.ServeHTTP)
	defer srv.Close()

	c := &Checker{Current: "0.8.0", Client: srv.Client(), Trust: trust}
	plan := Plan{
		Version: "0.9.0", AssetURL: srv.URL + "/pkg.zip", AssetName: "pkg.zip",
		ChecksumsURL: srv.URL + "/checksums.txt",
		ManifestURL:  srv.URL + "/manifest.json", SignatureURL: srv.URL + "/manifest.sig",
	}

	staged, err := Fetch(context.Background(), c, plan, t.TempDir())
	if err != nil {
		t.Fatalf("签名链完整时应通过: %v", err)
	}
	if !staged.Record.Signed {
		t.Fatal("记录应标记为已签名验证")
	}
}

// 配了信任根但发布里没有清单：必须拒绝，不能当作「不需要签名」。
func TestFetchRejectsMissingManifestWhenTrustConfigured(t *testing.T) {
	zipBody := makeZip(t, syntheticPE(nil))
	sums := sha256hex(zipBody) + "  pkg.zip\n"
	trust, _ := testTrust(t)

	mux := http.NewServeMux()
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(zipBody) })
	srv := newTestServer(t, mux.ServeHTTP)
	defer srv.Close()

	c := &Checker{Current: "0.8.0", Client: srv.Client(), Trust: trust}
	plan := Plan{Version: "0.9.0", AssetURL: srv.URL + "/pkg.zip", AssetName: "pkg.zip", ChecksumsURL: srv.URL + "/checksums.txt"}

	if _, err := Fetch(context.Background(), c, plan, t.TempDir()); err == nil {
		t.Fatal("信任根已配置但缺少签名清单时应拒绝")
	}
}
