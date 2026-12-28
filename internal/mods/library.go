package mods

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"unicode/utf8"
)

// Library operates on the current importer root, never on paths found in
// third-party caches. Only the ZZMI adapter opts into Mod Hub's folder layout.
type Library struct {
	Dir, StateDir, Scope string
	Hub                  bool
}

type Group struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Skin      string `json:"skin,omitempty"`
	Icon      string `json:"icon,omitempty"`
}

type Detail struct {
	Group    string   `json:"group"`
	Tags     []string `json:"tags,omitempty"`
	Notes    string   `json:"notes,omitempty"`
	Author   string   `json:"author,omitempty"`
	Favorite bool     `json:"favorite"`
	Preview  bool     `json:"preview"`
	Modified int64    `json:"modified"`
	Issue    string   `json:"issue,omitempty"`
	born     int64
}

type PresetInfo struct {
	Name       string `json:"name"`
	Enabled    int    `json:"enabled"`
	Total      int    `json:"total"`
	Compatible bool   `json:"compatible"`
}

type Index struct {
	Revision string       `json:"revision"`
	Groups   []Group      `json:"groups"`
	Presets  []PresetInfo `json:"presets"`
	Undo     bool         `json:"undo"`
	Skipped  int          `json:"skipped"`
}

type Snapshot struct {
	Index     Index
	List      []Mod
	Details   map[string]*Detail
	Conflicts []Conflict
	state     savedState
}

func (l Library) Read() (*Snapshot, error) {
	return l.scan(true)
}

func (l Library) scan(decorate bool) (*Snapshot, error) {
	if strings.TrimSpace(l.Dir) == "" {
		return nil, ErrNotExist
	}
	dir, err := filepath.EvalSymlinks(l.Dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	state, err := l.readState()
	if err != nil {
		return nil, err
	}
	s := &Snapshot{Index: Index{Groups: []Group{}, Presets: []PresetInfo{}}, Details: map[string]*Detail{}, state: state}
	top, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var flat []fs.DirEntry
	for _, d := range top {
		if !d.IsDir() {
			if isLink(d) {
				s.Index.Skipped++
			}
			continue
		}
		if !l.Hub || !hubSection(d.Name()) {
			flat = append(flat, d)
			continue
		}
		if isLink(d) {
			s.Index.Skipped++
			continue
		}
		cats, err := fs.ReadDir(root.FS(), d.Name())
		if err != nil {
			return nil, err
		}
		// A flat mod can also be called UI or Weapons. Its own INI/metadata
		// takes precedence over a potential Mod Hub section name.
		if slices.ContainsFunc(cats, func(c fs.DirEntry) bool {
			return c.Type().IsRegular() && (strings.EqualFold(filepath.Ext(c.Name()), ".ini") || strings.EqualFold(c.Name(), ".zmm-meta.json"))
		}) {
			flat = append(flat, d)
			continue
		}
		for _, c := range cats {
			if isLink(c) {
				s.Index.Skipped++
				continue
			}
			if !c.IsDir() || !IsEnabledName(c.Name()) {
				continue
			}
			p := filepath.Join(d.Name(), c.Name())
			g := Group{Path: p, Name: c.Name()}
			var cat struct {
				Character string `json:"character_id"`
				Skin      string `json:"skin_id"`
			}
			hasCategory := readMeta(root, filepath.Join(p, "category.json"), &cat) == nil
			g.Character, g.Skin = cat.Character, cat.Skin
			children, err := fs.ReadDir(root.FS(), filepath.ToSlash(p))
			if err != nil {
				return nil, err
			}
			// Unassigned and _Conflicts are real buckets even without metadata.
			// Do not split a standalone mod (textures, meshes, etc.) into mods.
			if !hasCategory && !specialGroup(c.Name()) && !hasMetaChild(root, p, children) {
				s.Index.Skipped++
				continue
			}
			if decorate && g.Character != "" && slices.ContainsFunc(children, func(child fs.DirEntry) bool {
				return child.IsDir() && !isLink(child)
			}) {
				g.Icon = groupIcon(g)
			}
			s.Index.Groups = append(s.Index.Groups, g)
			if err = s.add(root, p, children, decorate); err != nil {
				return nil, err
			}
		}
	}
	if err = s.add(root, "", flat, decorate); err != nil {
		return nil, err
	}
	sort.SliceStable(s.List, func(i, j int) bool {
		a, b := s.List[i], s.List[j]
		if a.Enabled != b.Enabled {
			return a.Enabled
		}
		return strings.ToLower(a.RelPath) < strings.ToLower(b.RelPath)
	})
	s.finish(l.Scope, dir)
	return s, nil
}

func hubSection(n string) bool {
	switch strings.ToLower(n) {
	case "playable characters", "bangboos", "weapons", "enemies", "npcs", "ui":
		return true
	}
	return false
}
func specialGroup(n string) bool {
	return strings.EqualFold(n, "Unassigned") || strings.EqualFold(n, "_Conflicts")
}
func hasMetaChild(r *os.Root, parent string, entries []fs.DirEntry) bool {
	for _, d := range entries {
		if !d.IsDir() || isLink(d) {
			continue
		}
		if fi, e := r.Lstat(filepath.Join(parent, d.Name(), ".zmm-meta.json")); e == nil && fi.Mode().IsRegular() {
			return true
		}
	}
	return false
}
func isLink(e fs.DirEntry) bool { return e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

func readSmallFile(r *os.Root, path string, limit int64) ([]byte, error) {
	st, e := r.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("文件类型或大小不符合要求")
	}
	f, e := r.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("文件过大")
	}
	return b, e
}
func readMeta(r *os.Root, path string, v any) error {
	b, e := readSmallFile(r, path, 96<<10)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}

