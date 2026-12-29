package gamelab

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWuWaManagerStateAndSharedInstallationAreIndependent(t *testing.T) {
	l := sandboxGame(t, WuWa, "global")
	if l.installing() {
		t.Fatal("legacy installs need no manager")
	}
	path := filepath.Join(l.Client, ".ww_manager", "state.json")
	for _, bad := range []string{"partial", "{}", "{\"incomplete\":[\"common\",\"hd\"]}"} {
		putFile(t, path, bad)
		if !l.installing() || l.CheckClient("4.0.11") == nil {
			t.Fatalf("unverified client accepted: %q", bad)
		}
	}
	other := filepath.Join(l.Work, "Client")
	putFile(t, filepath.Join(other, l.ClientExe), "shared")
	putFile(t, filepath.Join(other, "launcherDownloadConfig", "common.json"), "{\"packName\":\"common\",\"version\":\"4.0.0\"}")
	putFile(t, filepath.Join(other, "Client", "Saved", "Resources", "base", "ResManifest", "ManifestResource_4.0.11.txt"), "sample")
	before := l.Client
	incomplete, reference := l.ClientAvailability()
	if !incomplete || reference != "4.0.11" || l.Client != before || l.Version() != "" {
		t.Fatal("shared installation must remain informational")
	}
	if l.CheckClient(reference) == nil {
		t.Fatal("reference bypassed launch checks")
	}
	if installs, err := l.Installation(t.Context()); err != nil || len(installs) > 0 {
		t.Fatal("shared client listed as launchable")
	}
	for _, ed := range l.Editions() {
		if ed.Client == other {
			t.Fatal("shared installation became selectable")
		}
	}
	if _, err := os.Stat(filepath.Join(l.Data, "edition.json")); !os.IsNotExist(err) {
		t.Fatal("inspection wrote a selection")
	}
	putFile(t, path, "{\"incomplete\":[]}")
	if l.installing() {
		t.Fatal("valid manager state should clear the marker")
	}
	if err := l.CheckClient(""); err == nil || !strings.Contains(err.Error(), "缺少") {
		t.Fatal("still require the actual private program")
	}
}

func TestWuWaServiceTargetIsNotInferredFromClient(t *testing.T) {
	l := sandboxGame(t, WuWa, "live")
	path := filepath.Join(l.ServerPath, "README.md")
	if l.serverVersion() != "" {
		t.Fatal("unknown target")
	}
	for _, line := range []string{"4.0 BETA", "3.8 LIVE", "4.0.1 LIVE", "4.0 LIVELESS"} {
		putFile(t, path, "Server Emulator for Wuthering Waves targeting "+line)
		if l.serverVersion() != "" {
			t.Fatalf("accepted %q", line)
		}
	}
	putFile(t, path, "# zizzy\r\nServer Emulator for Wuthering Waves targeting 4.0 LIVE (3.8 LIVE in lts)\r\n")
	if l.serverVersion() != "4.0 LIVE" {
		t.Fatal(l.serverVersion())
	}
}
