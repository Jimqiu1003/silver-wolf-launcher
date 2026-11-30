//go:build windows

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTailFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")
	if err := os.WriteFile(p, []byte("a\nb\nc\nd\ne\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		n    int
		want string
	}{
		{2, "d\ne"},
		{5, "a\nb\nc\nd\ne"},
		{0, "a\nb\nc\nd\ne"},  // 0 = 不截断
		{99, "a\nb\nc\nd\ne"}, // 超过总行数
	}
	for _, c := range cases {
		got, err := tailFile(p, c.n)
		if err != nil {
			t.Fatalf("tailFile(%d): %v", c.n, err)
		}
		if got != c.want {
			t.Errorf("tailFile(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

// 日志是 Windows 行尾时也要切对，否则尾部会带上 \r。
func TestTailFileCRLF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")
	if err := os.WriteFile(p, []byte("x\r\ny\r\nz\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := tailFile(p, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "y\nz" {
		t.Fatalf("tailFile = %q", got)
	}
	if strings.ContainsRune(got, '\r') {
		t.Fatal("输出不应包含 \\r")
	}
}

func TestTailFileMissing(t *testing.T) {
	if _, err := tailFile(filepath.Join(t.TempDir(), "nope"), 10); err == nil {
		t.Fatal("文件不存在应返回错误")
	}
}

func TestTailFileEmpty(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := tailFile(p, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("空文件应返回空串, got %q", got)
	}
}

// 关键：日志远大于一个读取窗口时，必须继续往前扩并正好凑够 n 行，
// 而且不能把窗口起点那半行残缺内容带出来。
func TestTailFileLargeUsesWindowGrowth(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")

	const total = 5000
	var sb strings.Builder
	for i := 0; i < total; i++ {
		fmt.Fprintf(&sb, "line-%05d-xxxxxxxxxxxxxxxxxxxxxxxx\r\n", i)
	}
	if err := os.WriteFile(p, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if st.Size() < 100<<10 {
		t.Fatalf("测试文件应超过 100KB 才有意义, got %d", st.Size())
	}

	// 要 2000 行：约 60KB，超过初始 32KB 窗口，会触发扩容。
	got, err := tailFile(p, 2000)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 2000 {
		t.Fatalf("行数 = %d, want 2000", len(lines))
	}
	if lines[0] != fmt.Sprintf("line-%05d-xxxxxxxxxxxxxxxxxxxxxxxx", total-2000) {
		t.Fatalf("首行 = %q，说明窗口起点切在了行中间", lines[0])
	}
	if lines[len(lines)-1] != fmt.Sprintf("line-%05d-xxxxxxxxxxxxxxxxxxxxxxxx", total-1) {
		t.Fatalf("末行 = %q", lines[len(lines)-1])
	}
}
