// Package lab implements discovery only. The application dispatches actions
// through the game-specific service, separate from the HSR private session.
package lab

import (
	"context"
	"errors"
	"os"
	"silver-wolf-launcher/internal/core"
	"silver-wolf-launcher/internal/gamelab"
)

type adapter struct{ gamelab.Spec }

func Adapters() []core.GameAdapter {
	var all []core.GameAdapter
	for _, id := range []string{gamelab.WuWa} {
		s, err := gamelab.Lookup(id)
		if err != nil {
			panic(err)
		}
		all = append(all, adapter{s})
	}
	return all
}
func (a adapter) ID() string   { return a.Key }
func (a adapter) Name() string { return a.Title }
func (a adapter) Capabilities() []core.Capability {
	return []core.Capability{core.CapPrivateServer, core.CapExternalServer, core.CapGameLab, core.CapModInjection, core.CapPlayers}
}
func (a adapter) DetectInstallations(ctx context.Context) ([]core.Installation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l, err := gamelab.Resolve(a.ID())
	if errors.Is(err, core.ErrNotConfigured) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return l.Installation(ctx)
}
func (a adapter) ValidateInstallation(ctx context.Context, in core.Installation) error {
	_, err := a.LoadConfig(ctx, in)
	return err
}
func (a adapter) LoadConfig(ctx context.Context, in core.Installation) (core.GameConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l, err := gamelab.Resolve(a.ID())
	if err != nil {
		return nil, err
	}
	want, e := os.Stat(l.Client)
	got, g := os.Stat(in.Root)
	if e != nil || g != nil || !os.SameFile(want, got) || (in.GameID != "" && in.GameID != a.Key) {
		return nil, core.ErrNotConfigured
	}
	v := l.Version()
	if err = l.CheckClient(v); err != nil {
		return nil, err
	}
	return core.GameConfig{"gameId": a.Key, "root": l.Client, "serverDir": l.ServerPath, "clientVersion": v, "importer": l.Importer}, nil
}
