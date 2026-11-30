package update

import (
	"context"
	"encoding/binary"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// R6-05 的核心回归：仅以 MZ 开头的垃圾不得被认定为合格程序。
//
// 旧实现只查两个字节，于是 "MZ fake executable payload" 也能通过，
// 一个 HTML 错误页只要前面补个 MZ 就能被装成新版本。
func TestVerifyExecutableRejectsBareMZ(t *testing.T) {
	dir := t.TempDir()
	for _, body := range []string{
		"MZ",
		"MZ fake executable payload",
		strings.Repeat("MZ", 400),
	} {
		p := filepath.Join(dir, "bad.exe")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		mustReject(t, "裸 MZ 载荷", func() error { return verifyExecutable(p, "amd64") })
	}
}

func TestVerifyExecutableAcceptsSyntheticPE(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ok.exe")
	if err := os.WriteFile(p, syntheticPE([]byte("body")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyExecutable(p, "amd64"); err != nil {
		t.Fatalf("合法 PE32+ AMD64 应通过: %v", err)
	}
}

// 架构不符必须拒绝：把 arm64 的映像装到 x64 上只会得到一个起不来的程序。
func TestVerifyExecutableRejectsWrongArch(t *testing.T) {
	img := syntheticPE(nil)
	binary.LittleEndian.PutUint16(img[0x80+4:], machineARM64)

	p := filepath.Join(t.TempDir(), "arm.exe")
	if err := os.WriteFile(p, img, 0o644); err != nil {
		t.Fatal(err)
	}
	mustReject(t, "arm64 映像", func() error { return verifyExecutable(p, "amd64") })
}

func TestVerifyExecutableRejectsPE32(t *testing.T) {
	img := syntheticPE(nil)
	binary.LittleEndian.PutUint16(img[0x80+24:], 0x10B) // PE32

	p := filepath.Join(t.TempDir(), "pe32.exe")
	if err := os.WriteFile(p, img, 0o644); err != nil {
		t.Fatal(err)
	}
	mustReject(t, "PE32 映像", func() error { return verifyExecutable(p, "amd64") })
}

// 下载中途取消：必须留下错误，且不残留半成品。
func TestFetchHonoursCancellation(t *testing.T) {
	zipBody := makeZip(t, syntheticPE(nil))
	sums := sha256hex(zipBody) + "  pkg.zip\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sums))
	})
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		_, _ = w.Write(zipBody)
		// 写不完就一直不结束，等客户端取消
		<-time.After(5 * time.Second)
	})
	srv := newTestServer(t, mux.ServeHTTP)
	defer srv.Close()

	c := &Checker{Current: "0.8.0", Client: srv.Client()}
	plan := Plan{Version: "0.9.0", AssetURL: srv.URL + "/pkg.zip", AssetName: "pkg.zip", ChecksumsURL: srv.URL + "/checksums.txt"}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	dir := t.TempDir()
	if _, err := FetchWith(ctx, c, plan, dir, FetchOptions{}); err == nil {
		t.Fatal("取消的下载应报错")
	}
	// 暂存目录必须被清理干净
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".staging-") {
			t.Fatalf("取消后残留暂存目录: %s", e.Name())
		}
	}
}

// 进度回调要能被调到，且单调递增。
func TestFetchReportsProgress(t *testing.T) {
	zipBody := makeZip(t, syntheticPE(nil))
	sums := sha256hex(zipBody) + "  pkg.zip\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(zipBody) })
	srv := newTestServer(t, mux.ServeHTTP)
	defer srv.Close()

	c := &Checker{Current: "0.8.0", Client: srv.Client()}
	plan := Plan{Version: "0.9.0", AssetURL: srv.URL + "/pkg.zip", AssetName: "pkg.zip", ChecksumsURL: srv.URL + "/checksums.txt"}

	var last int64
	calls := 0
	_, err := FetchWith(context.Background(), c, plan, t.TempDir(), FetchOptions{
		Progress: func(done, _ int64) {
			if done < last {
				t.Errorf("进度倒退: %d -> %d", last, done)
			}
			last = done
			calls++
		},
	})
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}
	if calls == 0 {
		t.Fatal("进度回调从未被调用")
	}
}

// 下载完成后必须留下可应用记录；记录里的摘要是 zip 的摘要。
func TestFetchWritesVerifiedRecord(t *testing.T) {
	zipBody := makeZip(t, syntheticPE(nil))
	sums := sha256hex(zipBody) + "  pkg.zip\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc("/pkg.zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(zipBody) })
	srv := newTestServer(t, mux.ServeHTTP)
	defer srv.Close()

	c := &Checker{Current: "0.8.0", Client: srv.Client()}
	plan := Plan{Version: "0.9.0", AssetURL: srv.URL + "/pkg.zip", AssetName: "pkg.zip", ChecksumsURL: srv.URL + "/checksums.txt"}

	dir := t.TempDir()
	staged, err := Fetch(context.Background(), c, plan, dir)
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}

	rec, ok, err := ReadRecord(staged.Dir)
	if err != nil || !ok {
		t.Fatalf("应写下记录: ok=%v err=%v", ok, err)
	}
	if !rec.Verified {
		t.Fatal("记录应标记为已验证")
	}
	if rec.SHA256 != sha256hex(zipBody) {
		t.Fatalf("记录里的摘要不对: %s", rec.SHA256)
	}
	if rec.Version != "0.9.0" {
		t.Fatalf("记录版本不对: %s", rec.Version)
	}

	// 未验证记录不得被选为可应用
	if _, found, _ := BestApplicable(dir, "0.8.0"); !found {
		t.Fatal("已验证且更高的版本应可应用")
	}
}
