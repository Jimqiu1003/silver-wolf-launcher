// Package srmi 定位并校验 SRMI / 3DMigoto 的安装，供注入使用。
//
// SRMI 是 XXMI Launcher 的一个 importer（`Importers.SRMI`），目录结构固定：
//
//	SRMI/
//	  d3d11.dll          3DMigoto 核心，被注入进 StarRail.exe
//	  d3dx.ini           配置；[Loader] 段的 loader= 是给外部 Loader exe 用的
//	  d3dx_user.ini      3DMigoto 自己写的持久化设置
//	  d3d11_log.txt      注入与运行日志，验证注入是否成功就看它
//	  Mods/              用户模型
//	  ShaderFixes/       着色器修复
//	  ShaderCache/       缓存
//	  Core/              随包分发的 ini 与 shader
//
// 本包只做只读定位与枚举，不修改 SRMI 目录里的任何文件。
package srmi

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 包内约定的文件名。
const (
	DLLName  = "d3d11.dll"
	IniName  = "d3dx.ini"
	LogName  = "d3d11_log.txt"
	ModsDir  = "Mods"
	FixesDir = "ShaderFixes"
	CacheDir = "ShaderCache"
)

// Package 是一份 SRMI 安装。
type Package struct {
	// Dir 是 SRMI 根目录（包含 d3d11.dll 的那一层）。
	Dir string
	// GameFolder 是 XXMI 配置里声明的游戏目录，可能为空。
	GameFolder string
}

// DLLPath 返回要注入的 3DMigoto DLL。
func (p Package) DLLPath() string { return filepath.Join(p.Dir, DLLName) }

// IniPath 返回 d3dx.ini。
func (p Package) IniPath() string { return filepath.Join(p.Dir, IniName) }

// LogPath 返回 3DMigoto 的日志文件。
func (p Package) LogPath() string { return filepath.Join(p.Dir, LogName) }

// Mods 返回 Mods 目录下的顶层子目录名（每个名字通常就是一个 mod）。
func (p Package) Mods() ([]string, error) { return subdirs(filepath.Join(p.Dir, ModsDir)) }

// ShaderFixes 返回 ShaderFixes 下的文件名。
func (p Package) ShaderFixes() ([]string, error) {
	return files(filepath.Join(p.Dir, FixesDir))
}

// Validate 校验一份安装是否可用于注入。
func (p Package) Validate() error {
	if strings.TrimSpace(p.Dir) == "" {
		return errors.New("未设置 SRMI 目录")
	}
	if !filepath.IsAbs(p.Dir) {
		return fmt.Errorf("SRMI 目录必须是绝对路径: %s", p.Dir)
	}
	for _, name := range []string{DLLName, IniName} {
		if !isFile(filepath.Join(p.Dir, name)) {
			return fmt.Errorf("SRMI 目录下缺少 %s: %s", name, p.Dir)
		}
	}
	return nil
}

// xxmiConfig 只取定位 SRMI 需要的字段，其余忽略。
type xxmiConfig struct {
	Importers map[string]struct {
		Importer struct {
			GameFolder     string `json:"game_folder"`
			ImporterFolder string `json:"importer_folder"`
		} `json:"Importer"`
	} `json:"Importers"`
}

// FromXXMIConfig 读取 XXMI Launcher 的配置文件，解析出 SRMI 安装位置。
//
// XXMI 把 importer 目录记成相对名（如 "SRMI/"），相对于 XXMI 安装根目录；
// 配置文件就在根目录下，所以用配置文件的父目录拼接。
func FromXXMIConfig(configPath string) (Package, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return Package{}, fmt.Errorf("读取 XXMI 配置失败: %w", err)
	}
	var cfg xxmiConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Package{}, fmt.Errorf("XXMI 配置不是合法 JSON: %w", err)
	}
	imp, ok := cfg.Importers["SRMI"]
	if !ok {
		return Package{}, errors.New("XXMI 配置里没有 SRMI importer")
	}

	rel := strings.TrimSpace(imp.Importer.ImporterFolder)
	if rel == "" {
		rel = "SRMI"
	}
	root := filepath.Dir(configPath)
	p := Package{
		Dir:        filepath.Clean(filepath.Join(root, filepath.FromSlash(rel))),
		GameFolder: filepath.Clean(imp.Importer.GameFolder),
	}
	if !filepath.IsAbs(p.Dir) {
		return Package{}, fmt.Errorf("解析出的 SRMI 目录不是绝对路径: %s", p.Dir)
	}
	return p, nil
}

// Locate 直接把一个目录当作 SRMI 根目录。
func Locate(dir string) (Package, error) {
	p := Package{Dir: filepath.Clean(dir)}
	if err := p.Validate(); err != nil {
		return Package{}, err
	}
	return p, nil
}

// LogSize 返回 3DMigoto 日志当前大小；文件不存在时返回 0。
//
// 启动前后各取一次即可判断 3DMigoto 有没有真的初始化：
// 大小增长 = DLL 至少跑到了写日志那一步。
func (p Package) LogSize() int64 {
	st, err := os.Stat(p.LogPath())
	if err != nil {
		return 0
	}
	return st.Size()
}

// IniLoader 返回 d3dx.ini 里 [Loader] 段的 loader= 值。
//
// 这个值属于「外部 3DMigoto Loader」的约定，不影响我们直接注入，
// 但值得报出来：它说明了这份 SRMI 包是为 XXMI Launcher 准备的。
func (p Package) IniLoader() string {
	f, err := os.Open(p.IniPath())
	if err != nil {
		return ""
	}
	defer f.Close()

	buf := make([]byte, 64<<10)
	n, _ := f.Read(buf)
	inLoader := false
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			inLoader = strings.EqualFold(t, "[Loader]")
			continue
		}
		if !inLoader || strings.HasPrefix(t, ";") {
			continue
		}
		if k, v, ok := strings.Cut(t, "="); ok && strings.EqualFold(strings.TrimSpace(k), "loader") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func subdirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

func files(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}
