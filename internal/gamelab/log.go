package gamelab

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Only filtered lines reach disk. A single service can produce long JSON
// messages (or split a credential across writes), so filter complete lines.
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
var sensitive = regexp.MustCompile(`(?i)password|passwd|passphrase|pass\s*[:=]|pwd\b|token|secret|cookie|session[_ -]?id|authoriz|private.?key|credential|api.?key|access.?key|combo.?key|login.?key|bearer |account|username|registration|mongodb(\+srv)?://|密码|口令|令牌|账号|用户名|密钥|激活码|凭据|电子邮件|[a-z0-9.+_-]+@[a-z0-9.-]+\.[a-z]+|[a-z0-9_+/=-]{40,}`)
var params = regexp.MustCompile(`\?[^\s]+`)

func redact(raw string) string {
	s := strings.TrimSpace(ansi.ReplaceAllString(raw, ""))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if sensitive.MatchString(s) {
		return "〔已隐藏敏感日志〕"
	}
	s = params.ReplaceAllString(s, "?…")
	r := []rune(s)
	if len(r) > 500 {
		return string(r[:500]) + "…"
	}
	return s
}

type logbook struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int
}

func (l Layout) logPath() string {
	if l.Key == Genshin || l.Key == ZZZ {
		return filepath.Join(l.Data, "server-"+l.Channel+".log")
	}
	return filepath.Join(l.Data, "server.log")
}
func (l Layout) openLog() (*logbook, error) {
	if err := os.MkdirAll(l.Data, 0700); err != nil {
		return nil, err
	}
	book := &logbook{path: l.logPath()}
	return book, book.rotate()
}
func (b *logbook) rotate() error {
	if b.f != nil {
		b.f.Close()
		b.f = nil
	}
	if err := os.Rename(b.path, b.path+".previous"); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(b.path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	b.f = f
	b.size = 0
	return nil
}
func (b *logbook) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.f != nil {
		b.f.Close()
		b.f = nil
	}
}
func (b *logbook) line(service, s string) {
	s = redact(s)
	if s == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.f == nil {
		return
	}
	if b.size > 2<<20 && b.rotate() != nil {
		return
	}
	n, _ := fmt.Fprintf(b.f, "%s  [%s] %s\n", time.Now().Format("15:04:05"), service, s)
	b.size += n
}

type lineWriter struct {
	book      *logbook
	name      string
	line      []byte
	truncated bool
}

func serviceLine(name string, line []byte) string {
	if name == "MongoDB" {
		// Avoid echoing raw documents, connection strings or client metadata.
		var event struct {
			Severity string `json:"s"`
			Message  string `json:"msg"`
		}
		if json.Unmarshal(line, &event) == nil {
			if event.Severity == "I" && event.Message != "Waiting for connections" && event.Message != "Shutdown complete" {
				return ""
			}
			return event.Severity + " " + event.Message
		}
	}
	if name == "AstaPS" && !utf8.Valid(line) {
		if b, err := simplifiedchinese.GBK.NewDecoder().Bytes(line); err == nil {
			return string(b)
		}
	}
	return string(line)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			end = len(p)
		}
		if len(w.line)+end > 8192 {
			w.truncated = true
		}
		if !w.truncated {
			w.line = append(w.line, p[:end]...)
		}
		if end == len(p) {
			break
		}
		if !w.truncated {
			w.book.line(w.name, serviceLine(w.name, w.line))
		} else {
			w.book.line(w.name, "〔已省略过长的日志〕")
		}
		w.line = w.line[:0]
		w.truncated = false
		p = p[end+1:]
	}
	return n, nil
}
func Tail(path string, lines int) (string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("无法打开服务端日志")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	const limit = 128 << 10
	start := max(0, st.Size()-limit)
	buf, err := io.ReadAll(io.NewSectionReader(f, start, limit))
	if err != nil {
		return "", err
	}
	if start != 0 {
		_, buf, _ = bytes.Cut(buf, []byte{'\n'})
	}
	parts := strings.Split(strings.TrimRight(string(buf), "\r\n"), "\n")
	parts = parts[max(0, len(parts)-min(300, max(1, lines))):]
	for i, line := range parts {
		parts[i] = redact(line)
	}
	return strings.Join(parts, "\n"), nil
}
func (l Layout) Logs(n int) (string, error) { return Tail(l.logPath(), n) }
