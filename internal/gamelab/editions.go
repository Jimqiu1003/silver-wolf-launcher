package gamelab

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Edition selection is per game, shared by every desktop, CLI and host process.
// A switch never rewrites an existing client, server configuration or XXMI preset.
type Edition struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Client     string `json:"client"`
	Version    string `json:"version"`
	Installing bool   `json:"installing"`
}

func (l Layout) withSpec(s Spec) Layout {
	l.Spec = s
	l.Client = filepath.Join(l.Work, s.ClientDir)
	l.ServerPath = filepath.Join(l.Work, s.ServerDir)
	return l
}

func (l Layout) Editions() []Layout {
	all := []Layout{l}
	for _, s := range catalog {
		if s.Key == l.Key && s.Channel != l.Channel {
			all = append(all, l.withSpec(s))
		}
	}
	return all
}

func (l Layout) channels() []Edition {
	var result []Edition
	for _, s := range catalog {
		if s.Key != l.Key {
			continue
		}
		alt := l.withSpec(s)
		result = append(result, Edition{alt.Channel, alt.Label, alt.Client, alt.Version(), alt.installing()})
	}
	return result
}

func (l Layout) selected() (Layout, error) {
	path := filepath.Join(l.Data, "edition.json")
	b, err := readSmall(path, 256)
	channel := "live"
	if err == nil {
		if json.Unmarshal(b, &channel) != nil {
			return Layout{}, errors.New("无法读取版本选择")
		}
	} else if !os.IsNotExist(err) {
		return Layout{}, err
	} else if l.Key == WuWa {
		// Both approved 4.0 client directories share one server. Match WWMI on
		// first use only. An existing host or explicit choice takes precedence.
		for _, alt := range l.Editions() {
			active, err := alt.readRun()
			if err == nil && active.active() && (active.Channel == alt.Channel || active.Channel == "" && alt.Channel == "live") {
				return alt, nil
			}
		}
		if cfg, err := l.ImporterConfig(); err == nil {
			for _, alt := range l.Editions() {
				if matchesLibraryPath(cfg.GameFolder, alt.Client) {
					return alt, nil
				}
			}
		}
		// Prefer a usable independent client when no preset selected one.
		// Catalog order is stable even when current() runs on a Global layout.
		for _, s := range catalog {
			if s.Key == WuWa {
				alt := l.withSpec(s)
				if alt.CheckClient(alt.Version()) == nil {
					return alt, nil
				}
			}
		}
	} else {
		// Select a matching local pair on first use, without a network check.
		for _, s := range catalog {
			if s.Key != l.Key {
				continue
			}
			alt := l.withSpec(s)
			if alt.validEdition(alt.Version()) && alt.serverVersion() != "" {
				return alt, nil
			}
		}
	}
	for _, s := range catalog {
		if s.Key == l.Key && s.Channel == channel {
			return l.withSpec(s), nil
		}
	}
	return Layout{}, errors.New("未知的游戏版本，请检查版本设置")
}

func (l Layout) current() error {
	now, e := l.selected()
	if e != nil {
		return e
	}
	if now.Channel != l.Channel {
		return errors.New("已在其他窗口切换版本，请刷新")
	}
	return nil
}

func (l Layout) pinEdition() error {
	if path := filepath.Join(l.Data, "edition.json"); !isFile(path) {
		return saveJSON(path, l.Channel)
	}
	return nil
}

func (l Layout) serverVersion() string {
	switch l.Key {
	case WuWa:
		// Report the upstream target, never use a directory name to infer a match.
		b, err := readSmall(filepath.Join(l.ServerPath, "README.md"), 64<<10)
		if err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if ver, ok := strings.CutPrefix(strings.TrimSpace(line), "Server Emulator for Wuthering Waves targeting "); ok {
					if strings.HasPrefix(ver, l.Line+" LIVE ") || ver == l.Line+" LIVE" {
						return l.Line + " LIVE"
					}
				}
			}
		}
	case Genshin:
		if r, err := l.activeJar(); err == nil {
			return r.Version
		}
	case ZZZ:
		if _, err := l.ceciliaPlan(); err == nil {
			return l.ceciliaVersion()
		}
	}
	return ""
}

