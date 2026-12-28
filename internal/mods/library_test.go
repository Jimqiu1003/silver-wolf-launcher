package mods

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func fixtureLibrary(t *testing.T) Library {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	return Library{Dir: filepath.Join(root, "Mods"), StateDir: filepath.Join(root, "state"), Scope: "zzz-local", Hub: true}
}
func dataFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}
func readLibrary(t *testing.T, l Library) *Snapshot {
	t.Helper()
	s, err := l.Read()
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func applyChange(t *testing.T, l Library, e Edit) *Snapshot {
	t.Helper()
	e.Revision = readLibrary(t, l).Index.Revision
	if _, err := l.Apply(e); err != nil {
		t.Fatal(err)
	}
	return readLibrary(t, l)
}
func TestHubGroupsAndLocalDetails(t *testing.T) {
	l := fixtureLibrary(t)
	g := filepath.Join("Playable Characters", "Agent - Style")
	a := filepath.Join(g, "A")
	b := filepath.Join(g, "DISABLED B")
	dataFile(t, l.Dir, filepath.Join(g, "category.json"), `{"character_id":"hero","skin_id":"base"}`)
	meta := dataFile(t, l.Dir, filepath.Join(a, ".zmm-meta.json"), `{"tags":["Outfit"],"notes":"local","author":"Author","full_path":"C:\\outside"}`)
	dataFile(t, l.Dir, filepath.Join(a, "texture", "shader.ini"), "[KeyCycle]\nkey = alt k ; note\nback = o\nkey = alt k\n[Other]\nkey = hidden")
	dataFile(t, l.Dir, filepath.Join(a, "DISABLED old", "temp.ini"), "[KeyX]\nkey = ignored")
	dataFile(t, l.Dir, filepath.Join(b, "mesh.buf"), "bin")
	dataFile(t, l.Dir, "Playable Characters/Unassigned/A/a.ini", "[v]")
	dataFile(t, l.Dir, "Playable Characters/No mods/category.json", "{}")
	dataFile(t, l.Dir, "Flat/texture/foo.txt", "plain")
	s := readLibrary(t, l)
	if len(s.List) != 4 || len(s.Index.Groups) != 3 || len(s.Conflicts) > 0 {
		t.Fatal(s.List, s.Index)
	}
	if d := s.Details[a]; d == nil || d.Author != "Author" || d.Notes != "local" || len(d.Tags) != 1 {
		t.Fatal(d)
	}
	if err := os.Chtimes(filepath.Join(l.Dir, a), s.List[0].ModTime, s.List[0].ModTime.Add(1000000000)); err != nil {
		t.Fatal(err)
	}
	if after := readLibrary(t, l); after.Index.Revision != s.Index.Revision {
		t.Fatal("timestamp invalidated the library")
	}
	r, err := l.Inspect(s.Index.Revision, a)
	if err != nil || r.INI != 1 || !slices.Equal(r.Bindings, []string{"alt k", "o"}) {
		t.Fatal(r, err)
	}
	for _, p := range []string{g, "Playable Characters", filepath.Join(a, "texture"), "..", meta, "../state"} {
		if _, err = l.Apply(Edit{Action: "disable", Revision: s.Index.Revision, Paths: []string{p}}); err == nil {
			t.Fatal("accepted", p)
		}
		if _, err = l.Inspect(s.Index.Revision, p); err == nil {
			t.Fatal("inspected", p)
		}
	}
	s = applyChange(t, l, Edit{Action: "edit", Paths: []string{a}, Tags: []string{"Blue", "Blue"}, Notes: "mine"})
	s = applyChange(t, l, Edit{Action: "favorite", Paths: []string{a}})
	s = applyChange(t, l, Edit{Action: "save", Name: "Original"})
	s = applyChange(t, l, Edit{Action: "solo", Paths: []string{b}})
	off := filepath.Join(g, "DISABLED A")
	if !s.Details[off].Favorite || s.Details[off].Notes != "mine" || len(s.Details[off].Tags) != 1 || s.Details[filepath.Join(g, "B")] == nil || !s.Index.Undo {
		t.Fatal(s.Index)
	}
	s = applyChange(t, l, Edit{Action: "undo"})
	if s.Details[a] == nil || s.Details[b] == nil || s.Index.Undo {
		t.Fatal("undo failed")
	}
	s = applyChange(t, l, Edit{Action: "disable", Paths: []string{a, "Flat"}})
	if s.Details["DISABLEDFlat"] == nil || s.Details[off] == nil {
		t.Fatal(s.List)
	}
	s = applyChange(t, l, Edit{Action: "restore", Name: "Original"})
	if s.Details["Flat"] == nil || s.Details[a] == nil {
		t.Fatal("restore failed")
	}
	s = applyChange(t, l, Edit{Action: "move", Paths: []string{b}, Group: filepath.Join("Playable Characters", "Unassigned")})
	if !s.Index.Presets[0].Compatible || s.Details[b] != nil || s.Index.Undo {
		t.Fatal("move invalidated preset")
	}
	if v, err := os.ReadFile(meta); err != nil || string(v) != `{"tags":["Outfit"],"notes":"local","author":"Author","full_path":"C:\\outside"}` {
		t.Fatal("changed third party metadata", err)
	}
}
func TestFlatSectionNamesAndSpaceAfterPrefix(t *testing.T) {
	l := fixtureLibrary(t)
	dataFile(t, l.Dir, "UI/ui.ini", "[Constants]")
	dataFile(t, l.Dir, "UI/Textures/a.txt", "data")
	dataFile(t, l.Dir, "Weapons/.zmm-meta.json", "{}")
	dataFile(t, l.Dir, "DISABLED Alt/style.ini", "[Constants]")
	s := readLibrary(t, l)
	if len(s.List) != 3 || len(s.Index.Groups) != 0 || s.Details["UI"] == nil || s.Details["Weapons"] == nil {
		t.Fatalf("standalone mods misidentified: %+v", s.List)
	}
	s = applyChange(t, l, Edit{Action: "enable", Paths: []string{"DISABLED Alt"}})
	if s.Details["Alt"] == nil || s.Details["DISABLED Alt"] != nil {
		t.Fatalf("space after prefix is not part of the name: %+v", s.List)
	}
}

func TestBatchRejectsDriftAndRollsBack(t *testing.T) {
	l := fixtureLibrary(t)
	dataFile(t, l.Dir, "First/data.txt", "old")
	dataFile(t, l.Dir, "Second/data.txt", "old")
	s := applyChange(t, l, Edit{Action: "save", Name: "One"})
	dataFile(t, l.Dir, "Third/m.ini", "[m]")
	if _, err := l.Apply(Edit{Revision: s.Index.Revision, Action: "disable", Paths: []string{"First"}}); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	s = readLibrary(t, l)
	if s.Index.Presets[0].Compatible {
		t.Fatal("stale preset")
	}
	if _, err := l.Apply(Edit{Revision: s.Index.Revision, Action: "restore", Name: "One"}); err == nil {
		t.Fatal("restored a stale set")
	}
	if _, err := l.Apply(Edit{Revision: s.Index.Revision, Action: "disable", Paths: []string{"First", "First"}}); err == nil {
		t.Fatal("duplicate")
	}
	dataFile(t, l.Dir, "DISABLEDSecond", "reserved file")
	s = readLibrary(t, l)
	if _, err := l.Apply(Edit{Revision: s.Index.Revision, Action: "disable", Paths: []string{"First", "Second"}}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	// Fail on the final state write, after two successful directory renames.
	bad := l
	bad.StateDir = filepath.Join(t.TempDir(), "missing")
	if err := bad.commit([]rename{{"First", "DISABLEDFirst"}, {"Third", "DISABLEDThird"}}, s.state); err == nil {
		t.Fatal("expected write failure")
	}
	for _, n := range []string{"First", "Second", "Third"} {
		if _, err := os.Stat(filepath.Join(l.Dir, n)); err != nil {
			t.Fatal("lost folder", n)
		}
	}
}
func TestLocalImportSafety(t *testing.T) {
	l := fixtureLibrary(t)
	dataFile(t, l.Dir, "Playable Characters/Unassigned/category.json", "{}")
	g := filepath.Join("Playable Characters", "Unassigned")
	src := filepath.Join(t.TempDir(), "Local")
	dataFile(t, src, "a/mesh.ini", "[KeyTest]")
	s := applyChange(t, l, Edit{Action: "import", Source: src, Group: g})
	if len(s.List) != 1 || s.List[0].Enabled || s.List[0].Name != "Local" {
		t.Fatal(s.List)
	}
	if _, err := l.Apply(Edit{Revision: s.Index.Revision, Action: "import", Source: src, Group: g}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	makeZip := func(n string, paths ...string) string {
		p := filepath.Join(t.TempDir(), n+".zip")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		for _, name := range paths {
			e, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = e.Write([]byte("contents")); err != nil {
				t.Fatal(err)
			}
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, bad := range []string{"../outside.ini", "a/../../b.ini", "/root.ini", "c:/tmp.ini", "c:\\tmp.ini", "A/game.exe", "a/evil.dll", "a/evil.cmd", "a/evil.ps1", "test.ini:stream", "a/d3dx.ini", "a/M.ini"} {
		p := makeZip("reject", "a/m.ini", bad)
		if _, err := l.Apply(Edit{Action: "import", Source: p, Revision: s.Index.Revision, Group: g}); err == nil {
			t.Fatal("allowed", bad)
		}
		if got := readLibrary(t, l); len(got.List) != 1 || got.Index.Skipped != 0 {
			t.Fatal("left staging files", bad)
		}
	}
	s = applyChange(t, l, Edit{Action: "import", Source: makeZip("Zip", "outfit/mesh.ini", "outfit/mesh.dds"), Group: g})
	if len(s.List) != 2 || s.List[1].Enabled {
		t.Fatal(s.List)
	}
}
func TestLibraryDoesNotFollowNestedLinks(t *testing.T) {
	l := fixtureLibrary(t)
	dataFile(t, l.Dir, "One/a.ini", "test")
	outside := t.TempDir()
	dataFile(t, outside, "outside.ini", "test")
	if err := os.Symlink(outside, filepath.Join(l.Dir, "Link")); err != nil {
		t.Skip("symlinks unavailable", err)
	}
	s := readLibrary(t, l)
	if len(s.List) != 1 || s.Index.Skipped != 1 {
		t.Fatalf("unexpected link handling %+v", s.Index)
	}
	if _, e := l.Apply(Edit{Action: "disable", Paths: []string{"Link"}, Revision: s.Index.Revision}); e == nil {
		t.Fatal("followed external directory")
	}
}
