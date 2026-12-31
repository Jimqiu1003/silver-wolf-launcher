package gamelab

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWuWaFirstUsePrefersCompleteIndependentClient(t *testing.T) {
	cn := sandboxGame(t, WuWa, "live")
	global := cn.Editions()[1]
	check := func(want Layout) {
		t.Helper()
		for _, from := range cn.Editions() {
			got, err := from.selected()
			if err != nil || got.Client != want.Client {
				t.Fatalf("from %s: got %q, want %q, err %v", from.Channel, got.Client, want.Client, err)
			}
		}
	}
	install := func(l Layout) {
		t.Helper()
		for _, file := range []string{l.ClientExe, l.Entry, "Client/Binaries/Win64/helios.dll"} {
			putFile(t, filepath.Join(l.Client, file), "fixture")
		}
		putFile(t, filepath.Join(l.Client, "launcherDownloadConfig", "common.json"), `{"version":"4.0.5","packName":"common"}`)
	}
	check(cn)
	install(global)
	check(global)
	install(cn)
	check(cn)
	putFile(t, filepath.Join(cn.Client, ".ww_manager", "state.json"), `{"incomplete":["common"]}`)
	check(global)
	if _, err := os.Stat(filepath.Join(cn.Data, "edition.json")); !os.IsNotExist(err) {
		t.Fatal("discovery must not pin an edition")
	}
	if err := cn.pinEdition(); err != nil {
		t.Fatal(err)
	}
	check(cn)
}

func TestWuWaRejectsMalformedVersionEvenWithEntry(t *testing.T) {
	l := sandboxGame(t, WuWa, "global")
	for _, file := range []string{l.ClientExe, l.Entry, "Client/Binaries/Win64/helios.dll"} {
		putFile(t, filepath.Join(l.Client, file), "fixture")
	}
	for _, v := range []string{"4.0", "4.0.", "4.0.5-beta", "4.0.1.2", "4.0.invalid", "4.1.0"} {
		if err := saveJSON(filepath.Join(l.Client, "launcherDownloadConfig", "common.json"), map[string]string{"version": v, "packName": "common"}); err != nil {
			t.Fatal(err)
		}
		if l.Version() != "" || l.CheckClient(v) == nil {
			t.Errorf("accepted %q", v)
		}
	}
}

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
