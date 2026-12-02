package store

import (
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

//go:embed schema/*.sql
var schemaFS embed.FS

// Migration 是一个已解析的迁移文件。
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// migrationTable 记录已应用的版本。
const migrationTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
)`

// LoadMigrations 解析内嵌的 schema/*.sql。
//
// 文件名格式必须是 NNNN_name.sql：数字决定顺序，不依赖文件名排序的字典序
// （0009 与 0010 字典序正确，但 999 与 1000 不是，用数字解析可以避免这类坑）。
func LoadMigrations() ([]Migration, error) {
	entries, err := schemaFS.ReadDir("schema")
	if err != nil {
		return nil, fmt.Errorf("读取内嵌 schema 失败: %w", err)
	}

	var out []Migration
	seen := map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		base := strings.TrimSuffix(e.Name(), ".sql")
		parts := strings.SplitN(base, "_", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("迁移文件名不合规（应为 NNNN_name.sql）: %s", e.Name())
		}
		v, err := strconv.Atoi(parts[0])
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("迁移文件名版本号无效: %s", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("迁移版本重复 %d: %s 与 %s", v, prev, e.Name())
		}
		seen[v] = e.Name()

		data, err := schemaFS.ReadFile("schema/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", e.Name(), err)
		}
		out = append(out, Migration{Version: v, Name: parts[1], SQL: string(data)})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// LatestVersion 返回内嵌迁移的最大版本。
func LatestVersion() (int, error) {
	ms, err := LoadMigrations()
	if err != nil {
		return 0, err
	}
	if len(ms) == 0 {
		return 0, fmt.Errorf("没有可用的迁移")
	}
	return ms[len(ms)-1].Version, nil
}

// SchemaVersion 读取数据库当前的 schema 版本（0 = 尚未迁移）。
func SchemaVersion(db *sql.DB) (int, error) {
	if _, err := db.Exec(migrationTable); err != nil {
		return 0, fmt.Errorf("创建迁移表失败: %w", err)
	}
	var v sql.NullInt64
	if err := db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("读取 schema 版本失败: %w", err)
	}
	if !v.Valid {
		return 0, nil
	}
	return int(v.Int64), nil
}

// Migrate 把数据库升级到内嵌迁移的最新版本，返回本次应用的迁移数。
//
// 三条硬性行为（ADR-008）：
//  1. 每个迁移在**单独事务**内执行，失败整体回滚，不留半迁移状态。
//  2. 数据库版本高于程序时**拒绝启动**，不尝试降级。
//  3. 已应用的版本跳过，重复调用安全。
func Migrate(db *sql.DB) (int, error) {
	ms, err := LoadMigrations()
	if err != nil {
		return 0, err
	}
	return MigrateWith(db, ms)
}

// MigrateWith 允许注入迁移集合，供测试构造失败场景。
func MigrateWith(db *sql.DB, ms []Migration) (int, error) {
	if _, err := db.Exec(migrationTable); err != nil {
		return 0, fmt.Errorf("创建迁移表失败: %w", err)
	}

	current, err := SchemaVersion(db)
	if err != nil {
		return 0, err
	}

	latest := 0
	if len(ms) > 0 {
		latest = ms[len(ms)-1].Version
	}
	if current > latest {
		// 不降级、不忽略：这通常意味着用户用旧版程序打开了新版数据库。
		return 0, fmt.Errorf(
			"数据库 schema 版本 %d 高于本程序支持的 %d；请升级程序，不要删除数据库", current, latest)
	}

	applied := 0
	for _, m := range ms {
		if m.Version <= current {
			continue
		}
		if err := applyOne(db, m); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

// applyOne 在单事务内执行一个迁移并登记版本。
func applyOne(db *sql.DB, m Migration) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("迁移 %04d 开启事务失败: %w", m.Version, err)
	}
	// 任一步失败都回滚；成功提交后 Rollback 是无害的空操作。
	defer tx.Rollback()

	for i, stmt := range SplitStatements(m.SQL) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("迁移 %04d_%s 第 %d 条语句失败: %w", m.Version, m.Name, i+1, err)
		}
	}
	if _, err := tx.Exec(
		`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		m.Version, nowUTC(),
	); err != nil {
		return fmt.Errorf("登记迁移 %04d 失败: %w", m.Version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("迁移 %04d 提交失败: %w", m.Version, err)
	}
	return nil
}

// SplitStatements 把 SQL 脚本拆成单条语句。
//
// 只做我们自己的迁移文件需要的程度：跳过 `--` 注释行，按分号切分，丢弃空白。
// 不处理字符串字面量里的分号——迁移文件里不写那种东西，如果将来要写，
// 应当改用更严格的解析器，而不是在这里打补丁。
func SplitStatements(script string) []string {
	var out []string
	var cur strings.Builder

	flush := func() {
		s := strings.TrimSpace(cur.String())
		if s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}

	for _, line := range strings.Split(script, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		cur.WriteString(line)
		cur.WriteString("\n")
		if strings.HasSuffix(trimmed, ";") {
			flush()
		}
	}
	flush()
	return out
}
