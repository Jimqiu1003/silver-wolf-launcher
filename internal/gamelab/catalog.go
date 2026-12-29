// Package gamelab describes the supported local server layouts. All commands,
// ports and relative paths are chosen here, never supplied by the web view.
package gamelab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/core"
)

const (
	WuWa    = "wuwa"
	Genshin = "genshin"
	ZZZ     = "zzz"
)

type Endpoint struct {
	Role     string `json:"role"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	// Index of the server process which must own this endpoint.
	Service int `json:"-"`
}

type Spec struct {
	Key, Title, Folder, Server, Importer         string
	ClientDir, ClientExe, Entry, ServerDir, Line string
	Services                                     []string
	Endpoints                                    []Endpoint
	Channel, Label                               string
}

var catalog = []Spec{
	wuwaSpec("live", "国服 4.0", "Clients/CN-4.0"),
	wuwaSpec("global", "国际服 4.0", "Clients/Global-4.0"),
	genshinSpec("live", "正式版 7.3", "7.3", "Clients/CN-7.3"),
	genshinSpec("local", "原有版本 7.2", "7.2", "Genshin Impact Game"),
	zzzSpec("live", "正式版 3.4", "3.4", "Clients/CN-3.4", "ZenlessZoneZero.exe", "Source/Cecilia-CN-3.4"),
	zzzSpec("local", "原有测试版 3.5.1", "3.5.1", "Client/CNBetaWin", "ZenlessZoneZeroBeta.exe", "Source/Cecilia"),
}

const mongoPort = 27028

func wuwaSpec(channel, label, client string) Spec {
	return Spec{WuWa, "鸣潮", "Wuthering Waves", "zizzy", "WWMI",
		client, "Client/Binaries/Win64/Client-Win64-Shipping.exe", "Client/Binaries/Win64/helios_launcher.exe", "Server/zizzy-current", "4.0",
		[]string{"zizzy-cfgsv.exe", "zizzy-loginsv.exe", "zizzy-gamesv.exe"}, []Endpoint{{"配置", "TCP", 5500, 0}, {"登录", "TCP", 10001, 1}, {"游戏", "UDP", 13100, 2}}, channel, label}
}

func genshinSpec(channel, label, line, client string) Spec {
	return Spec{Key: Genshin, Title: "原神", Folder: "Genshin Impact", Server: "AstaPS", Importer: "GIMI",
		ClientDir: client, ClientExe: "YuanShen.exe", ServerDir: "Servers/AstaPS-" + line, Line: line, Channel: channel, Label: label,
		Services:  []string{"mongod.exe", "java.exe"},
		Endpoints: []Endpoint{{"登录", "TCP", 8088, 1}, {"游戏", "UDP", 22101, 1}, {"数据库", "TCP", mongoPort, 0}}}
}

func zzzSpec(channel, label, line, client, exe, server string) Spec {
	return Spec{Key: ZZZ, Title: "绝区零", Folder: "ZZZ", Server: "Cecilia", Importer: "ZZMI", Entry: "cecilia-bootstrap.exe",
		ClientDir: client, ClientExe: exe, ServerDir: server, Line: line, Channel: channel, Label: label,
		Services: []string{"cecilia.exe"}, Endpoints: []Endpoint{{"登录", "TCP", 12401, 0}, {"游戏", "TCP", 20501, 0}}}
}

func Lookup(id string) (Spec, error) {
	for _, s := range catalog {
		if id == s.Key {
			return s, nil
		}
	}
	return Spec{}, fmt.Errorf("%w: %q", core.ErrUnknownGame, id)
}

// Layout uses the GameLab junctions as they are. No recursive disk scan,
// installation copies, registry edits or fallback to an official game.
type Layout struct {
	Spec
	Root, Work, Client, ServerPath, XXMI, Data string
}

func layout(s Spec, root, xxmi, data string) Layout {
	work := filepath.Join(root, "PrivateServers", s.Folder)
	return Layout{s, root, work, filepath.Join(work, s.ClientDir), filepath.Join(work, s.ServerDir), xxmi, filepath.Join(data, "games", s.Key)}
}

func Resolve(id string) (Layout, error) {
	s, err := Lookup(id)
	if err != nil {
		return Layout{}, err
	}
	root, xxmi, err := Roots()
	if err != nil {
		return Layout{}, err
	}
	data, err := config.Dir()
	if err != nil {
		return Layout{}, err
	}
	return layout(s, root, xxmi, data).selected()
}

// Roots can also discover GameLab when the Star Rail game path is not set.
func Roots() (root, xxmi string, err error) {
	data, err := config.Dir()
	if err != nil {
		return "", "", err
	}
	var prefs struct{ Root string }
	if b, e := readSmall(filepath.Join(data, "game-lab.json"), 8192); e == nil {
		if json.Unmarshal(b, &prefs) != nil || !localRoot(prefs.Root) {
			return "", "", errors.New("GameLab 目录设置无效，请重新选择")
		}
		return prefs.Root, filepath.Join(prefs.Root, "XXMI-Launcher"), nil
	} else if !os.IsNotExist(e) {
		return "", "", e
	}
	cfg, _ := config.Load()
	if filepath.IsAbs(cfg.SRMIDir) {
		xxmi = filepath.Dir(filepath.Clean(cfg.SRMIDir))
	}
	if filepath.IsAbs(cfg.ServerPath) {
		p := filepath.Dir(filepath.Clean(cfg.ServerPath))
		for range 5 {
			if strings.EqualFold(filepath.Base(p), "PrivateServers") {
				root = filepath.Dir(p)
				break
			}
			p = filepath.Dir(p)
		}
	}
	if root == "" && xxmi != "" && isDir(filepath.Join(filepath.Dir(xxmi), "PrivateServers")) {
		root = filepath.Dir(xxmi)
	}
	if root == "" {
		root = config.DiscoverLabRoot()
	}
	if !localRoot(root) {
		return "", "", fmt.Errorf("%w：请选择包含 PrivateServers 的 GameLab 目录", core.ErrNotConfigured)
	}
	if xxmi == "" {
		xxmi = filepath.Join(root, "XXMI-Launcher")
	}
	return
}

func localRoot(s string) bool {
	return filepath.IsAbs(s) && len(filepath.VolumeName(s)) == 2 && filepath.Clean(s) == s && filepath.Dir(s) != s
}

func SetRoot(path string) error {
	path = filepath.Clean(path)
	if !localRoot(path) || !isDir(filepath.Join(path, "PrivateServers")) {
		return errors.New("请选择本地 GameLab 目录，其下应有 PrivateServers")
	}
	found := false
	for _, s := range catalog {
		if isDir(filepath.Join(path, "PrivateServers", s.Folder)) {
			found = true
			break
		}
	}
	if !found {
		return errors.New("目录里未发现支持的游戏子目录")
	}
	data, err := config.Dir()
	if err != nil {
		return err
	}
	return saveJSON(filepath.Join(data, "game-lab.json"), map[string]string{"root": path})
}

func saveJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func readSmall(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if int64(len(b)) > max {
		return nil, errors.New("本地文件超过预期大小")
	}
	return b, err
}
func isFile(p string) bool {
	st, e := os.Stat(p)
	return e == nil && st.Mode().IsRegular() && st.Size() > 0
}
func isDir(p string) bool { st, e := os.Stat(p); return e == nil && st.IsDir() }
func sameFile(a, b string) bool {
	if !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	f, e := os.Stat(a)
	if e != nil {
		return false
	}
	g, e := os.Stat(b)
	return e == nil && os.SameFile(f, g)
}

var wuVersion = regexp.MustCompile("^ManifestResource_([0-9]+\\.[0-9]+\\.[0-9]+)\\.txt$")

func (l Layout) Version() string {
	if l.Key == Genshin || l.Key == ZZZ {
		return l.hoyoVersion()
	}
	switch l.Key {
	case WuWa:
		// A beta also has a 4.0.x resource manifest. Only an installed LIVE
		// bundle with matching launcher metadata is eligible.
		var bundle struct {
			Version  string
			PackName string
		}
		data, err := readSmall(filepath.Join(l.Client, "launcherDownloadConfig", "common.json"), 4096)
		if err != nil || json.Unmarshal(data, &bundle) != nil || bundle.PackName != "common" || !strings.HasPrefix(bundle.Version, l.Line+".") {
			return ""
		}
		// Only look at complete base manifests. HD/UHD packs may be older.
		path := filepath.Join(l.Client, "Client", "Saved", "Resources")
		dirs, _ := os.ReadDir(path)
		var best string
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			entries, _ := os.ReadDir(filepath.Join(path, d.Name(), "ResManifest"))
			for _, f := range entries {
				if m := wuVersion.FindStringSubmatch(f.Name()); len(m) > 1 && !f.IsDir() && versionCompare(m[1], best) > 0 {
					best = m[1]
				}
			}
		}
		if best == "" {
			return bundle.Version
		}
		if !strings.HasPrefix(best, l.Line+".") {
			return ""
		}
		return best
	}
	return ""
}

func versionCompare(a, b string) int {
	parts := func(s string) []int {
		var p []int
		for _, v := range strings.Split(s, ".") {
			n, _ := strconv.Atoi(v)
			p = append(p, n)
		}
		return p
	}
	return slices.Compare(parts(a), parts(b))
}

func (l Layout) CheckClient(version string) error {
	if l.installing() {
		if l.Key == WuWa {
			return errors.New("所选鸣潮客户端资源未完整校验，请核对独立客户端目录")
		}
		return errors.New("客户端文件未完整校验，可切换至已安装的本地版本")
	}
	if !isFile(filepath.Join(l.Client, l.ClientExe)) {
		return fmt.Errorf("缺少私服客户端 %s，请检查挂载盘和游戏目录", filepath.Base(l.ClientExe))
	}
	if version != l.Line && (!strings.HasPrefix(version, l.Line+".")) {
		return fmt.Errorf("客户端版本未匹配 %s，已阻止启动", l.Line)
	}
	if l.Key != WuWa {
		if !l.validEdition(version) {
			return errors.New("客户端与所选服务端版本不一致")
		}
		return nil
	}
	required := []string{l.Entry}
	switch l.Key {
	case WuWa:
		required = append(required, "Client/Binaries/Win64/helios.dll")
	}
	for _, f := range required {
		if !isFile(filepath.Join(l.Client, f)) {
			return fmt.Errorf("缺少 %s，暂时无法启动私服客户端", filepath.Base(f))
		}
	}
	return nil
}

func (l Layout) Installation(ctx context.Context) ([]core.Installation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path := filepath.Join(l.Client, l.ClientExe)
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("客户端程序无效")
	}
	if l.installing() {
		return nil, nil
	}
	id := l.Key + "-private"
	if l.Channel != "live" {
		id += "-" + l.Channel
	}
	return []core.Installation{{ID: id, GameID: l.Key, Root: l.Client, Executable: path, Version: l.Version()}}, ctx.Err()
}
