package mods

import (
	"archive/zip"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	stagePrefix    = "DISABLED .silver-wolf-import-"
	maxFiles       = 8192
	maxImportBytes = 2 << 30
)

// Import one local mod into an already-known category, initially disabled.
// Copy only data assets. Never invoke an archive handler, game or script.
func (l Library) importLocal(s *Snapshot, e Edit) (string, error) {
	if !filepath.IsAbs(e.Source) || strings.HasPrefix(e.Source, `\\`) || strings.Contains(e.Source[2:], ":") {
		return "", ErrUnsafePath
	}
	st, err := os.Lstat(e.Source)
	if err != nil {
		return "", err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", ErrUnsafePath
	}
	src, err := filepath.EvalSymlinks(e.Source)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(l.Dir)
	if err != nil {
		return "", err
	}
	if within(root, src) || within(src, root) || strings.HasPrefix(src, `\\`) {
		return "", ErrUnsafePath
	}
	var files fs.FS
	name := filepath.Base(src)
	switch {
	case st.IsDir():
		in, err := os.OpenRoot(src)
		if err != nil {
			return "", err
		}
		defer in.Close()
		files = in.FS()
	case st.Mode().IsRegular() && strings.EqualFold(filepath.Ext(src), ".zip"):
		if st.Size() > maxImportBytes {
			return "", errors.New("压缩包超过 2 GiB")
		}
		a, err := zip.OpenReader(src)
		if err != nil {
			return "", err
		}
		defer a.Close()
		if len(a.File) > maxFiles {
			return "", errors.New("压缩包文件过多")
		}
		seen := make(map[string]bool)
		for _, f := range a.File {
			p := strings.TrimSuffix(f.Name, "/")
			if !relativeAsset(p) || seen[strings.ToLower(p)] || (!f.Mode().IsRegular() && !f.Mode().IsDir()) {
				return "", ErrUnsafePath
			}
			seen[strings.ToLower(p)] = true
		}
		files = a
		name = strings.TrimSuffix(name, filepath.Ext(name))
	default:
		return "", errors.New("请选择本地 MOD 文件夹或 ZIP 包")
	}
	name = strings.TrimSpace(DisplayName(name))
	if !safeName(name) || !IsEnabledName(name) || strings.HasPrefix(name, ".silver-wolf-import-") || (l.Hub && hubSection(name)) {
		return "", ErrUnsafePath
	}
	for _, m := range s.List {
		if key(m) == strings.ToLower(filepath.Join(e.Group, name)) {
			return "", ErrConflict
		}
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	target := filepath.Join(e.Group, disabledName(e.Group, name))
	check := func() error {
		if err := vacant(r, target); err != nil {
			return err
		}
		return vacant(r, filepath.Join(e.Group, name))
	}
	if err = check(); err != nil {
		return "", err
	}
	stage := filepath.Join(e.Group, stagePrefix+rand.Text())
	if err = r.Mkdir(stage, 0700); err != nil {
		return "", err
	}
	defer func() {
		if stage != "" {
			_ = r.RemoveAll(stage)
		}
	}()
	if err = copyAssets(r, stage, files); err != nil {
		return "", err
	}
	if err = check(); err != nil {
		return "", err
	}
	if err = r.Rename(stage, target); err != nil {
		return "", err
	}
	stage = ""
	return "已导入「" + name + "」，默认停用", nil
}

func within(root, child string) bool {
	p, err := filepath.Rel(root, child)
	return err == nil && (p == "." || filepath.IsLocal(p))
}
func relativeAsset(path string) bool {
	if !fs.ValidPath(path) || strings.Count(path, "/") > 24 || len(path) > 900 {
		return false
	}
	for _, p := range strings.Split(path, "/") {
		if !safeName(p) {
			return false
		}
	}
	return true
}
func copyAssets(dst *os.Root, stage string, source fs.FS) error {
	count := 0
	var size int64
	hasINI := false
	err := fs.WalkDir(source, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == "." {
			return err
		}
		count++
		if count > maxFiles || !relativeAsset(path) || isLink(d) {
			return ErrUnsafePath
		}
		out := filepath.Join(stage, filepath.FromSlash(path))
		if d.IsDir() {
			if !IsEnabledName(d.Name()) {
				return errors.New("包内有已停用目录，请单独选择要导入的 MOD")
			}
			return dst.Mkdir(out, 0700)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > maxImportBytes-size {
			return errors.New("只支持总大小不超过 2 GiB 的普通 MOD 文件")
		}
		size += info.Size()
		switch strings.ToLower(filepath.Ext(d.Name())) {
		case ".ini":
			if strings.EqualFold(d.Name(), "d3dx.ini") {
				return errors.New("请导入单个 MOD，不要导入加载器配置")
			}
			if IsEnabledName(d.Name()) {
				hasINI = true
			}
		case ".dds", ".buf", ".ib", ".vb", ".bin", ".hlsl", ".fx", ".hlsli", ".ps", ".vs", ".json", ".png", ".webp", ".jpg", ".jpeg", ".gif", ".txt", ".md", ".wav", ".ogg", ".mp3", ".toml", ".bak":
		default:
			return fmt.Errorf("不支持导入这种文件：%s", d.Name())
		}
		f, err := source.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		to, err := dst.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		n, err := io.Copy(to, io.LimitReader(f, info.Size()+1))
		if ce := to.Close(); err == nil {
			err = ce
		}
		if err != nil {
			return err
		}
		if n != info.Size() {
			return errors.New("复制过程中源文件已变化")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !hasINI {
		return errors.New("没有找到可用的 MOD .ini 文件")
	}
	return nil
}