func (s *Snapshot) add(r *os.Root, group string, entries []fs.DirEntry, decorate bool) error {
	var siblings []Mod
	for _, e := range entries {
		if isLink(e) {
			s.Index.Skipped++
			continue
		}
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), stagePrefix) {
			s.Index.Skipped++
			continue
		}
		st, err := e.Info()
		if err != nil {
			return err
		}
		base := e.Name()
		name := DisplayName(base)
		if !IsEnabledName(base) {
			name = strings.TrimPrefix(name, " ")
		}
		m := Mod{Name: name, DirName: base, RelPath: filepath.Join(group, base), Enabled: IsEnabledName(base), ModTime: st.ModTime()}
		d := &Detail{Group: group, Modified: st.ModTime().Unix()}
		// Directory write times can settle after a scan on Windows, and also
		// change when a mod updates a screenshot. The directory's creation
		// time identifies a replacement without invalidating every read.
		if attr, ok := st.Sys().(*syscall.Win32FileAttributeData); ok {
			d.born = attr.CreationTime.Nanoseconds()
		}
		if !safeName(name) || !IsEnabledName(name) {
			d.Issue = "目录名无法安全恢复，请先检查禁用前缀"
		}
		if decorate {
			var meta struct {
				Tags   []string `json:"tags"`
				Author string   `json:"author"`
				Notes  string   `json:"notes"`
			}
			if err := readMeta(r, filepath.Join(m.RelPath, ".zmm-meta.json"), &meta); err == nil {
				d.Author = meta.Author
				d.Tags = meta.Tags
				d.Notes = meta.Notes
			}
			if a, ok := s.state.Annotations[key(m)]; ok {
				d.Favorite = a.Favorite
				if a.Edited {
					d.Tags = a.Tags
					d.Notes = a.Notes
				}
			}
			if files, err := fs.ReadDir(r.FS(), filepath.ToSlash(m.RelPath)); err == nil {
				for _, f := range files {
					if !f.Type().IsRegular() {
						continue
					}
					if previewName(f.Name()) {
						d.Preview = true
						break
					}
				}
			}
		}
		s.Details[m.RelPath] = d
		siblings = append(siblings, m)
	}
	for _, c := range DetectConflicts(siblings) {
		if group != "" {
			c.Reason = filepath.Base(group) + " · " + c.Reason
		}
		for _, n := range c.Names {
			if d := s.Details[filepath.Join(group, n)]; d != nil {
				d.Issue = c.Reason
			}
		}
		s.Conflicts = append(s.Conflicts, c)
	}
	s.List = append(s.List, siblings...)
	return nil
}
func safeName(n string) bool {
	return n != "" && n != "." && n != ".." && n == strings.TrimSpace(n) && !strings.HasSuffix(n, ".") && utf8.ValidString(n) &&
		filepath.IsLocal(n) && !strings.ContainsAny(n, "/\\:\x00*?\"<>|") && !strings.ContainsFunc(n, func(c rune) bool { return c < 32 })
}
func key(m Mod) string { return strings.ToLower(filepath.Join(filepath.Dir(m.RelPath), m.Name)) }
func (s *Snapshot) set() map[string]bool {
	out := map[string]bool{}
	for _, m := range s.List {
		if s.Details[m.RelPath].Issue == "" {
			out[key(m)] = m.Enabled
		}
	}
	return out
}
func compatible(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}
func (s *Snapshot) finish(scope, dir string) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode([]string{scope, strings.ToLower(dir)})
	_ = enc.Encode(s.state)
	for _, g := range s.Index.Groups {
		_ = enc.Encode(g.Path)
	}
	for _, m := range s.List {
		_ = enc.Encode([]any{m.RelPath, s.Details[m.RelPath].born, s.Details[m.RelPath].Issue})
	}
	s.Index.Revision = fmt.Sprintf("%x", h.Sum(nil))
	set := s.set()
	for name, p := range s.state.Presets {
		n := 0
		for _, on := range p {
			if on {
				n++
			}
		}
		s.Index.Presets = append(s.Index.Presets, PresetInfo{name, n, len(p), compatible(p, set)})
	}
	slices.SortFunc(s.Index.Presets, func(a, b PresetInfo) int { return strings.Compare(a.Name, b.Name) })
	s.Index.Undo = len(s.state.Before) > 0 && s.state.matchesAfter(set)
}

func previewName(name string) bool {
	switch strings.ToLower(name) {
	case "preview.png", "preview.jpg", "preview.jpeg", "preview.webp", "thumbnail.png", "thumbnail.webp", "thumbnail.jpg", "preveiw.png":
		return true
	}
	return false
}

func imageURL(r *os.Root, path string, limit int64) string {
	b, err := readSmallFile(r, path, limit)
	if err != nil {
		return ""
	}
	t := http.DetectContentType(b)
	switch t {
	case "image/jpeg", "image/png", "image/webp":
		return "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(b)
	}
	return ""
}

// The small character icon is only a category marker. Never present it as a mod preview.
func groupIcon(g Group) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	r, err := os.OpenRoot(filepath.Join(dir, "com.zzzmodhub.app", "images"))
	if err != nil {
		return ""
	}
	defer r.Close()
	name, _, _ := strings.Cut(g.Name, " - ")
	for _, v := range []string{strings.Replace(g.Name, " - ", " ", 1), name} {
		file := "Agent " + v + " Icon.webp"
		if safeName(file) {
			if icon := imageURL(r, file, 96<<10); icon != "" {
				return icon
			}
		}
	}
	return ""
}
