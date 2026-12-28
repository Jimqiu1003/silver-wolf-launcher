package mods

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Inspection struct {
	Preview  string   `json:"preview"`
	Bindings []string `json:"bindings"`
	Files    int      `json:"files"`
	Bytes    int64    `json:"bytes"`
	INI      int      `json:"ini"`
	Partial  bool     `json:"partial"`
}

// Only read the selected entry. A library refresh does not traverse textures or
// parse every INI in the collection. Never send raw INI commands to the webview.
func (l Library) Inspect(revision, path string) (Inspection, error) {
	var result Inspection
	s, e := l.scan(false)
	if e != nil {
		return result, e
	}
	if revision != s.Index.Revision {
		return result, ErrChanged
	}
	_, ok := s.Details[path]
	if !ok {
		return result, ErrUnsafePath
	}
	r, e := os.OpenRoot(l.Dir)
	if e != nil {
		return result, e
	}
	defer r.Close()
	sub, e := r.OpenRoot(path)
	if e != nil {
		return result, e
	}
	defer sub.Close()
	budget := 8 << 20
	n := 0
	e = fs.WalkDir(sub.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		n++
		if n > 20000 {
			result.Partial = true
			return fs.SkipAll
		}
		if name == "." {
			return nil
		}
		if isLink(entry) || !IsEnabledName(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if filepath.Dir(name) == "." && previewName(entry.Name()) && result.Preview == "" {
			result.Preview = imageURL(sub, name, 5<<20)
		}
		result.Files++
		result.Bytes += info.Size()
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".ini") {
			return nil
		}
		result.INI++
		if info.Size() > 1<<20 || int64(budget) < info.Size() {
			result.Partial = true
			return nil
		}
		b, err := readSmallFile(sub, filepath.FromSlash(name), 1<<20)
		if err != nil {
			return err
		}
		budget -= len(b)
		sc := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
		keys := false
		for sc.Scan() {
			line, _, _ := strings.Cut(sc.Text(), ";")
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") {
				keys = strings.HasPrefix(strings.ToLower(line), "[key")
				continue
			}
			if !keys {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			k = strings.ToLower(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			if !ok || (k != "key" && k != "back") || v == "" || len(v) > 90 || len(result.Bindings) >= 40 {
				continue
			}
			if !slices.Contains(result.Bindings, v) {
				result.Bindings = append(result.Bindings, v)
			}
		}
		if sc.Err() != nil {
			result.Partial = true
		}
		return nil
	})
	if e != nil {
		return Inspection{}, fmt.Errorf("读取 MOD 内容失败: %w", e)
	}
	return result, nil
}
