// Package trust 实现本地路径信任（ADR-009）。
//
// 解决的问题：配置里存着"要执行什么路径"。任何能写配置的程序都能改写它，
// 下一次启动就会以用户权限在游戏进程上下文里执行任意代码。
//
// 这里**不复用** Ed25519 发布签名：
//   - 发布签名证明"更新包来自可信发布者"，密钥离机
//   - 路径信任证明"本地配置里的路径没被改过"，密钥是 DPAPI 的本机用户密钥
//
// 两者威胁模型不同，混用会让各自都不再成立。
package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"silver-wolf-launcher/internal/platform/win"
)

// 文件名。放在数据目录下，与数据库分开（数据库会随诊断包导出）。
const fileName = "path-trust.dat"

// Schema 是记录格式版本。
const Schema = 1

var (
	// ErrCorrupt 表示信任清单存在但读不出来。
	//
	// 这是**必须 fail-closed** 的情形：不重建、不忽略，一律当作"没有任何信任"，
	// 并要求用户重新授权。区分它与"文件不存在"很重要——
	// 后者是首次运行，前者可能是被篡改或被破坏。
	ErrCorrupt = errors.New("路径信任清单损坏或不可解密")

	// ErrNotTrusted 表示该路径未被授权。
	ErrNotTrusted = errors.New("路径未授权")
)

// Role 是一条被信任路径的用途。
//
// 每种角色**独立校验**：d3d11.dll 可信不代表 CyreneHook.dll 可信。
type Role string

const (
	RoleGameExecutable     Role = "game.executable"
	RoleImporterExecutable Role = "importer.executable"
	RoleNetworkHook        Role = "network-hook.dll"
	RoleModHook            Role = "mod-hook.dll"
	RoleServerExecutable   Role = "server.executable"
)

// validRole 用于拒绝拼写错误的角色（否则会静默写入一条永不匹配的记录）。
func validRole(r Role) bool {
	switch r {
	case RoleGameExecutable, RoleImporterExecutable, RoleNetworkHook,
		RoleModHook, RoleServerExecutable:
		return true
	}
	return false
}

// Identity 是文件的身份信息。
type Identity struct {
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256,omitempty"`
	FileVersion string `json:"fileVersion,omitempty"`
}

// Record 是一条信任记录。
type Record struct {
	GameID      string   `json:"gameId"`
	ComponentID string   `json:"componentId,omitempty"`
	Role        Role     `json:"role"`
	Path        string   `json:"path"`
	TrustedAt   string   `json:"trustedAt"`
	Identity    Identity `json:"identity"`
	// HashBound 为 true 时校验内容哈希。
	//
	// 游戏主程序**不能**绑哈希：客户端每次更新都会变，
	// 绑了就会把用户永久锁在门外。那条路径用「路径 + 版本」判定。
	HashBound bool `json:"hashBound"`
}

// file 是落盘结构。
type file struct {
	Schema  int      `json:"schema"`
	Records []Record `json:"records"`
}

// Store 是信任清单。
type Store struct {
	path string
}

// Path 返回清单文件路径。
func (s *Store) Path() string { return s.path }

// Open 指向数据目录下的信任清单。不创建文件。
func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("打开信任清单失败: 目录为空")
	}
	return &Store{path: filepath.Join(dir, fileName)}, nil
}

// Exists 报告清单文件是否存在。
func (s *Store) Exists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}

// Load 读取全部记录。
//
// 返回值语义：
//   - 文件不存在 → (nil, nil)：首次运行，没有任何信任（不是错误）
//   - 解密失败 / JSON 坏 / schema 不认识 → (nil, ErrCorrupt)：调用方必须 fail-closed
func (s *Store) Load() ([]Record, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: 读取失败: %v", ErrCorrupt, err)
	}

	plain, err := unprotect(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}

	var f file
	if err := json.Unmarshal(plain, &f); err != nil {
		return nil, fmt.Errorf("%w: 解析失败: %v", ErrCorrupt, err)
	}
	if f.Schema != Schema {
		return nil, fmt.Errorf("%w: 未知 schema %d（期望 %d）", ErrCorrupt, f.Schema, Schema)
	}
	return f.Records, nil
}

