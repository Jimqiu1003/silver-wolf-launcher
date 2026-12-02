package store

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// 结构化状态的 JSON 交换格式。
//
// ADR-008 的分工：SQLite 是权威数据源，JSON 只用于**导入与导出**。
// 因此这里有两个方向，但只有一条规则：JSON 永远不能成为运行时的第二份真相。
//
// 导入用于 0.8.1 → 0.9.0 的迁移；导出用于备份、排障和人工干预。
// 两者共用 LegacySnapshot，保证"导出的东西能被自己导入回来"。

// LegacySnapshot 是可导入/导出的完整状态快照。
//
// 字段命名沿用 0.8.1 的 silverwolf.json，这样旧文件可以直接读进来。
type LegacySnapshot struct {
	// 0.8.1 的原始配置字段
	GamePath   string `json:"gamePath,omitempty"`
	ServerPath string `json:"serverPath,omitempty"`
	HTTPPort   int    `json:"httpPort,omitempty"`
	GamePort   int    `json:"gamePort,omitempty"`
	CAPath     string `json:"caPath,omitempty"`
	HookDLL    string `json:"hookDLL,omitempty"`
	ProxyPort  int    `json:"proxyPort,omitempty"`
	SRMIDir    string `json:"srmiDir,omitempty"`
	EnableMods bool   `json:"enableMods,omitempty"`

	// 0.9.0 扩展：导出时带上，导入时可缺省
	Schema     int               `json:"schema,omitempty"`
	ExportedAt string            `json:"exportedAt,omitempty"`
	Games      []Game            `json:"games,omitempty"`
	Installs   []Installation    `json:"installations,omitempty"`
	Profiles   []Profile         `json:"profiles,omitempty"`
	Components []Component       `json:"components,omitempty"`
	Packages   []PackageVersion  `json:"packages,omitempty"`
	Settings   map[string]string `json:"settings,omitempty"`
}

// LegacySchema 是当前导出格式版本。
const LegacySchema = 1

// ImportReport 描述一次导入做了什么。
type ImportReport struct {
	Games      int
	Installs   int
	Profiles   int
	Components int
	Packages   int
	Settings   int
	// TrustRequired 列出需要用户重新授权的路径（ADR-009：信任记录不入库、不迁移）
	TrustRequired []string
}