func (l Layout) selectChannel(channel string) (string, error) {
	for _, alt := range l.Editions() {
		if alt.Channel != channel {
			continue
		}
		launchDone, e := exclusive(filepath.Join(l.Data, "launch.lock"))
		if e != nil {
			return "", e
		}
		defer launchDone()
		unlock, e := l.lock()
		if e != nil {
			return "", e
		}
		defer unlock()
		if e = l.current(); e != nil {
			return "", e
		}
		if e = l.idle(); e != nil {
			return "", e
		}
		if l.privateGameMayRun() || alt.privateGameMayRun() {
			return "", errors.New("请先退出对应游戏再切换版本")
		}
		if isFile(l.updateMarker()) {
			return "", errors.New("请先处理未完成的服务端更新")
		}
		if e = saveJSON(filepath.Join(l.Data, "edition.json"), channel); e != nil {
			return "", e
		}
		return "已切换至" + alt.Label, nil
	}
	return "", errors.New("该游戏不支持这个版本")
}

var clientNumber = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func (l Layout) installing() bool {
	if l.Key == WuWa {
		// Legacy complete installations have no manager state at all. An
		// interrupted or unreadable manager state must never look launchable.
		data, err := readSmall(filepath.Join(l.Client, ".ww_manager", "state.json"), 64<<10)
		if os.IsNotExist(err) {
			return false
		}
		var state struct{ Incomplete *[]string }
		return err != nil || json.Unmarshal(data, &state) != nil || state.Incomplete == nil || len(*state.Incomplete) > 0
	}
	if _, err := os.Stat(filepath.Join(l.Client, ".silverwolf-install")); os.IsNotExist(err) {
		return false
	} else if err != nil {
		return true
	}
	b, e := readSmall(filepath.Join(l.Client, ".silverwolf-verified.json"), 1024)
	var c struct {
		Game, Version string
		Files, Bytes  int64
	}
	wanted := "hk4e"
	if l.Key == ZZZ {
		wanted = "nap"
	}
	return e != nil || json.Unmarshal(b, &c) != nil || c.Game != wanted || !l.validEdition(c.Version) || c.Files < 1 || c.Bytes < 1
}
func (l Layout) validEdition(v string) bool {
	if !clientNumber.MatchString(v) {
		return false
	}
	if l.Key == WuWa {
		return strings.HasPrefix(v, l.Line+".")
	}
	if l.Key == ZZZ && l.Channel == "local" {
		return v == l.Line
	}
	return v == l.Line+".0"
}
func (l Layout) hoyoVersion() string {
	if !isFile(filepath.Join(l.Client, l.ClientExe)) || l.installing() {
		return ""
	}
	if l.Key == ZZZ {
		tag, err := readSmall(filepath.Join(l.Client, "version_info"), 512)
		prefix := "CNPRODWin"
		if l.Channel == "local" {
			prefix = "CNBetaWin"
		}
		s, ok := strings.CutPrefix(strings.TrimSpace(string(tag)), prefix)
		if err != nil || !ok || !clientNumber.MatchString(s) {
			return ""
		}
		return s
	}
	b, e := readSmall(filepath.Join(l.Client, "config.ini"), 64<<10)
	if e != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), "game_version") && clientNumber.MatchString(strings.TrimSpace(v)) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// The historical Client junction may also be the official installation.
// Only inspect its version. It is neither an edition nor a launch fallback.
func (l Layout) referenceVersion() string {
	if l.Key != WuWa {
		return ""
	}
	other := l
	other.Client = filepath.Join(l.Work, "Client")
	if !isFile(filepath.Join(other.Client, other.ClientExe)) || other.installing() || matchesLibraryPath(other.Client, l.Client) {
		return ""
	}
	return other.Version()
}

// ClientAvailability explains incomplete files without registering the
// shared installation as a launch target.
func (l Layout) ClientAvailability() (incomplete bool, reference string) {
	return l.installing(), l.referenceVersion()
}
