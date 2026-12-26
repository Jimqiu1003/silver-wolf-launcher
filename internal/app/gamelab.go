package app

import (
	"context"
	"errors"
	"path/filepath"
	"silver-wolf-launcher/internal/adapters"
	"silver-wolf-launcher/internal/core"
	"silver-wolf-launcher/internal/gamelab"
	"silver-wolf-launcher/internal/mods"
	"silver-wolf-launcher/internal/uiview"
)

func labGame(id string) (gamelab.Layout, error) {
	reg, err := adapters.Default()
	if err != nil {
		return gamelab.Layout{}, err
	}
	if err = reg.RequireCapability(id, core.CapGameLab); err != nil {
		return gamelab.Layout{}, err
	}
	return gamelab.Resolve(id)
}
func (l *Launcher) LabStatus(id string) (gamelab.Status, error) {
	g, err := labGame(id)
	if err != nil {
		return gamelab.Status{}, err
	}
	return g.Status()
}
func (l *Launcher) LabAction(id, op string) (string, error) {
	g, err := labGame(id)
	if err != nil {
		return "", err
	}
	msg, err := g.Action(context.Background(), op)
	if err != nil {
		return "", err
	}
	switch op {
	case "launch", "mods":
		l.recordOperation(OpKindSessionStartPrivate, id, msg)
	case "stop":
		l.recordOperation(OpKindServerStop, id, msg)
	case "close":
		l.recordOperation(OpKindGameClose, id, msg)
	}
	return msg, nil
}
func (l *Launcher) LabPlayers(id string) ([]gamelab.Player, error) {
	g, err := labGame(id)
	if err != nil {
		return nil, err
	}
	return g.Players()
}
func (l *Launcher) LabMods(id string) uiview.ModsView {
	g, err := labGame(id)
	if err == nil {
		cfg, e := g.ImporterConfig()
		if e == nil {
			return uiview.BuildMods(cfg.ModsDir)
		}
		err = errors.New("请先在 XXMI 安装并配置 " + g.Importer)
	}
	return uiview.ModsView{Field: uiview.NewUnavailable[uiview.ModsData](err.Error())}
}
func (l *Launcher) ToggleLabMod(id, path string, enabled bool) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	g, e := labGame(id)
	if e != nil {
		return "", e
	}
	cfg, e := g.ImporterConfig()
	if e != nil {
		return "", e
	}
	if !filepath.IsLocal(path) || path != filepath.Base(path) || path == "." {
		return "", mods.ErrUnsafePath
	}
	scanner := mods.New(cfg.ModsDir)
	if enabled {
		_, e = scanner.Enable(path)
	} else {
		_, e = scanner.Disable(path)
	}
	if e != nil {
		return "", e
	}
	kind, msg := OpKindModDisable, "已停用 "
	if enabled {
		kind, msg = OpKindModEnable, "已启用 "
	}
	msg += mods.DisplayName(path)
	l.recordOperation(kind, id, msg)
	return msg, nil
}
