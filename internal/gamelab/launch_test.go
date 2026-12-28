package gamelab

import (
	"net"
	"os"
	"path/filepath"
	"silver-wolf-launcher/internal/xxmi"
	"slices"
	"strings"
	"testing"
)

// Exercise the real launch path through the final handoff without executing
// a game or an importer. Only this test process listens on an ephemeral port.
func TestLaunchHandoff(t *testing.T) {
	for _, key := range []string{Genshin, ZZZ} {
		t.Run(key, func(t *testing.T) {
			l := sandboxGame(t, key, "local")
			l.ClientExe = "silver-wolf-standin-" + key + ".exe"
			putFile(t, filepath.Join(l.Client, l.ClientExe), "fixture")
			if err := saveJSON(filepath.Join(l.Data, "edition.json"), l.Channel); err != nil {
				t.Fatal(err)
			}
			profile := xxmi.ImporterProfile{GameFolder: l.Client, ImporterFolder: l.Importer}
			if key == Genshin {
				profile.Game = "GENSHIN_IMPACT"
				profile.Launch = "DIRECT"
				profile.ExtraEnabled = true
				profile.Extra = filepath.Join(l.Work, "patch", "astaps-patch.dll")
				putFile(t, profile.Extra, "fixture")
				putFile(t, filepath.Join(l.Client, "config.ini"), "game_version=7.2.0")
				fixtureJar(t, l, "7.2.0")
				putFile(t, filepath.Join(l.ServerPath, "config.json"), privateConfig)
				for _, sub := range []string{"resources/BinOutput", "resources/ExcelBinOutput", "data"} {
					putFile(t, filepath.Join(l.ServerPath, sub, "file"), "fixture")
				}
				putFile(t, filepath.Join(l.Root, "Tools", "Java", "21", "bin", "java.exe"), "fixture")
				putFile(t, l.mongoExe(), "fixture")
				putFile(t, filepath.Join(l.mongoData(), "WiredTiger"), "fixture")
			} else {
				profile.Game = "ZENLESS_ZONE_ZERO"
				profile.Launch = "CUSTOM"
				profile.Custom = filepath.Join(l.Client, l.Entry)
				putFile(t, profile.Custom, "fixture")
				putFile(t, filepath.Join(l.Client, "version_info"), "CNBetaWin3.5.1")
				putFile(t, l.binary("cecilia.exe"), "fixture")
				putFile(t, filepath.Join(l.ServerPath, "defaults", "cecilia.zon"), `.tag = "CNBetaWin3.5.1",`)
			}
			for _, f := range []string{"d3d11.dll", "d3dx.ini"} {
				putFile(t, filepath.Join(l.XXMI, l.Importer, f), "fixture")
			}
			xx := filepath.Join(l.XXMI, "Resources", "Bin", "XXMI Launcher.exe")
			putFile(t, xx, "fixture")
			writeProfile := func() {
				cfg := map[string]any{"Importers": map[string]any{l.Importer: map[string]any{"Importer": profile}}}
				if err := saveJSON(filepath.Join(l.XXMI, "XXMI Launcher Config.json"), cfg); err != nil {
					t.Fatal(err)
				}
			}
			writeProfile()
			listener, e := net.Listen("tcp4", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer listener.Close()
			l.Endpoints = []Endpoint{{Role: "test", Protocol: "TCP", Port: listener.Addr().(*net.TCPAddr).Port, Service: 0}}
			self, e := identify(os.Getpid())
			if e != nil {
				t.Fatal(e)
			}
			r := run{Host: self, Children: []identity{self}, Channel: l.Channel, Phase: "ready", Nonce: strings.Repeat("a", 32)}
			if e = saveJSON(filepath.Join(l.Data, "run.json"), r); e != nil {
				t.Fatal(e)
			}
			t.Setenv("HTTPS_PROXY", "http://proxy.example")
			t.Setenv("NO_PROXY", "example.test")
			cmd, e := l.prepareLaunch(t.Context(), true)
			if e != nil {
				t.Fatal(e)
			}
			if cmd.Path != xx || cmd.Dir != filepath.Dir(xx) || !slices.Equal(cmd.Args, []string{xx, "--nogui", "--xxmi", l.Importer}) {
				t.Fatalf("wrong importer %v", cmd.Args)
			}
			for _, item := range []string{"HTTPS_PROXY=http://proxy.example", "NO_PROXY=localhost,127.0.0.1,::1,example.test", "SILVER_WOLF_READY=" + l.Key + "-local"} {
				if !slices.Contains(cmd.Env, item) {
					t.Fatalf("missing %s", item)
				}
			}
			if key == ZZZ {
				plain, err := l.prepareLaunch(t.Context(), false)
				if err != nil || plain.Path != profile.Custom || len(plain.Args) != 1 {
					t.Fatal("incorrect direct launch", err)
				}
			} else if _, err := l.prepareLaunch(t.Context(), false); err == nil {
				t.Fatal("fell back to official game")
			}
			if d, err := l.ModDirectory(); err != nil || d != filepath.Join(l.XXMI, l.Importer, "Mods") {
				t.Fatal(d, err)
			}
			profile.GameFolder = l.Editions()[1].Client
			writeProfile()
			if _, e = l.prepareLaunch(t.Context(), true); e == nil {
				t.Fatal("allowed mismatched profile")
			}
			if _, e = l.ModDirectory(); e == nil {
				t.Fatal("wrong edition can change mods")
			}
			profile.GameFolder = l.Client
			writeProfile()
			if e = saveJSON(l.stopPath(r.Nonce), true); e != nil {
				t.Fatal(e)
			}
			if _, e = l.prepareLaunch(t.Context(), true); e == nil {
				t.Fatal("allowed handoff during shutdown")
			}
		})
	}
}
