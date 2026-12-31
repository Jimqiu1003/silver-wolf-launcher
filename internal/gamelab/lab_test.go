package gamelab

import (
	"context"
	"os"
	"path/filepath"
	"silver-wolf-launcher/internal/platform/win"
	"strings"
	"testing"
)

func TestWuWaEditionMatchesWWMIWithoutPretendingClientIsPresent(t *testing.T) {
	s, err := Lookup(WuWa)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cn := layout(s, root, root, root)
	all := cn.Editions()
	if len(all) != 2 || all[1].Channel != "global" || cn.ServerPath != all[1].ServerPath || cn.Data != all[1].Data {
		t.Fatalf("unexpected 4.0 editions: %+v", all)
	}
	global := all[1]
	mods := filepath.Join(root, "WWMI", "Mods")
	if err := os.MkdirAll(mods, 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"d3d11.dll", "d3dx.ini"} {
		if err := os.WriteFile(filepath.Join(root, "WWMI", file), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := map[string]any{"Importers": map[string]any{
		"WWMI": map[string]any{"Importer": map[string]string{"importer_folder": "WWMI", "game_folder": global.Client}},
	}}
	if err := saveJSON(filepath.Join(root, "XXMI Launcher Config.json"), config); err != nil {
		t.Fatal(err)
	}
	selected, err := cn.selected()
	if err != nil || selected.Client != global.Client {
		t.Fatalf("WWMI did not select Global: %v %v", selected, err)
	}
	if p, err := selected.ModDirectory(); err != nil || p != mods {
		t.Fatalf("offline mods: %s %v", p, err)
	}
	if selected.CheckClient(selected.Version()) == nil {
		t.Fatal("unavailable client marked ready")
	}
	if _, err := selected.modCommand(); err == nil {
		t.Fatal("offline path accepted for launch")
	}
	if err := cn.pinEdition(); err != nil {
		t.Fatal(err)
	}
	if selected, err = cn.selected(); err != nil || selected.Client != cn.Client {
		t.Fatal("explicit selection lost", err)
	}
	if _, err = selected.ModDirectory(); err == nil {
		t.Fatal("accepted WWMI for a different client")
	}
	if _, err = global.ModDirectory(); err == nil {
		t.Fatal("stale selection used after a switch")
	}
}

func TestWuWaActiveHostTakesPrecedenceBeforeEditionIsPinned(t *testing.T) {
	s, err := Lookup(WuWa)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cn := layout(s, root, root, root)
	self, err := identify(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"global", "live", ""} {
		r := run{Host: self, Channel: channel, Phase: "ready", Nonce: strings.Repeat("c", 32)}
		if err := saveJSON(filepath.Join(cn.Data, "run.json"), r); err != nil {
			t.Fatal(err)
		}
		expected := channel
		if expected == "" {
			expected = "live"
		}
		for _, from := range cn.Editions() {
			got, err := from.selected()
			if err != nil || got.Channel != expected {
				t.Fatalf("active %q selected %q: %v", channel, got.Channel, err)
			}
		}
	}
}

func TestRejectInvalidLaunchWaitBeforeSideEffects(t *testing.T) {
	for _, seconds := range []int{-1, 0, 9, 181, 86400} {
		if _, err := (Layout{}).Launch(context.Background(), true, seconds); err == nil || !strings.Contains(err.Error(), "等待") {
			t.Fatalf("wait %d: %v", seconds, err)
		}
	}
}

func TestOnlyLocalOwner(t *testing.T) {
	ep := []Endpoint{{"game", "UDP", 13100, 0}}
	for _, rows := range [][]win.Listener{nil, {{PID: 19, Local: true}}, {{PID: 18}}, {{PID: 18, Local: true}, {PID: 18, Local: true}}, {{PID: 18, Local: true}}} {
		_, ok, e := inspectPorts(ep, []identity{{PID: 18}}, win.Listeners{UDP: map[int][]win.Listener{13100: rows}})
		want := len(rows) == 1 && rows[0].Local && rows[0].PID == 18
		if ok != want || (e != nil) != (len(rows) > 0 && !want) {
			t.Fatal(rows, ok, e)
		}
	}
}
func TestProxyPreserved(t *testing.T) {
	got := localEnv([]string{"HTTPS_PROXY=http://proxy", "no_proxy=example.org"})
	if strings.Join(got, ";") != "HTTPS_PROXY=http://proxy;NO_PROXY=localhost,127.0.0.1,::1,example.org" {
		t.Fatal(got)
	}
}
func TestLab(t *testing.T) {
	if _, e := Lookup("../hsr"); e == nil {
		t.Fatal("unknown game")
	}
	s, _ := Lookup(WuWa)
	root := t.TempDir()
	l := layout(s, root, root, root)
	put := func(path, data string) {
		t.Helper()
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	put(filepath.Join(l.Client, l.ClientExe), "client")
	path := filepath.Join(l.Client, "launcherDownloadConfig", "common.json")
	put(path, `{"version":"3.8.0","packName":"common"}`)
	if l.Version() != "" {
		t.Fatal("wrong version")
	}
	put(path, `{"version":"4.0.0","packName":"common"}`)
	if l.Version() != "4.0.0" || l.CheckClient(l.Version()) == nil {
		t.Fatal("missing private entry")
	}
	put(filepath.Join(l.Client, l.Entry), "entry")
	if err := l.CheckClient(l.Version()); err == nil || !strings.Contains(err.Error(), "helios.dll") {
		t.Fatal("missing companion file", err)
	}
	put(filepath.Join(l.Client, "Client/Binaries/Win64/helios.dll"), "fixture")
	if err := l.CheckClient(l.Version()); err != nil {
		t.Fatal("valid client rejected", err)
	}
	if _, err := l.modCommand(); err == nil {
		t.Fatal("missing WWMI")
	}
	for _, file := range []string{"d3d11.dll", "d3dx.ini"} {
		put(filepath.Join(root, "WWMI", file), "fixture")
	}
	for folder, reason := range map[string]string{"": "尚未指定游戏目录", "elsewhere": "绑定了其他游戏目录"} {
		put(filepath.Join(root, "XXMI Launcher Config.json"), `{"Importers":{"WWMI":{"Importer":{"importer_folder":"WWMI","game_folder":"`+folder+`"}}}}`)
		if _, err := l.modCommand(); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("folder %q: %v", folder, err)
		}
	}
	put(filepath.Join(l.ServerPath, "state/account/link/sample"), ".{ .player_id = 123 }")
	put(filepath.Join(l.ServerPath, "state/player/123/basic_info"), ".{ .level = 33 }")
	put(filepath.Join(l.ServerPath, "state/player/123/inventory_info"), ".{ .normal_items = .{ .{ .id = 1, .count = 2 }, .{ .id = 9 } }, .extra = .{ .id = 3 } }")
	players, e := l.Players()
	if e != nil || len(players) != 1 || players[0].Level != "33" || len(players[0].Items) != 2 || players[0].Items[1].Count != "1" {
		t.Fatal(players, e)
	}
	b, e := l.openLog()
	if e != nil {
		t.Fatal(e)
	}
	w := lineWriter{book: b, name: "test"}
	w.Write([]byte("pass"))
	w.Write([]byte("word=private\nnormal\n"))
	b.close()
	logs, e := l.Logs(10)
	if e != nil || strings.Contains(logs, "private") || !strings.Contains(logs, "normal") {
		t.Fatal(logs, e)
	}
}

func TestWuWaQualityAndEntry(t *testing.T) {
	const entry = "D:/Game Lab/helios_launcher.exe"
	for _, tc := range []struct {
		cmd   string
		valid bool
	}{
		{entry, true}, {entry + " -krqlv=hd", true}, {"\"" + entry + "\" -krqlv=uhd", true},
		{`"` + entry + `"`, true}, {`"` + strings.ToUpper(entry) + `" -krqlv=hd`, true},
		{"", false}, {`"` + entry + ` -krqlv=uhd`, false}, {`"` + entry + `"other.exe`, false},
		{`"D:/Other/helios_launcher.exe" -krqlv=hd`, false}, {entry + " -krqlv=hd -extra", false},
		{entry + ".exe", false}, {entry + " -krqlv=hd & other", false}, {entry + " -other", false},
	} {
		if wuwaEntryMatches(tc.cmd, entry) != tc.valid {
			t.Errorf("unexpected WWMI validation for %q", tc.cmd)
		}
	}
	var l Layout
	l.Channel = "global"
	if l.wuwaQuality() != "-krqlv=hd" {
		t.Error("global HD")
	}
	l.Channel = "live"
	if l.wuwaQuality() != "-krqlv=uhd" {
		t.Error("live UHD")
	}
}
