package version

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The desktop, CLI and installer already read Version. npm has three
// independent copies that can drift when integrating an older worktree.
func TestFrontendVersionsMatchLauncher(t *testing.T) {
	for _, name := range []string{"package.json", "package-lock.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "frontend", name))
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			Version  string
			Packages map[string]struct{ Version string }
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatal(err)
		}
		if manifest.Version != Version {
			t.Errorf("%s version %q, want %q", name, manifest.Version, Version)
		}
		if name == "package-lock.json" && manifest.Packages[""].Version != Version {
			t.Errorf("%s root package version %q, want %q", name, manifest.Packages[""].Version, Version)
		}
	}
}
