// Package config 负责 Silver Wolf Launcher 的本地配置：默认值探测、读写、
// 以及路径合法性校验。
//
// 配置文件位置：%AppData%\SilverWolfLauncher\silverwolf.json
// 与现有 GUI 面板的 settings.json 分开保存，避免 CLI 与面板互相覆盖。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Config 是 CLI 运行所需的全部可调项。
type Config struct {
	// GamePath 官方客户端目录，需包含 StarRail.exe 与 StarRail_Data。
	GamePath string `json:"gamePath"`
	// ServerPath 私服服务端目录，需包含 March7thHoney.exe。
	ServerPath string `json:"serverPath"`
	// HTTPPort 服务端 dispatch/gateway 端口。
	HTTPPort int `json:"httpPort"`
	// GamePort 服务端 UDP 游戏端口。
	GamePort int `json:"gamePort"`
	// CAPath 代理根证书目录，需含 cyrene-ca.pem 与 cyrene-ca-key.pem。
	// 复用已装进根存储的那张 CA，避免再多信任一张私有 CA。
	CAPath string `json:"caPath"`
	// HookDLL 注入游戏进程的网络重定向 DLL。
	HookDLL string `json:"hookDLL"`
	// ProxyPort 本地代理监听端口，0 表示随机空闲端口。
	ProxyPort int `json:"proxyPort"`
	// SRMIDir SRMI / 3DMigoto 根目录（含 d3d11.dll 与 d3dx.ini）。
	SRMIDir string `json:"srmiDir"`
	// EnableMods 是否在启动时一并注入 SRMI 的 d3d11.dll。
	// 默认关闭：模型注入会让启动变慢，且 3DMigoto 出问题时的表现很吵。
	EnableMods bool `json:"enableMods"`
}

const (
	DefaultHTTPPort = 21000
	DefaultGamePort = 23301
)

// Dir 返回配置文件所在目录。
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "SilverWolfLauncher"), nil
}

// Path 返回配置文件完整路径。
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "silverwolf.json"), nil
}

// Default 返回一份带探测结果的默认配置。探测失败时对应字段留空，
// 由调用方提示用户显式指定。
func Default() Config {
	return Config{
		GamePath:   DiscoverGameDir(),
		ServerPath: DiscoverServerDir(),
		HTTPPort:   DefaultHTTPPort,
		GamePort:   DefaultGamePort,
		CAPath:     DiscoverCAPath(),
		HookDLL:    DiscoverHookDLL(),
		SRMIDir:    DiscoverSRMIDir(),
	}
}

// Load 读取配置文件；文件不存在时返回探测出的默认值（不落盘）。
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	return loadFrom(path)
}

