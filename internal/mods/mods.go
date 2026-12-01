// Package mods 管理 3DMigoto / SRMI 的 MOD 目录。
//
// 「禁用」的语义由 3DMigoto 自己决定，不是我们发明的：
// d3dx.ini 里写的是
//
//	include_recursive = Mods
//	exclude_recursive = DISABLED*
//
// 也就是说，**目录名以 DISABLED 开头即被加载器忽略**。
// 因此禁用 = 加前缀，启用 = 去前缀。不改 ini、不删文件、不写标记文件——
// 任何别的做法都会让 XXMI 那边看到的与实际不一致。
//
// 决策依据：docs/adr/ADR-012-xxmi-importer-authority.md（路径权威）
package mods

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DisabledPrefix 必须与 d3dx.ini 的 exclude_recursive 模式一致。
//
// 上游写的是 `DISABLED*`，是「以 DISABLED 开头」的 glob。
// 改这里等于让两边的认知分叉，所以它被写成常量并有测试对着真实 ini 校验。
const DisabledPrefix = "DISABLED"

var (
	// ErrNotExist 表示 MOD 不存在。
	ErrNotExist = errors.New("MOD 不存在")
	// ErrAlreadyDisabled 表示已经是禁用状态。
	ErrAlreadyDisabled = errors.New("该 MOD 已处于禁用状态")
	// ErrNotDisabled 表示当前并不是禁用状态。
	ErrNotDisabled = errors.New("该 MOD 未处于禁用状态")
	// ErrConflict 表示目标名称已被占用（绝不覆盖）。
	ErrConflict = errors.New("目标名称已存在")
	// ErrUnsafePath 表示路径逃出了 Mods 目录。
	ErrUnsafePath = errors.New("路径不在 MOD 目录内")
)

// Mod 是一个 MOD 目录。
type Mod struct {
	// Name 是展示名：去掉 DISABLED 前缀后的名字。
	Name string
	// DirName 是磁盘上的实际目录名（可能带前缀）。
	DirName string
	// RelPath 是相对 Mods 的路径，同时也是启用/禁用操作的入参。
	RelPath string
	// Enabled 为 false 表示目录名带禁用前缀。
	Enabled bool
	// ModTime 目录修改时间，用于排序与"最近使用"展示。
	ModTime time.Time
}

// Scanner 在某个 Mods 目录上工作。
type Scanner struct {
	ModsDir string
}

// New 构造一个扫描器。
func New(modsDir string) *Scanner { return &Scanner{ModsDir: modsDir} }

// IsEnabledName 判断目录名是否会被 3DMigoto 加载。
func IsEnabledName(dirName string) bool {
	return !strings.HasPrefix(strings.ToUpper(dirName), DisabledPrefix)
}

// DisplayName 去掉禁用前缀。
func DisplayName(dirName string) string {
	if !IsEnabledName(dirName) {
		return dirName[len(DisabledPrefix):]
	}
	return dirName
}

