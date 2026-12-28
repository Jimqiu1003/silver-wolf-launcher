package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/gamelab"
	"silver-wolf-launcher/internal/mods"
	"silver-wolf-launcher/internal/uiview"
)

// Resolve again for every operation. A revision from the previous game or
// another importer root is never valid for this library.
func (l *Launcher) modLibrary(id string) (mods.Library, error) {
	var lib mods.Library
	base, e := config.Dir()
	if e != nil {
		return lib, e
	}
	if id == hsradapter.GameID {
		lib.Dir, e = l.modsDir()
		if errors.Is(e, errNoSRMI) {
			// Discover for library management only. Never enable injection or
			// change the saved launcher settings based on a detected directory.
			if cfg, err := config.Load(); err == nil && cfg.GamePath != "" {
				if imp, err := starRailImporter(cfg); err == nil && imp.Profile.Game == "HONKAI_STAR_RAIL" && sameDirectory(cfg.GamePath, imp.GameFolder) {
					lib.Dir, e = imp.ModsDir, nil
				}
			}
		}
		if e != nil {
			return lib, errors.New(modsDirReason(e))
		}
		lib.Scope = id
	} else {
		g, err := labGame(id)
		if err != nil {
			return lib, err
		}
		lib.Dir, e = g.ModDirectory()
		if e != nil {
			return lib, e
		}
		lib.Scope = id + "-" + g.Channel
		lib.Hub = id == gamelab.ZZZ
	}
	actual, e := filepath.EvalSymlinks(lib.Dir)
	if e != nil {
		return lib, fmt.Errorf("请检查 XXMI 的 Mods 目录: %w", e)
	}
	lib.Dir = actual
	sum := sha256.Sum256([]byte(strings.ToLower(actual)))
	lib.StateDir = filepath.Join(base, "games", id, "mods", fmt.Sprintf("%s-%x", lib.Scope, sum[:8]))
	return lib, nil
}

func (l *Launcher) libraryView(id string) uiview.ModsView {
	lib, e := l.modLibrary(id)
	if e != nil {
		return uiview.ModsView{Field: uiview.NewUnavailable[uiview.ModsData](e.Error())}
	}
	return uiview.BuildModLibrary(lib)
}
func (l *Launcher) InspectMod(id, revision, path string) (mods.Inspection, error) {
	lib, e := l.modLibrary(id)
	if e != nil {
		return mods.Inspection{}, e
	}
	return lib.Inspect(revision, path)
}
func (l *Launcher) EditMods(id string, edit mods.Edit) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	lib, e := l.modLibrary(id)
	if e != nil {
		return "", e
	}
	msg, e := lib.Apply(edit)
	if e != nil {
		return "", e
	}
	if edit.Action == "enable" || edit.Action == "disable" {
		kind := OpKindModEnable
		if edit.Action == "disable" {
			kind = OpKindModDisable
		}
		if len(edit.Paths) == 1 {
			msg += " · " + strings.TrimSpace(mods.DisplayName(filepath.Base(edit.Paths[0])))
		}
		l.recordOperation(kind, id, msg)
	}
	return msg, nil
}
