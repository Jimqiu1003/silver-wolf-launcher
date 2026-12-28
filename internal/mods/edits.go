package mods

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// No caller-provided path is used as a rename destination. Paths and group
// names must exactly match a new scan of the same importer and game edition.
type Edit struct {
	Revision string   `json:"revision"`
	Action   string   `json:"action"`
	Paths    []string `json:"paths"`
	Name     string   `json:"name"`
	Tags     []string `json:"tags"`
	Notes    string   `json:"notes"`
	Group    string   `json:"group"`
	Source   string   `json:"source"`
}

type annotation struct {
	Tags             []string
	Notes            string
	Favorite, Edited bool
}
type savedState struct {
	Presets       map[string]map[string]bool
	Before, After map[string]bool
	Annotations   map[string]annotation
}

func (s savedState) matchesAfter(live map[string]bool) bool {
	return maps.Equal(s.After, live) && compatible(s.Before, live)
}

const stateFile = "mod-library.json"

var ErrChanged = errors.New("MOD 列表、预设或游戏版本已变化，请刷新后重试")

func (l Library) readState() (savedState, error) {
	var s savedState
	if l.StateDir != "" {
		r, e := os.OpenRoot(l.StateDir)
		if e == nil {
			defer r.Close()
			b, err := readSmallFile(r, stateFile, 4<<20)
			switch {
			case err == nil:
				if json.Unmarshal(b, &s) != nil {
					return s, errors.New("无法读取银狼 MOD 方案，请检查 " + stateFile)
				}
			case !os.IsNotExist(err):
				return s, err
			}
		} else if !os.IsNotExist(e) {
			return s, e
		}
	}
	if s.Presets == nil {
		s.Presets = map[string]map[string]bool{}
	}
	if s.Annotations == nil {
		s.Annotations = map[string]annotation{}
	}
	return s, nil
}
func (l Library) save(s savedState) error {
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	if len(b) > 4<<20 {
		return errors.New("MOD 方案文件过大，请先整理方案")
	}
	f, e := os.CreateTemp(l.StateDir, ".library-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(l.StateDir, stateFile))
}

func (l Library) Apply(edit Edit) (string, error) {
	if l.StateDir == "" || edit.Revision == "" {
		return "", ErrChanged
	}
	if err := os.MkdirAll(l.StateDir, 0700); err != nil {
		return "", err
	}
	lock, err := windows.UTF16PtrFromString(filepath.Join(l.StateDir, "library.lock"))
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(lock, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return "", errors.New("另一窗口正在整理这个 MOD 库")
	}
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	s, err := l.scan(false)
	if err != nil {
		return "", err
	}
	if edit.Revision != s.Index.Revision {
		return "", ErrChanged
	}
	return l.apply(s, edit)
}

func (l Library) apply(s *Snapshot, e Edit) (string, error) {
	byPath := make(map[string]Mod, len(s.List))
	for _, m := range s.List {
		byPath[m.RelPath] = m
	}
	current := s.set()
	next := maps.Clone(current)
	var sel []Mod
	for _, path := range e.Paths {
		m, ok := byPath[path]
		if !ok {
			return "", ErrUnsafePath
		}
		if reason := s.Details[path].Issue; reason != "" {
			return "", errors.New(reason)
		}
		delete(byPath, path)
		sel = append(sel, m)
	}
	if e.Group != "" && !slices.ContainsFunc(s.Index.Groups, func(g Group) bool { return g.Path == e.Group }) {
		return "", ErrUnsafePath
	}
	name := strings.TrimSpace(e.Name)
	state := s.state
	switch e.Action {
	case "favorite", "edit":
		if len(sel) != 1 {
			return "", ErrUnsafePath
		}
		id := key(sel[0])
		a := state.Annotations[id]
		if e.Action == "favorite" {
			a.Favorite = !a.Favorite
		} else {
			if len(e.Tags) > 16 || utf8.RuneCountInString(e.Notes) > 1000 {
				return "", errors.New("最多 16 个标签，备注不超过 1000 字")
			}
			a.Tags = nil
			for _, t := range e.Tags {
				t = strings.TrimSpace(t)
				if utf8.RuneCountInString(t) > 32 {
					return "", errors.New("单个标签不超过 32 字")
				}
				if t != "" && !slices.Contains(a.Tags, t) {
					a.Tags = append(a.Tags, t)
				}
			}
			a.Notes = strings.TrimSpace(e.Notes)
			a.Edited = true
		}
		state.Annotations[id] = a
		return "已保存到银狼", l.save(state)
	case "save":
		if name == "" || utf8.RuneCountInString(name) > 48 {
			return "", errors.New("请输入 1 到 48 字的方案名称")
		}
		if len(current) == 0 || len(current) != len(s.List) {
			return "", errors.New("请先检查 MOD 名称和冲突")
		}
		if len(state.Presets) >= 50 {
			return "", errors.New("最多保留 50 个方案")
		}
		for n := range state.Presets {
			if strings.EqualFold(n, name) {
				return "", errors.New("已有同名方案，请换一个名称")
			}
		}
		state.Presets[name] = current
		return "已保存方案「" + name + "」", l.save(state)
	case "forget":
		if _, ok := state.Presets[name]; !ok {
			return "", ErrChanged
		}
		delete(state.Presets, name)
		return "已移除方案，MOD 文件保留", l.save(state)
	case "restore":
		p, exists := state.Presets[name]
		if !exists || len(current) != len(s.List) || !compatible(p, current) {
			return "", errors.New("方案中的 MOD 与当前目录不同，没有修改文件")
		}
		next = maps.Clone(p)
	case "undo":
		if !state.matchesAfter(current) {
			return "", ErrChanged
		}
		next = maps.Clone(state.Before)
	case "enable", "disable":
		if len(sel) == 0 {
			return "", errors.New("请先选择 MOD")
		}
		for _, m := range sel {
			next[key(m)] = e.Action == "enable"
		}
	case "solo":
		if len(sel) != 1 {
			return "", ErrUnsafePath
		}
		group := s.Details[sel[0].RelPath].Group
		if group == "" || specialGroup(filepath.Base(group)) {
			return "", ErrUnsafePath
		}
		for _, m := range s.List {
			d := s.Details[m.RelPath]
			if d.Group == group {
				if d.Issue != "" {
					return "", errors.New(d.Issue)
				}
				next[key(m)] = m.RelPath == sel[0].RelPath
			}
		}
	case "import":
		if len(s.Index.Groups) > 0 && e.Group == "" {
			return "", errors.New("请为新 MOD 选择角色或未分配目录")
		}
		return l.importLocal(s, e)
	case "move":
		if len(sel) == 0 || e.Group == "" {
			return "", ErrUnsafePath
		}
		return l.move(s, sel, e.Group)
	default:
		return "", errors.New("未知的 MOD 操作")
	}
	var plan []rename
	for _, m := range s.List {
		on, ok := next[key(m)]
		if !ok || on == m.Enabled {
			continue
		}
		parent := s.Details[m.RelPath].Group
		to := m.Name
		if !on {
			to = disabledName(parent, m.Name)
		}
		plan = append(plan, rename{m.RelPath, filepath.Join(parent, to)})
	}
	if len(plan) == 0 {
		return "当前已是这个状态", nil
	}
	state.Before, state.After = current, next
	if e.Action == "undo" {
		state.Before, state.After = nil, nil
	}
	err := l.commit(plan, state)
	return fmt.Sprintf("已切换 %d 个 MOD", len(plan)), err
}

func disabledName(group, name string) string {
	if group != "" {
		return DisabledPrefix + " " + name
	}
	return DisabledPrefix + name
}

func (l Library) move(s *Snapshot, sel []Mod, group string) (string, error) {
	var plan []rename
	next := s.state
	existing := s.set()
	for _, m := range sel {
		if filepath.Dir(m.RelPath) == group {
			continue
		}
		base := m.Name
		if !m.Enabled {
			base = disabledName(group, base)
		}
		dst := filepath.Join(group, base)
		old, id := key(m), strings.ToLower(filepath.Join(group, m.Name))
		if _, found := existing[id]; found {
			return "", ErrConflict
		}
		for _, other := range s.List {
			if key(other) == id {
				return "", ErrConflict
			}
		}
		existing[id] = m.Enabled
		if _, ok := next.Annotations[id]; ok {
			return "", ErrConflict
		}
		if a, ok := next.Annotations[old]; ok {
			next.Annotations[id] = a
			delete(next.Annotations, old)
		}
		for _, preset := range next.Presets {
			if _, ok := preset[id]; ok {
				return "", ErrConflict
			}
			if v, ok := preset[old]; ok {
				preset[id] = v
				delete(preset, old)
			}
		}
		plan = append(plan, rename{m.RelPath, dst})
	}
	if len(plan) == 0 {
		return "已在所选分组", nil
	}
	next.Before, next.After = nil, nil
	return fmt.Sprintf("已将 %d 个 MOD 移至 %s", len(plan), filepath.Base(group)), l.commit(plan, next)
}

type rename struct{ from, to string }

func (l Library) commit(plan []rename, state savedState) error {
	r, e := os.OpenRoot(l.Dir)
	if e != nil {
		return e
	}
	defer r.Close()
	for _, p := range plan {
		st, err := r.Lstat(p.from)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return ErrChanged
		}
		if err = vacant(r, p.to); err != nil {
			return err
		}
	}
	done := 0
	for _, p := range plan {
		if e = vacant(r, p.to); e != nil {
			break
		}
		if e = r.Rename(p.from, p.to); e != nil {
			break
		}
		done++
	}
	if e == nil {
		e = l.save(state)
	}
	if e == nil {
		return nil
	}
	// Never replace a folder another manager may have created mid-operation.
	for i := done - 1; i >= 0; i-- {
		p := plan[i]
		err := vacant(r, p.from)
		if err == nil {
			err = r.Rename(p.to, p.from)
		}
		if err != nil {
			e = errors.Join(e, fmt.Errorf("回退失败，请检查 %s: %w", p.to, err))
		}
	}
	return e
}
func vacant(r *os.Root, path string) error {
	_, e := r.Lstat(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	return fmt.Errorf("%w: %s", ErrConflict, path)
}