// save 加密并原子写入。
func (s *Store) save(records []Record) error {
	sort.Slice(records, func(i, j int) bool {
		if records[i].GameID != records[j].GameID {
			return records[i].GameID < records[j].GameID
		}
		if records[i].Role != records[j].Role {
			return records[i].Role < records[j].Role
		}
		return records[i].Path < records[j].Path
	})

	plain, err := json.MarshalIndent(file{Schema: Schema, Records: records}, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化信任清单失败: %w", err)
	}
	sealed, err := protect(plain)
	if err != nil {
		return fmt.Errorf("加密信任清单失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	// 唯一临时名 + 原子替换，沿用 R6 的做法
	tmp := fmt.Sprintf("%s.%d.tmp", s.path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	defer os.Remove(tmp)

	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("替换信任清单失败: %w", err)
	}
	return nil
}

// Authorize 记录一条路径授权。
//
// 这是**唯一的写入入口**：用户显式选择、或安装事务在验证新文件之后调用。
// 不存在"顺手记住"的路径。
func (s *Store) Authorize(rec Record) error {
	if !validRole(rec.Role) {
		return fmt.Errorf("未知的路径角色: %q", rec.Role)
	}
	if strings.TrimSpace(rec.Path) == "" {
		return fmt.Errorf("路径为空")
	}
	if strings.TrimSpace(rec.GameID) == "" {
		return fmt.Errorf("缺少 gameId")
	}

	clean, err := normalize(rec.Path)
	if err != nil {
		return err
	}
	rec.Path = clean

	identity, err := probe(clean)
	if err != nil {
		return err
	}
	rec.Identity = identity
	if rec.TrustedAt == "" {
		rec.TrustedAt = time.Now().UTC().Format(time.RFC3339)
	}

	records, err := s.loadForWrite()
	if err != nil {
		return err
	}

	// 同 (game, role) 只保留一条：改路径即替换，不会积累多条互相矛盾的历史
	out := records[:0]
	for _, r := range records {
		if r.GameID == rec.GameID && r.Role == rec.Role {
			continue
		}
		out = append(out, r)
	}
	out = append(out, rec)
	return s.save(out)
}

// loadForWrite 在读取时容忍损坏吗？**不容忍**。
//
// 若清单损坏，允许的补救是用户重新授权——但那必须由用户显式发起，
// 不能由一次写入顺手把损坏的记录覆盖掉，否则篡改会变成静默洗白。
func (s *Store) loadForWrite() ([]Record, error) {
	records, err := s.Load()
	if err != nil {
		return nil, fmt.Errorf("信任清单不可用，拒绝写入（请先重新授权）: %w", err)
	}
	return records, nil
}

// Revoke 取消某游戏某角色的授权。
func (s *Store) Revoke(gameID string, role Role) error {
	records, err := s.loadForWrite()
	if err != nil {
		return err
	}
	out := records[:0]
	changed := false
	for _, r := range records {
		if r.GameID == gameID && r.Role == role {
			changed = true
			continue
		}
		out = append(out, r)
	}
	if !changed {
		return fmt.Errorf("%w: %s / %s", ErrNotTrusted, gameID, role)
	}
	return s.save(out)
}

// Verify 校验一条路径当前是否仍然可信。
//
// 判定顺序（任一不符即拒绝）：
//  1. 清单可读（损坏 → ErrCorrupt）
//  2. 存在 (gameId, role) 记录
//  3. 规范化后的路径一致
//  4. HashBound 时比对哈希；否则比对版本（游戏客户端会随更新变化）
func (s *Store) Verify(gameID string, role Role, path string) error {
	records, err := s.Load()
	if err != nil {
		return err
	}

	clean, err := normalize(path)
	if err != nil {
		return err
	}

	var found *Record
	for i := range records {
		if records[i].GameID == gameID && records[i].Role == role {
			found = &records[i]
			break
		}
	}
	if found == nil {
		return fmt.Errorf("%w: %s / %s 没有授权记录", ErrNotTrusted, gameID, role)
	}
	if !strings.EqualFold(found.Path, clean) {
		return fmt.Errorf("%w: 路径已改变（记录 %s，当前 %s），需要重新授权",
			ErrNotTrusted, found.Path, clean)
	}

	cur, err := probe(clean)
	if err != nil {
		return fmt.Errorf("%w: 无法读取文件身份: %v", ErrNotTrusted, err)
	}

	if found.HashBound {
		if found.Identity.SHA256 != "" && cur.SHA256 != found.Identity.SHA256 {
			return fmt.Errorf("%w: 文件内容已变化（哈希不符），需要重新授权", ErrNotTrusted)
		}
		return nil
	}

	// 未绑哈希：只在**记录里有版本且当前也有版本**时比对。
	// 版本读不到不算不可信——那会把没版本资源的 DLL 误判成被篡改。
	if found.Identity.FileVersion != "" && cur.FileVersion != "" &&
		!strings.EqualFold(found.Identity.FileVersion, cur.FileVersion) {
		return fmt.Errorf("%w: 文件版本已变化（记录 %s，当前 %s），需要重新确认",
			ErrNotTrusted, found.Identity.FileVersion, cur.FileVersion)
	}
	return nil
}

// List 返回全部记录（排障与界面展示用）。
func (s *Store) List() ([]Record, error) { return s.Load() }

// normalize 把路径规范化为可比较的绝对路径。
func normalize(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("路径无效 %q: %w", p, err)
	}
	return filepath.Clean(abs), nil
}

// probe 读取文件身份。
func probe(path string) (Identity, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Identity{}, err
	}
	sum, err := hashFile(path)
	if err != nil {
		return Identity{}, err
	}
	return Identity{
		Size:        st.Size(),
		SHA256:      sum,
		FileVersion: win.FileProductVersion(path),
	}, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