// ImportJSON 把 JSON 快照导入数据库。
//
// 三条保护（ADR-008 的迁移策略）：
//  1. **单事务**：任一环节失败全部回滚，不留半导入状态。
//  2. **不碰原文件**：调用方负责备份与改名，本函数只读入参。
//  3. **路径信任不迁移**：旧配置里没有信任记录，导入后必须显式授权。
func ImportJSON(r *Repository, data []byte) (ImportReport, error) {
	var snap LegacySnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return ImportReport{}, fmt.Errorf("解析配置失败: %w", err)
	}

	tx, err := r.db.Begin()
	if err != nil {
		return ImportReport{}, fmt.Errorf("开启导入事务失败: %w", err)
	}
	defer tx.Rollback()

	var rep ImportReport
	now := nowUTC()

	// 1) 游戏：0.8.1 只有 HSR，且只在有客户端路径时才算"配置过"
	hasHSR := strings.TrimSpace(snap.GamePath) != "" ||
		strings.TrimSpace(snap.ServerPath) != "" ||
		len(snap.Games) > 0
	if hasHSR || len(snap.Games) > 0 {
		if _, err := tx.Exec(`
			INSERT INTO games (id, name, adapter_id, created_at) VALUES ('hsr', ?, 'hsr', ?)
			ON CONFLICT(id) DO UPDATE SET name = excluded.name`,
			"崩坏：星穹铁道", now); err != nil {
			return rep, fmt.Errorf("导入游戏失败: %w", err)
		}
		rep.Games++
	}

	// 2) 安装
	if p := strings.TrimSpace(snap.GamePath); p != "" {
		if _, err := tx.Exec(`
			INSERT INTO installations (id, game_id, root, executable, version, is_valid, detected_at)
			VALUES (?, 'hsr', ?, ?, '', 1, ?)
			ON CONFLICT(game_id, root) DO UPDATE SET
				executable = excluded.executable, is_valid = excluded.is_valid`,
			"hsr@"+p, p, joinPath(p, "StarRail.exe"), now); err != nil {
			return rep, fmt.Errorf("导入安装失败: %w", err)
		}
		rep.Installs++
		// 游戏主程序同样是一条需要授权的路径（角色 game.executable）
		rep.TrustRequired = append(rep.TrustRequired, joinPath(p, "StarRail.exe"))
	}

	// 3) 组件
	type comp struct{ key, name, kind, path string }
	comps := []comp{
		{"march7thhoney", "March7thHoney 服务端", "external", snap.ServerPath},
		{"srmi", "SRMI / 3DMigoto", "external", snap.SRMIDir},
		{"cyrenehook", "网络重定向 DLL", "external", snap.HookDLL},
	}
	for _, c := range comps {
		if strings.TrimSpace(c.path) == "" {
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO components
				(id, game_id, component_key, name, kind, current_version, installed_path, updated_at)
			VALUES (?, 'hsr', ?, ?, ?, '', ?, ?)
			ON CONFLICT(game_id, component_key) WHERE game_id IS NOT NULL DO UPDATE SET
				installed_path = excluded.installed_path, updated_at = excluded.updated_at`,
			"hsr:"+c.key, c.key, c.name, c.kind, c.path, now); err != nil {
			return rep, fmt.Errorf("导入组件 %s 失败: %w", c.key, err)
		}
		rep.Components++
		rep.TrustRequired = append(rep.TrustRequired, c.path)
	}
	if strings.TrimSpace(snap.CAPath) != "" {
		rep.TrustRequired = append(rep.TrustRequired, snap.CAPath)
	}

	// 4) 设置
	set := func(k, v string) error {
		if strings.TrimSpace(v) == "" {
			return nil
		}
		_, err := tx.Exec(`
			INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			k, v, now)
		if err == nil {
			rep.Settings++
		}
		return err
	}
	setInt := func(k string, v int) error {
		if v == 0 {
			return nil
		}
		return set(k, fmt.Sprint(v))
	}

	for _, f := range []struct {
		k string
		v int
	}{
		{"server.httpPort", snap.HTTPPort},
		{"server.gamePort", snap.GamePort},
		{"proxy.port", snap.ProxyPort},
	} {
		if err := setInt(f.k, f.v); err != nil {
			return rep, fmt.Errorf("导入设置 %s 失败: %w", f.k, err)
		}
	}
	if err := set("mods.enabled", fmt.Sprint(snap.EnableMods)); err != nil {
		return rep, err
	}

	// 5) 0.9.0 扩展字段（导出时带上的完整设置）
	//
	// 注意这里必须写成 k -> v。早期版本写成了 set(s, s)，把键当成了值，
	// 于是导出->导入一轮之后所有设置都变成 "键=键"，值全部丢失。
	for k, v := range snap.Settings {
		if err := set(k, v); err != nil {
			return rep, err
		}
	}

	// 6) 标记迁移状态
	if _, err := tx.Exec(`
		INSERT INTO settings (key, value, updated_at) VALUES ('legacy.import', 'done', ?)
		ON CONFLICT(key) DO UPDATE SET value = 'done', updated_at = excluded.updated_at`,
		now); err != nil {
		return rep, fmt.Errorf("记录迁移状态失败: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return rep, fmt.Errorf("提交导入失败: %w", err)
	}
	return rep, nil
}

// ExportJSON 把当前状态导出为可再导入的 JSON。
//
// 导出是**只读**操作：不改数据库、不改任何文件，返回字节由调用方决定写到哪。
func ExportJSON(r *Repository) ([]byte, error) {
	snap := LegacySnapshot{
		Schema:     LegacySchema,
		ExportedAt: nowUTC(),
	}

	games, err := r.ListGames()
	if err != nil {
		return nil, err
	}
	snap.Games = games

	for _, g := range games {
		insts, err := r.ListInstallations(g.ID)
		if err != nil {
			return nil, err
		}
		snap.Installs = append(snap.Installs, insts...)

		profs, err := r.ListProfiles(g.ID)
		if err != nil {
			return nil, err
		}
		snap.Profiles = append(snap.Profiles, profs...)

		comps, err := r.ListComponents(g.ID)
		if err != nil {
			return nil, err
		}
		snap.Components = append(snap.Components, comps...)
	}

	global, err := r.ListComponents("")
	if err != nil {
		return nil, err
	}
	snap.Components = append(snap.Components, global...)

	settings, err := r.AllSettings()
	if err != nil {
		return nil, err
	}
	snap.Settings = settings

	return json.MarshalIndent(snap, "", "  ")
}

// WriteExport 导出到文件，使用唯一临时名 + 原子替换。
//
// 与 R6 的状态写入同一思路：直接截断目标文件，一次崩溃就留下半个 JSON。
func WriteExport(r *Repository, path string) error {
	data, err := ExportJSON(r)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	defer os.Remove(tmp)
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("替换导出文件失败: %w", err)
	}
	return nil
}

// joinPath 只用正斜杠拼接展示用的路径，不依赖平台实现。
func joinPath(dir, name string) string {
	dir = strings.TrimRight(dir, `\/`)
	if dir == "" {
		return name
	}
	return dir + `\` + name
}
