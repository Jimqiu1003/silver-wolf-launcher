package gamelab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/update"
	"silver-wolf-launcher/internal/xxmi"
)

func sandboxGame(t *testing.T, key, channel string) Layout {
	t.Helper()
	root := t.TempDir()
	for _, s := range catalog {
		if s.Key == key && s.Channel == channel {
			return layout(s, root, filepath.Join(root, "XXMI"), root)
		}
	}
	t.Fatal("no edition")
	return Layout{}
}
func putFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func fixtureJar(t *testing.T, l Layout, ver string) release {
	t.Helper()
	putFile(t, l.jar(ver), "server")
	sum := sha256.Sum256([]byte("server"))
	r := release{Version: ver, SHA256: hex.EncodeToString(sum[:])}
	if err := saveJSON(l.releasePath(), r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPreferMatchingOfflinePairAndPinSelection(t *testing.T) {
	for _, key := range []string{Genshin, ZZZ} {
		t.Run(key, func(t *testing.T) {
			live := sandboxGame(t, key, "live")
			local := live.Editions()[1]
			for _, l := range []Layout{live, local} {
				putFile(t, filepath.Join(l.Client, l.ClientExe), "client")
				if key == Genshin {
					putFile(t, filepath.Join(l.Client, "config.ini"), "[General]\r\ngame_version="+l.Line+".0\r\n")
					fixtureJar(t, l, l.Line+".12")
				} else {
					tag := "CNPRODWin3.4.0"
					if l.Channel == "local" {
						tag = "CNBetaWin3.5.1"
					}
					putFile(t, filepath.Join(l.Client, "version_info"), tag+"\r\n")
					putFile(t, l.binary("cecilia.exe"), "server")
					putFile(t, filepath.Join(l.ServerPath, "defaults", "cecilia.zon"), `.tag = "`+tag+`",`)
				}
			}
			marker := filepath.Join(live.Client, ".silverwolf-install")
			putFile(t, marker, "partial")
			got, err := live.selected()
			if err != nil || got.Channel != "local" || got.CheckClient(got.Version()) != nil {
				t.Fatal(got, err)
			}
			if setups, err := live.Installation(t.Context()); err != nil || len(setups) != 0 {
				t.Fatal("incomplete client listed")
			}
			if live.Version() != "" || live.CheckClient(live.Line+".0") == nil {
				t.Fatal("partial client accepted")
			}
			if local.logPath() == live.logPath() || local.ServerPath == live.ServerPath {
				t.Fatal("cross edition state")
			}
			if err = got.pinEdition(); err != nil {
				t.Fatal(err)
			}
			if err = os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			if chosen, e := live.selected(); e != nil || chosen.Channel != "local" {
				t.Fatal("changed edition on discovery")
			}
			if _, err = live.Action(t.Context(), "start"); err == nil || !strings.Contains(err.Error(), "切换") {
				t.Fatal("stale action", err)
			}
			if _, err = got.Action(t.Context(), "update"); err == nil || !strings.Contains(err.Error(), "保留") {
				t.Fatal("legacy edition accepts update", err)
			}
			if _, err = got.Action(t.Context(), "select-../live"); err == nil {
				t.Fatal("unknown selector")
			}
			if e := saveJSON(filepath.Join(live.Data, "edition.json"), "other"); e != nil {
				t.Fatal(e)
			}
			if _, e := live.selected(); e == nil {
				t.Fatal("unknown edition accepted")
			}
		})
	}
}

func TestCeciliaBindAndEdition(t *testing.T) {
	l := sandboxGame(t, ZZZ, "local")
	putFile(t, l.binary("cecilia.exe"), "server")
	cfg := filepath.Join(l.ServerPath, "defaults", "cecilia.zon")
	putFile(t, cfg, `.tag = "CNPRODWin3.4.0",`)
	if _, e := l.plan(); e == nil {
		t.Fatal("mismatched config")
	}
	putFile(t, cfg, `.tag = "CNBetaWin3.5.1",`)
	p, e := l.plan()
	if e != nil || len(p) != 1 {
		t.Fatal(p, e)
	}
	for _, a := range []string{"serve", "--storage-path=cecilia-storage", "--http-listen-address=127.0.0.1:12401", "--gate-listen-address=127.0.0.1:20501", "--public-url-prefix=http://127.0.0.1:12401"} {
		if !slices.Contains(p[0].args, a) {
			t.Fatal(a)
		}
	}
	putFile(t, filepath.Join(l.Client, "version_info"), "CNPRODWin3.5.1")
	putFile(t, filepath.Join(l.Client, l.ClientExe), "game")
	if l.Version() != "" {
		t.Fatal("release client masquerading as beta")
	}
}

const privateConfig = `{
 "databaseInfo":{"server":{"connectionUri":"mongodb://127.0.0.1:27028","collection":"grasscutter"},"game":{"connectionUri":"mongodb://127.0.0.1:27028","collection":"grasscutter"}},
 "server":{"runMode":"HYBRID","http":{"bindAddress":"127.0.0.1","accessAddress":"127.0.0.1","bindPort":8088,"webConsole":{"enabled":false}},"game":{"bindAddress":"127.0.0.1","accessAddress":"127.0.0.1","bindPort":22101,"enableConsole":false}}
}`

func TestAstaOwnershipConfigAndIntegrity(t *testing.T) {
	if e := checkAstaConfig([]byte(privateConfig)); e != nil {
		t.Fatal(e)
	}
	for _, pair := range [][2]string{{"27028", "27017"}, {"grasscutter", "other"}, {"127.0.0.1", "0.0.0.0"}, {"false", "true"}, {"8088", "80"}, {"22101", "22102"}, {`"enabled"`, `"unused"`}, {`"HYBRID"`, `"GAME_ONLY"`}} {
		if checkAstaConfig([]byte(strings.Replace(privateConfig, pair[0], pair[1], 1))) == nil {
			t.Fatal("unsafe config", pair)
		}
	}
	l := sandboxGame(t, Genshin, "local")
	table := win.Listeners{TCP: map[int][]win.Listener{8088: {{PID: 101, Local: true}}, 27028: {{PID: 102, Local: true}}}, UDP: map[int][]win.Listener{22101: {{PID: 101, Local: true}}}}
	owners := []identity{{PID: 102}, {PID: 101}}
	if _, ok, e := inspectPorts(l.Endpoints, owners, table); !ok || e != nil {
		t.Fatal(e)
	}
	table.TCP[27028][0].PID = 101
	if _, ok, e := inspectPorts(l.Endpoints, owners, table); ok || e == nil {
		t.Fatal("wrong DB owner accepted")
	}
	fixtureJar(t, l, "7.3.215")
	if _, e := l.activeJar(); e == nil {
		t.Fatal("cross series JAR")
	}
	r := fixtureJar(t, l, "7.2.0")
	if !digestMatches(l.jar(r.Version), r.SHA256) {
		t.Fatal("bad fixture")
	}
	putFile(t, l.jar(r.Version), "tampered")
	if l.verifyPlan([]command{{}, {args: []string{"-jar", l.jar(r.Version)}}}) == nil {
		t.Fatal("tampering accepted")
	}
	if _, e := l.database(run{}); e == nil {
		t.Fatal("dialed without owned session")
	}
}

func TestCeciliaInventoryProjection(t *testing.T) {
	b := []byte(`.{ .role=.{.avatar = "Wise"}, .avatars=.{
 .{ .name="A", .level=60, .rank=5, .weapon=.{.name="W",.refine=2}, .equipment=.{.id=.{.name="D",.rarity=.s}} },
 }, .weapons_undressed=.{.{ .name="W",.refine=2 }}, .keymap=.{.name="ignore"} }`)
	p, e := ceciliaSummary("105", b)
	if e != nil || p.Name != "Wise" || p.Level != "" || len(p.Items) != 3 || p.Items[1].Count != "2" || p.Items[2].Kind != "驱动盘" {
		t.Fatal(p, e)
	}
	if _, err := ceciliaSummary("1", []byte("bad data")); err == nil {
		t.Fatal("unexpected format")
	}
}
func TestPrivatePresetIsBoundToOneClient(t *testing.T) {
	l := sandboxGame(t, ZZZ, "local")
	entry := filepath.Join(l.Client, l.Entry)
	putFile(t, entry, "local")
	profile := xxmi.ImporterProfile{Game: "ZENLESS_ZONE_ZERO", Launch: "CUSTOM", Custom: entry}
	check := func(p xxmi.ImporterProfile) error { return l.checkProfile(xxmi.Resolved{Profile: p}) }
	if err := check(profile); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{entry + " --foo", entry + " && calc.exe", filepath.Join(l.Work, l.Entry), ""} {
		p := profile
		p.Custom = bad
		if check(p) == nil {
			t.Fatal("unsafe custom path")
		}
	}
	profile.PreEnabled = true
	if check(profile) == nil {
		t.Fatal("unknown prelaunch hook")
	}
	if _, err := sandboxGame(t, Genshin, "local").plainCommand(); err == nil {
		t.Fatal("official fallback")
	}
}
func TestAstaPackageBoundary(t *testing.T) {
	l := sandboxGame(t, Genshin, "live")
	asset := update.Asset{Name: "grasscutter.jar", Size: 320, Digest: "sha256:" + strings.Repeat("a", 64), URL: "https://github.com/" + astaRepo + "/releases/download/7.3.99/grasscutter.jar"}
	parse := func(tag string, a update.Asset) error {
		_, err := l.astaPackage(update.Release{TagName: tag, Assets: []update.Asset{a}})
		return err
	}
	if err := parse("7.3.99", asset); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*update.Asset){func(a *update.Asset) { a.URL += "?unsafe" }, func(a *update.Asset) { a.Digest = "bad" }, func(a *update.Asset) { a.Size = 1 << 30 }, func(a *update.Asset) { a.Name = "other" }} {
		bad := asset
		mutate(&bad)
		if parse("7.3.99", bad) == nil {
			t.Fatal("bad asset accepted")
		}
	}
	if parse("7.4.0", asset) == nil {
		t.Fatal("cross series accepted")
	}
}
func TestEditionLogsAreFiltered(t *testing.T) {
	if s := serviceLine("MongoDB", []byte(`{"s":"I","msg":"Connection accepted","attr":{"secret":"private"}}`)); s != "" {
		t.Fatal(s)
	}
	if s := serviceLine("MongoDB", []byte(`{"s":"E","msg":"database failed","attr":{"user":"private"}}`)); s != "E database failed" {
		t.Fatal(s)
	}
	if s := serviceLine("AstaPS", []byte{0xd6, 0xd0, 0xce, 0xc4}); s != "中文" {
		t.Fatal(s)
	}
}
func TestLocalLabelsAreOptionalAndRefresh(t *testing.T) {
	l := sandboxGame(t, Genshin, "local")
	if len(l.itemLabels()) != 0 {
		t.Fatal("missing labels should not prevent reading IDs")
	}
	dir := filepath.Join(l.Work, "Ops", "ItemNames", "zh-cn")
	putFile(t, filepath.Join(dir, "Item.txt"), "\ufeff12:示例\r\n// comment\n13:[N/A] 999\n14:名称一\n")
	putFile(t, filepath.Join(dir, "Weapon.txt"), "14:名称二\n15:其他\n")
	names := l.itemLabels()
	if names[12] != "示例" || names[13] != "" || names[14] != "" || names[15] != "其他" {
		t.Fatal(names)
	}
	putFile(t, filepath.Join(dir, "Artifact.txt"), "\ufeff16:新增")
	if l.itemLabels()[16] != "新增" || names[16] != "" {
		t.Fatal("stale or mutable cache")
	}
}

func TestImportDoesNotOverwrite(t *testing.T) {
	l := sandboxGame(t, Genshin, "local")
	putFile(t, filepath.Join(l.Work, "mongodb-data", "WiredTiger"), "original")
	putFile(t, filepath.Join(l.Work, "mongodb-data", "mongod.lock"), "123")
	putFile(t, filepath.Join(l.mongoData(), "WiredTiger"), "owned")
	if e := saveJSON(filepath.Join(l.Data, "edition.json"), "local"); e != nil {
		t.Fatal(e)
	}
	if l.ImportSave() == nil {
		t.Fatal("replaced existing data")
	}
	for path, want := range map[string]string{l.mongoData(): "owned", filepath.Join(l.Work, "mongodb-data"): "original"} {
		if b, e := os.ReadFile(filepath.Join(path, "WiredTiger")); e != nil || string(b) != want {
			t.Fatal(path, e)
		}
	}
}
func TestPlayersNeverSerializedIntoStatus(t *testing.T) {
	b, e := json.Marshal(Status{})
	if e != nil || strings.Contains(string(b), "username") || strings.Contains(string(b), "password") {
		t.Fatal(e)
	}
	l := sandboxGame(t, Genshin, "live")
	if _, e = l.Action(context.Background(), "launch"); e == nil {
		t.Fatal("no entry")
	}
}
