package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/mods"
)

func TestImporterInfoReturnsOnlyDisplayFields(t *testing.T) {
	useTempStore(t)
	data := t.TempDir()
	t.Setenv("AppData", data)
	client := filepath.Join(data, "Star Rail Game")
	root := filepath.Join(data, "XXMI", "SRMI")
	for _, dir := range []string{client, filepath.Join(root, "Mods")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(client, "StarRail.exe"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{GamePath: client, SRMIDir: root, HTTPPort: 21000, GamePort: 23301}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	imp := map[string]any{"game": "HONKAI_STAR_RAIL", "game_folder": client, "importer_folder": "SRMI", "game_launch": "CUSTOM", "process_timeout": 30,
		"custom_launch": "private-data", "run_pre_launch_enabled": true, "run_pre_launch": "private-data",
		"extra_libraries": "private-data", "launch_options": "private-data"}
	migoto := map[string]any{"input": false, "input_disable_mode": "MODS", "log_level": "private-data", "unrecognised": "private-data"}
	entry := map[string]any{"Importers": map[string]any{"SRMI": map[string]any{"Importer": imp, "Migoto": migoto}}, "token": "private-data"}
	path := filepath.Join(filepath.Dir(root), "XXMI Launcher Config.json")
	save := func() {
		b, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	l := &Launcher{}
	v, err := l.ImporterInfo("hsr")
	if err != nil || !v.Matched || !v.CanManage || v.Issue != "" || !v.Pre || v.Post || v.Timeout != 30 || v.Launch != "CUSTOM" || v.Root != root {
		t.Fatalf("incorrect importer status: %+v %v", v, err)
	}
	b, err := json.Marshal(v)
	if v.Display == nil || v.Display.Input == nil || *v.Display.Input || v.Display.Mute != nil || v.Display.InputMode != "MODS" || v.Display.LogLevel != "" {
		t.Fatal("expected false, absent and unknown display options to remain distinct")
	}
	if err != nil || strings.Contains(string(b), "private-data") {
		t.Fatal("exposed private configuration")
	}
	imp["game_folder"] = filepath.Join(data, "another-client")
	migoto["input"] = "unsupported"
	save()
	v, err = l.ImporterInfo("hsr")
	if err != nil || v.Matched || v.Issue == "" || v.Display != nil {
		t.Fatal("client mismatch not reported", err)
	}
}

func TestModLibraryBindings(t *testing.T) {
	useTempStore(t)
	data := t.TempDir()
	t.Setenv("AppData", data)
	dir := filepath.Join(data, "SRMI")
	writeAppConfig(t, data, dir)
	if e := os.MkdirAll(filepath.Join(dir, "Mods", "Local"), 0700); e != nil {
		t.Fatal(e)
	}
	l := &Launcher{}
	v := l.Mods()
	if !v.IsUsable() || v.Value.Library == nil || len(v.Value.Items) != 1 {
		t.Fatal(v.Message)
	}
	edit := mods.Edit{Revision: v.Value.Library.Revision, Action: "disable", Paths: []string{"Local"}}
	if _, e := l.EditMods("hsr", edit); e != nil {
		t.Fatal(e)
	}
	if _, e := l.EditMods("hsr", edit); e == nil {
		t.Fatal("stale revision accepted")
	}
	v = l.Mods()
	if !v.IsUsable() || len(v.Value.Items) != 1 || v.Value.Items[0].Enabled || !v.Value.Library.Undo {
		t.Fatal(v)
	}
	if _, e := l.InspectMod("unknown", v.Value.Library.Revision, "Local"); e == nil {
		t.Fatal("unknown adapter accepted")
	}
}

// Read-only opt-in. Test the Wails bindings against the actual importer paths.
// Do not export filenames, metadata, paths or images to test logs.
func TestConfiguredModLibrary(t *testing.T) {
	if os.Getenv("SILVERWOLF_LAB_SMOKE") != "1" {
		t.Skip("requires configured XXMI")
	}
	l := &Launcher{}
	for _, id := range []string{"zzz", "genshin", "hsr", "wuwa"} {
		info, err := l.ImporterInfo(id)
		if err != nil {
			t.Fatal(id, err)
		}
		v := l.libraryView(id)
		if !v.IsUsable() {
			if id == "zzz" || id == "genshin" {
				t.Error(id, v.Message)
			} else {
				t.Log(id, "unavailable")
			}
			continue
		}
		lib := v.Value.Library
		if !info.CanManage {
			t.Errorf("%s: settings and library disagree", id)
		}
		t.Logf("%s: %s, client path accessible and matched=%t, issue=%t, launch=%s", id, info.Name, info.Matched, info.Issue != "", info.Launch)
		if lib == nil {
			t.Fatal("missing index")
		}
		enabled, tagged, icons, groups := 0, 0, 0, 0
		for _, m := range v.Value.Items {
			if m.Enabled {
				enabled++
			}
			if len(m.Detail.Tags) > 0 {
				tagged++
			}
		}
		for _, g := range lib.Groups {
			if g.Icon != "" {
				icons++
			}
			groups++
		}
		t.Logf("%s: %d mods, %d active, %d tagged, %d groups, %d local icons, %d skipped", id, len(v.Value.Items), enabled, tagged, groups, icons, lib.Skipped)
		if len(v.Value.Items) > 0 {
			d, e := l.InspectMod(id, lib.Revision, v.Value.Items[0].RelPath)
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("inspection: %d files, %d configs, %d bindings", d.Files, d.INI, len(d.Bindings))
		}
	}
}
