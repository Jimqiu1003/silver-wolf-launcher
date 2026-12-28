package app

import (
	"errors"
	"os"
	"path/filepath"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/mods"
	"testing"
)

func TestRestoreEnvironment(t *testing.T) {
	useTempStore(t)
	l := &Launcher{}
	dir := t.TempDir()
	root := filepath.Join(dir, "Mods")
	if err := os.MkdirAll(filepath.Join(root, "Example"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d3d11.dll", "d3dx.ini"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, _ := config.Load()
	cfg.EnableMods = true
	cfg.SRMIDir = dir
	if _, err := l.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	id, err := l.CreateProfile("A")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := captureEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mods.New(root).Disable("Example"); err != nil {
		t.Fatal(err)
	}
	cfg.HTTPPort++
	if _, err := l.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("activation failed")
	if !errors.Is(l.restoreEnvironment(raw, func() error { return fail }), fail) {
		t.Fatal("commit failure missing")
	}
	got, _ := config.Load()
	if got != cfg {
		t.Fatal("settings rollback failed")
	}
	if _, err := os.Stat(filepath.Join(root, "DISABLEDExample")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ActivateProfile(id); err != nil {
		t.Fatal(err)
	}
	got, _ = config.Load()
	if got.HTTPPort != 21000 {
		t.Fatal(got.HTTPPort)
	}
	if _, err := os.Stat(filepath.Join(root, "Example")); err != nil {
		t.Fatal(err)
	}
	if view := l.Profiles().Value.Active.Value.Snapshot; view == nil || view.Changed || len(view.Enabled) != 1 {
		t.Fatal(view)
	}
	if err := os.Mkdir(filepath.Join(root, "Added"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ActivateProfile(id); err == nil {
		t.Fatal("changed list accepted")
	}
	if err := l.restoreEnvironment("{}", func() error { return nil }); err == nil {
		t.Fatal("empty legacy snapshot")
	}
}

func TestSetupAndReviews(t *testing.T) {
	useTempStore(t)
	l := &Launcher{}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Config.json"), []byte("{\"HttpServer\":{\"Port\":12345},\"GameServer\":{\"Port\":23456}}"), 0600); err != nil {
		t.Fatal(err)
	}
	c := l.DiscoverSettings("", dir)
	if c.HTTPPort != 12345 || c.GamePort != 23456 {
		t.Fatal(c.HTTPPort, c.GamePort)
	}
	if current, _ := config.Load(); current.HTTPPort != 21000 {
		t.Fatal("discovery persisted")
	}
	base, _ := config.Dir()
	logs := filepath.Join(base, "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"session-20261212-231208.log": "23:12:41 连接检查 [delayed] details", "session-20261212-231354.log": "23:14:10 连接检查 [gateway] details\n23:14:25 连接检查 [confirmed] details"} {
		if err := os.WriteFile(filepath.Join(logs, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	reviews, err := l.SessionReviews()
	if err != nil || len(reviews) != 2 || reviews[0].Time != "2026-12-12 23:13:54" || reviews[0].Stage != "confirmed" || reviews[1].Stage != "delayed" {
		t.Fatal(reviews, err)
	}
}
