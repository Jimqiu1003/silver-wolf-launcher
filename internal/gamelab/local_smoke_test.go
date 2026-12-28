package gamelab

import (
	"os"
	"path/filepath"
	"testing"
)

// Opt-in diagnostics for a configured GameLab. Do not start any processes,
// contact remote servers, expose account data or write to the installation.
func TestConfiguredOfflinePairs(t *testing.T) {
	if os.Getenv("SILVERWOLF_LAB_SMOKE") != "1" {
		t.Skip("requires a local GameLab")
	}
	for _, key := range []string{Genshin, ZZZ} {
		t.Run(key, func(t *testing.T) {
			l, err := Resolve(key)
			if err != nil {
				t.Fatal(err)
			}
			if err = l.CheckClient(l.Version()); err != nil {
				t.Fatal(err)
			}
			plan, err := l.plan()
			if err != nil {
				t.Fatal(err)
			}
			if err = l.verifyPlan(plan); err != nil {
				t.Fatal(err)
			}
			if _, err = l.modCommand(); err != nil {
				t.Fatal(err)
			}
			cfg, err := l.ImporterConfig()
			if err != nil || !sameFile(l.Client, cfg.GameFolder) {
				t.Fatal("wrong game directory")
			}
			files, err := os.ReadDir(cfg.ModsDir)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, file := range files {
				if file.IsDir() {
					n++
				}
			}
			t.Logf("client %s, server %s, %s %s, %d mod directories", l.Version(), l.serverVersion(), l.Importer, cfg.Version, n)
			if key == Genshin && isFile(filepath.Join(l.Work, "Ops", "ItemNames", "zh-cn", "Item.txt")) {
				names := l.itemLabels()
				if names[201] != "原石" || names[202] != "摩拉" {
					t.Fatal("unexpected local item names")
				}
				total := 0
				for _, name := range names {
					if name != "" {
						total++
					}
				}
				t.Logf("local Chinese labels %d", total)
			}
		})
	}
}
