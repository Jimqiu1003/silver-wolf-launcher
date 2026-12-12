package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
	"silver-wolf-launcher/internal/mods"
	"silver-wolf-launcher/internal/session"
	"silver-wolf-launcher/internal/uiview"
)

var environmentMu sync.Mutex

type environment struct {
	Schema        int
	Config        config.Config
	ClientVersion string
	Root          string
	Switches      map[string]bool
}

func scanMods(root string) (map[string]bool, []mods.Mod, error) {
	list, err := mods.New(root).Scan()
	if err != nil {
		return nil, nil, err
	}
	states := map[string]bool{}
	for _, m := range list {
		key := strings.ToLower(m.Name)
		if _, duplicate := states[key]; duplicate || strings.TrimSpace(key) == "" || !mods.IsEnabledName(key) || key == "." || key == ".." {
			return nil, nil, fmt.Errorf("MOD 名称冲突或无法还原：%s", m.DirName)
		}
		states[key] = m.Enabled
	}
	return states, list, nil
}

func captureEnvironment() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	e := environment{Schema: 1, Config: cfg}
	if cfg.GamePath != "" {
		e.ClientVersion, _ = hsr.ClientVersion(cfg.GamePath)
	}
	if cfg.EnableMods {
		e.Root, err = profileModsDir(cfg)
		if err != nil {
			return "", err
		}
		e.Switches, _, err = scanMods(e.Root)
		if err != nil {
			return "", err
		}
	}
	b, err := json.Marshal(e)
	return string(b), err
}

func describeEnvironment(raw, current string) *uiview.ProfileSummary {
	var e environment
	if json.Unmarshal([]byte(raw), &e) != nil || e.Schema != 1 {
		return nil
	}
	v := &uiview.ProfileSummary{Client: e.Config.GamePath, Server: e.Config.ServerPath, Version: e.ClientVersion, Mods: e.Config.EnableMods, Total: len(e.Switches), Changed: current != raw}
	for name, on := range e.Switches {
		if on {
			v.Enabled = append(v.Enabled, name)
		}
	}
	sort.Strings(v.Enabled)
	return v
}

func (l *Launcher) restoreEnvironment(raw string, commit func() error) (err error) {
	var e environment
	if json.Unmarshal([]byte(raw), &e) != nil || e.Schema != 1 {
		return errors.New("此配置档没有有效快照，请从当前设置新建配置档")
	}
	lock, err := session.AcquireLock()
	if err != nil {
		return err
	}
	defer lock.Release()
	before, err := config.Load()
	if err != nil {
		return err
	}
	if e.ClientVersion != "" {
		version, verr := hsr.ClientVersion(e.Config.GamePath)
		if verr != nil || version != e.ClientVersion {
			return fmt.Errorf("快照中的客户端版本 %s 已变化或不可用，请核对安装目录", e.ClientVersion)
		}
	}
	var list []mods.Mod
	if e.Config.EnableMods {
		root, rerr := profileModsDir(e.Config)
		if rerr != nil || !filepath.IsAbs(root) || !strings.EqualFold(root, e.Root) || e.Switches == nil {
			return errors.New("MOD 目录已改变，请先核对 SRMI 设置")
		}
		states, items, scanErr := scanMods(root)
		if scanErr != nil {
			return scanErr
		}
		if len(states) != len(e.Switches) || !maps.EqualFunc(states, e.Switches, func(bool, bool) bool { return true }) {
			return errors.New("MOD 清单已变化，请核对新增或缺失的 MOD 后再恢复")
		}
		list = items
	}
	if _, err = saveSettings(e.Config); err != nil {
		return err
	}
	var undo []func() error
	defer func() {
		if err == nil {
			return
		}
		for i := len(undo) - 1; i >= 0; i-- {
			err = errors.Join(err, undo[i]())
		}
		if revert := before.Save(); revert != nil {
			err = errors.Join(err, fmt.Errorf("配置回滚失败：%w", revert))
		}
	}()
	scanner := mods.New(e.Root)
	for _, m := range list {
		if e.Switches[strings.ToLower(m.Name)] == m.Enabled {
			continue
		}
		apply, reverse := scanner.Enable, scanner.Disable
		if m.Enabled {
			apply, reverse = reverse, apply
		}
		path, changeErr := apply(m.RelPath)
		if changeErr != nil {
			return changeErr
		}
		undo = append(undo, func() error { _, revErr := reverse(path); return revErr })
	}
	return commit()
}
