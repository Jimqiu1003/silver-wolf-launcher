package app

import (
	"context"
	"errors"
	"silver-wolf-launcher/internal/adapters"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/core"
	"silver-wolf-launcher/internal/gamelab"
	"silver-wolf-launcher/internal/hsr"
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
func (l *Launcher) ServerLog() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if err := config.ValidateServer(cfg.ServerPath); err != nil {
		return "", err
	}
	return gamelab.Tail(hsr.ServerLogPath(cfg.ServerPath), 200)
}

func (l *Launcher) LabStatus(id string) (gamelab.Status, error) {
	g, err := labGame(id)
	if err != nil {
		return gamelab.Status{}, err
	}
	return g.Status()
}
func checkedEdition(id, channel string) (gamelab.Layout, error) {
	g, err := labGame(id)
	if err == nil && g.Channel != channel {
		return gamelab.Layout{}, errors.New("其他窗口已切换游戏版本，请刷新后重试")
	}
	return g, err
}
func (l *Launcher) LabAction(id, op, channel string) (string, error) {
	g, err := checkedEdition(id, channel)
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
func (l *Launcher) LabPlayers(id, channel string) ([]gamelab.Player, error) {
	g, err := checkedEdition(id, channel)
	if err != nil {
		return nil, err
	}
	return g.Players()
}
func (l *Launcher) LabLaunch(id, channel string, withMods bool, seconds int) (string, error) {
	g, err := checkedEdition(id, channel)
	if err != nil {
		return "", err
	}
	msg, err := g.Launch(context.Background(), withMods, seconds)
	if err == nil {
		l.recordOperation(OpKindSessionStartPrivate, id, msg)
	}
	return msg, err
}
func (l *Launcher) LabMods(id string) uiview.ModsView {
	return l.libraryView(id)
}
func (l *Launcher) ToggleLabMod(id, path string, enabled bool) (string, error) {
	view := l.LabMods(id)
	if !view.IsUsable() || view.Value.Library == nil {
		return "", errors.New(view.Message)
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	return l.EditMods(id, mods.Edit{Revision: view.Value.Library.Revision, Action: action, Paths: []string{path}})
}