func loadFrom(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("读取配置失败: %w", err)
	}
	// 探测只补缺项。每次刷新都先调用 Default 会遍历所有盘符，
	// 即使用户已经指定了每个路径。显式保存的空路径也不能被自动填回。
	var saved struct {
		Config
		Game   *string `json:"gamePath"`
		Server *string `json:"serverPath"`
		CA     *string `json:"caPath"`
		Hook   *string `json:"hookDLL"`
		SRMI   *string `json:"srmiDir"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return Config{}, fmt.Errorf("配置文件不是合法 JSON（%s）: %w", path, err)
	}
	cfg := saved.Config
	cfg.GamePath = orDiscover(saved.Game, DiscoverGameDir)
	cfg.ServerPath = orDiscover(saved.Server, DiscoverServerDir)
	cfg.CAPath = orDiscover(saved.CA, DiscoverCAPath)
	cfg.HookDLL = orDiscover(saved.Hook, DiscoverHookDLL)
	cfg.SRMIDir = orDiscover(saved.SRMI, DiscoverSRMIDir)
	cfg.normalize()
	return cfg, nil
}

func orDiscover(value *string, discover func() string) string {
	if value == nil {
		return discover()
	}
	return *value
}

// Save 原子写入配置文件。
func (c Config) Save() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	return saveTo(filepath.Join(dir, "silverwolf.json"), c)
}

func saveTo(path string, c Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "silverwolf-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (c *Config) normalize() {
	if c.HTTPPort == 0 {
		c.HTTPPort = DefaultHTTPPort
	}
	if c.GamePort == 0 {
		c.GamePort = DefaultGamePort
	}
}

// ValidateGame 校验客户端目录。
func ValidateGame(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("未设置客户端目录")
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("客户端目录必须是绝对路径: %s", dir)
	}
	if !isFile(filepath.Join(dir, "StarRail.exe")) {
		return fmt.Errorf("目录下没有 StarRail.exe: %s", dir)
	}
	if !isDir(filepath.Join(dir, "StarRail_Data")) {
		return fmt.Errorf("目录下没有 StarRail_Data: %s", dir)
	}
	return nil
}

// ValidateServer 校验服务端目录。
func ValidateServer(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("未设置服务端目录")
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("服务端目录必须是绝对路径: %s", dir)
	}
	if !isFile(filepath.Join(dir, "March7thHoney.exe")) {
		return fmt.Errorf("目录下没有 March7thHoney.exe: %s", dir)
	}
	return nil
}

// ValidateCA 校验根证书目录。
func ValidateCA(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("未设置根证书目录")
	}
	for _, name := range []string{"cyrene-ca.pem", "cyrene-ca-key.pem"} {
		if !isFile(filepath.Join(dir, name)) {
			return fmt.Errorf("根证书目录下缺少 %s: %s", name, dir)
		}
	}
	return nil
}

// ValidateHookDLL 校验注入用的 DLL。
func ValidateHookDLL(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("未设置注入 DLL")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("注入 DLL 必须是绝对路径: %s", path)
	}
	if !isFile(path) {
		return fmt.Errorf("找不到注入 DLL: %s", path)
	}
	return nil
}

// DiscoverCAPath 在固定磁盘上查找 Cyrene 的根证书目录。
func DiscoverCAPath() string {
	rel := filepath.Join("06_Game-Lab", "PrivateServers", "HSR", "Tools", "patch")
	for _, root := range driveRoots() {
		candidate := filepath.Join(root, rel)
		if isFile(filepath.Join(candidate, "cyrene-ca.pem")) &&
			isFile(filepath.Join(candidate, "cyrene-ca-key.pem")) {
			return candidate
		}
	}
	return ""
}

// DiscoverHookDLL 在固定磁盘上查找 CyreneHook.dll。
func DiscoverHookDLL() string {
	rel := filepath.Join("06_Game-Lab", "PrivateServers", "HSR", "Tools", "dlls", "CyreneHook.dll")
	for _, root := range driveRoots() {
		candidate := filepath.Join(root, rel)
		if isFile(candidate) {
			return candidate
		}
	}
	return ""
}

// DiscoverLabRoot 只检查约定布局，不扫描游戏或项目内容。
func DiscoverLabRoot() string {
	for _, drive := range driveRoots() {
		root := filepath.Join(drive, "06_Game-Lab")
		if isDir(filepath.Join(root, "PrivateServers")) {
			return root
		}
	}
	return ""
}

// DiscoverSRMIDir 在固定磁盘上查找 SRMI / 3DMigoto 根目录。
func DiscoverSRMIDir() string {
	rel := filepath.Join("06_Game-Lab", "XXMI-Launcher", "SRMI")
	for _, root := range driveRoots() {
		candidate := filepath.Join(root, rel)
		if isFile(filepath.Join(candidate, "d3d11.dll")) &&
			isFile(filepath.Join(candidate, "d3dx.ini")) {
			return candidate
		}
	}
	return ""
}

// DiscoverGameDir 在固定磁盘上查找 miHoYo Launcher 的星铁客户端。
// 不硬编码盘符：逐个盘符尝试已知相对路径。
func DiscoverGameDir() string {
	return gameUnder(driveRoots())
}

func gameUnder(roots []string) string {
	for _, prefix := range []string{"02_Game", "", "Games", "Program Files", "Program Files (x86)"} {
		for _, root := range roots {
			for _, launcher := range []string{"miHoYo Launcher", "HoYoPlay"} {
				candidate := filepath.Join(root, prefix, launcher, "games", "Star Rail Game")
				if ValidateGame(candidate) == nil {
					return candidate
				}
			}
		}
	}
	return ""
}

// DiscoverServerDir 在固定磁盘上查找版本号最高的 March7thHoney 目录。
func DiscoverServerDir() string {
	rel := filepath.Join("06_Game-Lab", "PrivateServers", "HSR", "Sandbox")
	for _, root := range driveRoots() {
		sandbox := filepath.Join(root, rel)
		entries, err := os.ReadDir(sandbox)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if !strings.HasPrefix(e.Name(), "March7thHoney-") {
				continue
			}
			if isFile(filepath.Join(sandbox, e.Name(), "March7thHoney.exe")) {
				names = append(names, e.Name())
			}
		}
		if len(names) == 0 {
			continue
		}
		sort.SliceStable(names, func(i, j int) bool {
			a, b := strings.Split(strings.TrimPrefix(names[i], "March7thHoney-"), "."), strings.Split(strings.TrimPrefix(names[j], "March7thHoney-"), ".")
			for k := 0; k < min(len(a), len(b)); k++ {
				x, _ := strconv.Atoi(a[k])
				y, _ := strconv.Atoi(b[k])
				if x != y {
					return x < y
				}
			}
			return len(a) < len(b)
		})
		return filepath.Join(sandbox, names[len(names)-1])
	}
	return ""
}

// driveRoots 返回当前存在的盘符根路径（Windows 下 C:\ 到 Z:\）。
func driveRoots() []string {
	var roots []string
	for c := 'C'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if isDir(root) {
			roots = append(roots, root)
		}
	}
	return roots
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
