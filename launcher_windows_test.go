package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistryAllowsOnlyKnownActions(t *testing.T) {
	l := &Launcher{}
	root := t.TempDir()
	for _, tc := range []struct{ game, action, name string }{
		{"asta", "backup", "backup.ps1"},
		{"hsr", "stop", "Stop-SandboxGracefully.ps1"},
	} {
		_, script, _, err := l.scriptFor(root, tc.game, tc.action)
		if err != nil || script != tc.name {
			t.Fatalf("registry returned %q, %v; want %s", script, err, tc.name)
		}
	}
	for _, values := range [][2]string{{"asta", "restore"}, {"asta", "../other.ps1"}, {"other", "start"}} {
		if _, _, _, err := l.scriptFor(root, values[0], values[1]); err == nil {
			t.Fatalf("unexpectedly accepted %q", values)
		}
	}
}

func TestSaveSettingsReplacesPreviousValue(t *testing.T) {
	l := &Launcher{configFile: filepath.Join(t.TempDir(), "config", "settings.json")}
	for _, root := range []string{t.TempDir(), t.TempDir()} {
		if err := l.SaveSettings(root, ""); err != nil {
			t.Fatal(err)
		}
		got, err := l.LoadSettings()
		if err != nil || got.Root != root {
			t.Fatalf("settings = %+v, %v; want %s", got, err, root)
		}
	}
	if err := l.SaveSettings("relative", ""); err == nil {
		t.Fatal("relative path was accepted")
	}
}

func TestHealthAndLogPrivacy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/offline" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	if !healthOK(server.Client(), server.URL) || healthOK(server.Client(), server.URL+"/offline") {
		t.Fatal("health check must classify responses by status")
	}
	line := "2026-11-19T00:00:00Z <ERROR:server> secret-marker"
	safe := logSummary(line)
	if safe == "" || strings.Contains(safe, "secret-marker") {
		t.Fatal("expected a timestamp and generic error only")
	}
}

func TestRunWithIsolatedOperationsScript(t *testing.T) {
	root := t.TempDir()
	l := &Launcher{configFile: filepath.Join(t.TempDir(), "settings.json")}
	if err := l.SaveSettings(root, ""); err != nil {
		t.Fatal(err)
	}
	folder := railScripts(root)
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	script := `[IO.File]::WriteAllText((Join-Path $PSScriptRoot 'ran.txt'), 'ok')`
	if err := os.WriteFile(filepath.Join(folder, "Start-Sandbox.ps1"), []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Run("hsr", "start"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(folder, "ran.txt"))
	if err != nil || string(data) != "ok" {
		t.Fatalf("fixture not executed: %q, %v", data, err)
	}
	if _, err := l.Run("hsr", "stop"); err == nil {
		t.Fatal("missing script reported success")
	}
}