// Scan 列出 Mods 目录下的一级子目录。
//
// 只看一级：3DMigoto 的 include_recursive 会递归整个 Mods，
// 但一个 MOD 的边界就是它的顶层目录，深层目录不是独立 MOD。
//
// 目录不存在返回空列表而不是错误：还没装 MOD 是正常状态（ADR-012）。
func (s *Scanner) Scan() ([]Mod, error) {
	if strings.TrimSpace(s.ModsDir) == "" {
		return nil, fmt.Errorf("%w: MOD 目录为空", ErrNotExist)
	}
	// 先 Stat 再 ReadDir。
	//
	// 不能只靠 ReadDir 的错误判断目录是否存在：Windows 上对一个**文件**调用
	// os.ReadDir 返回的是 ERROR_PATH_NOT_FOUND，而 errors.Is(err, os.ErrNotExist)
	// 对它判为 true。若直接用 ReadDir，那么"路径指向一个文件"会被当成
	// "目录不存在"，界面就会显示"没有 MOD"——把配置错误伪装成正常状态，
	// 正是 ADR-012 规则 7 禁止的静默错误答案。
	st, statErr := os.Stat(s.ModsDir)
	if errors.Is(statErr, os.ErrNotExist) {
		return nil, nil // 真的没有这个目录：还没装 MOD，正常
	}
	if statErr != nil {
		return nil, fmt.Errorf("读取 MOD 目录失败: %w", statErr)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%w: 路径不是目录: %s", ErrNotExist, s.ModsDir)
	}

	entries, err := os.ReadDir(s.ModsDir)
	if err != nil {
		return nil, fmt.Errorf("读取 MOD 目录失败: %w", err)
	}

	out := make([]Mod, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Mod{
			Name:    DisplayName(e.Name()),
			DirName: e.Name(),
			RelPath: e.Name(),
			Enabled: IsEnabledName(e.Name()),
			ModTime: info.ModTime(),
		})
	}

	// 启用在前、随后按名称排序，保证界面稳定
	sort.Slice(out, func(i, j int) bool {
		if out[i].Enabled != out[j].Enabled {
			return out[i].Enabled
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// Disable 通过给目录加 DISABLED 前缀来禁用 MOD，返回新的相对路径。
func (s *Scanner) Disable(relPath string) (string, error) {
	src, err := s.resolve(relPath)
	if err != nil {
		return "", err
	}
	base := filepath.Base(src)
	if !IsEnabledName(base) {
		return "", fmt.Errorf("%w: %s", ErrAlreadyDisabled, base)
	}

	dst := filepath.Join(filepath.Dir(src), DisabledPrefix+base)
	if err := s.ensureFree(dst); err != nil {
		return "", err
	}
	if err := os.Rename(src, dst); err != nil {
		return "", fmt.Errorf("禁用失败: %w", err)
	}
	return filepath.Base(dst), nil
}

// Enable 去掉 DISABLED 前缀，返回新的相对路径。
func (s *Scanner) Enable(relPath string) (string, error) {
	src, err := s.resolve(relPath)
	if err != nil {
		return "", err
	}
	base := filepath.Base(src)
	if IsEnabledName(base) {
		return "", fmt.Errorf("%w: %s", ErrNotDisabled, base)
	}

	rest := base[len(DisabledPrefix):]
	if strings.TrimSpace(rest) == "" {
		// 目录名恰好是 DISABLED，去掉前缀会变成空名，无法处理
		return "", fmt.Errorf("目录名只有 %s，无法恢复原名", DisabledPrefix)
	}

	dst := filepath.Join(filepath.Dir(src), rest)
	if err := s.ensureFree(dst); err != nil {
		return "", err
	}
	if err := os.Rename(src, dst); err != nil {
		return "", fmt.Errorf("启用失败: %w", err)
	}
	return filepath.Base(dst), nil
}

// resolve 把相对路径解析为绝对路径，并确认它留在 Mods 目录内。
//
// 必须做这一步：RelPath 来自界面，若不做校验，
// "../../Windows" 之类的输入会让我们去重命名系统目录。
func (s *Scanner) resolve(relPath string) (string, error) {
	if strings.TrimSpace(relPath) == "" {
		return "", fmt.Errorf("%w: 路径为空", ErrNotExist)
	}
	if strings.ContainsAny(relPath, `/\`) {
		return "", fmt.Errorf("%w: 只接受一级目录名: %s", ErrUnsafePath, relPath)
	}

	root, err := filepath.Abs(s.ModsDir)
	if err != nil {
		return "", fmt.Errorf("MOD 目录无效: %w", err)
	}
	full := filepath.Join(root, relPath)

	// 再次确认：Join 之后必须仍以 root 为前缀
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnsafePath, err)
	}
	if !strings.EqualFold(filepath.Dir(absFull), root) {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, relPath)
	}

	st, err := os.Stat(absFull)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%w: %s", ErrNotExist, relPath)
	}
	if err != nil {
		return "", fmt.Errorf("读取 MOD 失败: %w", err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%w: 不是目录: %s", ErrNotExist, relPath)
	}
	return absFull, nil
}

// ensureFree 确认目标不存在。绝不覆盖。
func (s *Scanner) ensureFree(dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%w: %s（不覆盖已有目录）", ErrConflict, filepath.Base(dst))
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查目标失败: %w", err)
	}
	return nil
}
