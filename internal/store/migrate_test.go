package store

import (
	"database/sql"
	"strings"
	"testing"
)

func openAndMigrate(t *testing.T) *sql.DB {
	t.Helper()
	db, _ := openTemp(t)
	if _, err := Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return db
}

// 内嵌迁移必须能解析，版本从 1 开始且连续。
func TestLoadMigrations(t *testing.T) {
	ms, err := LoadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) == 0 {
		t.Fatal("没有加载到迁移")
	}
	if ms[0].Version != 1 {
		t.Fatalf("第一个迁移应为 1，实际 %d", ms[0].Version)
	}
	for i := 1; i < len(ms); i++ {
		if ms[i].Version <= ms[i-1].Version {
			t.Fatalf("迁移版本未严格递增: %d 后是 %d", ms[i-1].Version, ms[i].Version)
		}
	}
	t.Logf("共 %d 个迁移，最新版本 %d", len(ms), ms[len(ms)-1].Version)
}

// 全新库迁移后：版本正确、关键表都在、外键有效。
func TestMigrateFreshDatabase(t *testing.T) {
	db := openAndMigrate(t)

	v, err := SchemaVersion(db)
	if err != nil {
		t.Fatal(err)
	}
	latest, _ := LatestVersion()
	if v != latest {
		t.Fatalf("迁移后版本 %d，期望 %d", v, latest)
	}

	want := []string{
		"games", "installations", "profiles", "mods",
		"components", "packages", "downloads", "tasks", "operations", "settings",
	}
	for _, tbl := range want {
		var name string
		err := db.QueryRow(
			`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name)
		if err != nil {
			t.Errorf("缺少表 %s: %v", tbl, err)
		}
	}
}

// 重复迁移必须安全（幂等），且返回 0。
func TestMigrateIsIdempotent(t *testing.T) {
	db, _ := openTemp(t)
	if _, err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	n, err := Migrate(db)
	if err != nil {
		t.Fatalf("第二次迁移应成功: %v", err)
	}
	if n != 0 {
		t.Fatalf("第二次迁移不应再应用任何迁移，实际 %d", n)
	}
}

// 数据库版本高于程序时必须拒绝，而不是降级或忽略。
func TestMigrateRejectsNewerDatabase(t *testing.T) {
	db, _ := openTemp(t)
	if _, err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	// 手工登记一个更高的版本，模拟"新版程序写的库"
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (9999, 'x')`); err != nil {
		t.Fatal(err)
	}

	_, err := Migrate(db)
	if err == nil {
		t.Fatal("数据库版本高于程序时应报错")
	}
	if !strings.Contains(err.Error(), "高于本程序支持") {
		t.Fatalf("错误信息应说明版本过高，实际: %v", err)
	}
}

// 迁移失败必须整体回滚：不留下半张表、不登记版本。
func TestMigrateFailureRollsBack(t *testing.T) {
	db, _ := openTemp(t)

	bad := []Migration{
		{Version: 1, Name: "ok", SQL: "CREATE TABLE t1 (id TEXT PRIMARY KEY);"},
		{Version: 2, Name: "bad", SQL: `CREATE TABLE t2 (id TEXT PRIMARY KEY);
			INSERT INTO nonexistent_table (x) VALUES (1);`},
	}
	applied, err := MigrateWith(db, bad)
	if err == nil {
		t.Fatal("坏迁移应报错")
	}
	if applied != 1 {
		t.Fatalf("只有第一个应成功，实际应用 %d", applied)
	}

	v, _ := SchemaVersion(db)
	if v != 1 {
		t.Fatalf("失败后版本应停在 1，实际 %d", v)
	}

	// t2 不应存在（事务回滚）
	var name string
	if err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='t2'`).Scan(&name); err == nil {
		t.Fatal("失败迁移建的表应被回滚掉")
	}
}

// ADR-010 的验收：所有游戏相关表都必须有 game_id。
func TestGameTablesHaveGameID(t *testing.T) {
	db := openAndMigrate(t)

	gameTables := []string{"installations", "profiles"}
	for _, tbl := range gameTables {
		if !columnExists(t, db, tbl, "game_id") {
			t.Errorf("%s 缺少 game_id 列（ADR-010）", tbl)
		}
	}
	// mods 通过 profile_id 间接归属，需能连回 game_id
	if !columnExists(t, db, "mods", "profile_id") {
		t.Error("mods 缺少 profile_id")
	}
}

// 部分唯一索引：同一游戏只能有一个激活 Profile。
func TestOnlyOneActiveProfilePerGame(t *testing.T) {
	db := openAndMigrate(t)

	mustExec(t, db, `INSERT INTO games (id, name, adapter_id, created_at) VALUES ('hsr','HSR','hsr','t')`)
	mustExec(t, db, `INSERT INTO profiles (id, game_id, name, is_active, created_at)
		VALUES ('p1','hsr','默认',1,'t')`)

	_, err := db.Exec(`INSERT INTO profiles (id, game_id, name, is_active, created_at)
		VALUES ('p2','hsr','第二个',1,'t')`)
	if err == nil {
		t.Fatal("同一游戏不允许两个激活 Profile")
	}

	// 非激活的可以有多个
	mustExec(t, db, `INSERT INTO profiles (id, game_id, name, is_active, created_at)
		VALUES ('p2','hsr','第二个',0,'t')`)
}

// 全局组件（game_id IS NULL）的唯一性必须成立——
// 这是普通 UNIQUE(game_id, component_key) 做不到的地方（NULL 互不相等）。
func TestGlobalComponentUniqueness(t *testing.T) {
	db := openAndMigrate(t)

	mustExec(t, db, `INSERT INTO components (id, game_id, component_key, name, kind, updated_at)
		VALUES ('c1', NULL, 'launcher', '自身', 'self', 't')`)

	_, err := db.Exec(`INSERT INTO components (id, game_id, component_key, name, kind, updated_at)
		VALUES ('c2', NULL, 'launcher', '自身2', 'self', 't')`)
	if err == nil {
		t.Fatal("全局组件 key 应唯一，重复插入失败")
	}
}

// 删除游戏级联删除其 Profile 与 MOD。
func TestCascadeDeleteGame(t *testing.T) {
	db := openAndMigrate(t)

	mustExec(t, db, `INSERT INTO games (id, name, adapter_id, created_at) VALUES ('a','A','a','t')`)
	mustExec(t, db, `INSERT INTO profiles (id, game_id, name, created_at) VALUES ('pa','a','P','t')`)
	mustExec(t, db, `INSERT INTO mods (id, profile_id, name, rel_path, installed_at)
		VALUES ('m1','pa','M','m1','t')`)

	mustExec(t, db, `DELETE FROM games WHERE id='a'`)

	for _, q := range []string{
		`SELECT COUNT(*) FROM profiles`,
		`SELECT COUNT(*) FROM mods`,
	} {
		var n int
		if err := db.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("级联删除未清空，仍有 %d 行（%s）", n, q)
		}
	}
}

// 下载的 game_id 允许为 NULL，且游戏删除时置 NULL 而不是删掉记录。
func TestDownloadSurvivesGameDeletion(t *testing.T) {
	db := openAndMigrate(t)

	mustExec(t, db, `INSERT INTO games (id, name, adapter_id, created_at) VALUES ('a','A','a','t')`)
	mustExec(t, db, `INSERT INTO downloads
		(id, game_id, url, asset_name, dest_path, expected_sha256, state, created_at, updated_at)
		VALUES ('d1','a','http://x','a.zip','p','h','queued','t','t')`)

	mustExec(t, db, `DELETE FROM games WHERE id='a'`)

	var gid sql.NullString
	if err := db.QueryRow(`SELECT game_id FROM downloads WHERE id='d1'`).Scan(&gid); err != nil {
		t.Fatalf("下载记录不应被删除: %v", err)
	}
	if gid.Valid {
		t.Fatalf("game_id 应被置为 NULL，实际 %q", gid.String)
	}
}

// SplitStatements 要能处理注释与多语句。
func TestSplitStatements(t *testing.T) {
	script := `-- 注释行
CREATE TABLE a (id TEXT);

-- 又一段注释
CREATE TABLE b (
    id TEXT,
    v  TEXT
);

INSERT INTO a (id) VALUES ('x');
`
	got := SplitStatements(script)
	if len(got) != 3 {
		t.Fatalf("应拆出 3 条语句，实际 %d: %#v", len(got), got)
	}
	if !strings.HasPrefix(got[0], "CREATE TABLE a") {
		t.Errorf("第 1 条不对: %q", got[0])
	}
	if !strings.Contains(got[1], "CREATE TABLE b") {
		t.Errorf("第 2 条不对: %q", got[1])
	}
	if !strings.HasPrefix(got[2], "INSERT INTO a") {
		t.Errorf("第 3 条不对: %q", got[2])
	}
	for _, s := range got {
		if strings.Contains(s, "--") {
			t.Errorf("语句里不应残留注释: %q", s)
		}
	}
}

func columnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatalf("读取 %s 列失败: %v", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == column {
			return true
		}
	}
	return false
}
