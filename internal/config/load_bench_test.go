package config

import (
	"path/filepath"
	"testing"
)

// Same complete, saved configuration across disks. Missing settings still
// need discovery. An explicitly empty setting must stay empty.
func BenchmarkSavedConfig(b *testing.B) {
	path := filepath.Join(b.TempDir(), "silverwolf.json")
	if err := saveTo(path, Config{HTTPPort: DefaultHTTPPort, GamePort: DefaultGamePort}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := loadFrom(path); err != nil {
			b.Fatal(err)
		}
	}
}
