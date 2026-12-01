package store

import (
	"database/sql"
	"testing"
)

// 已有数据库从 v1 升级到最新版本 —— 真实用户走的就是这条路。
//
// 子代理的迁移测试都在全新库上跑（0001 起的迁移一次建好），
// 那验证不了 "ALTER TABLE 作用在已有数据上" 这件事。
// 而真实用户的库里有下载记录、有会话数据，升级必须保数据。
func TestMigrateUpgradesExistingV1Database(t *testing.T) {
	db, _ := openTemp(t)

	all, err := LoadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	var v1Only []Migration
	for _, m := range all {
		if m.Version == 1 {
			v1Only = append(v1Only, m)
		}
	}
	if len(v1Only) != 1 {
		t.Fatalf("应有 1 个 v1 迁移，实际 %d", len(v1Only))
	}

	// 1) 先只应用到 v1，模拟老版本程序建的库
	if _, err := MigrateWith(db, v1Only); err != nil {
		t.Fatalf("应用 v1 失败: %v", err)
	}
	if v, _ := SchemaVersion(db); v != 1 {
		t.Fatalf("应为 v1，实际 %d", v)
	}

	// 2) 写入一条 v1 时代的数据
	if _, err := db.Exec(`
		INSERT INTO downloads
			(id, url, asset_name, dest_path, expected_sha256, state, created_at, updated_at)
		VALUES ('old-1', 'https://example.com/a.zip', 'a.zip', 'D:\dl\a.zip', 'abc', 'done', 't1', 't2')`,
	); err != nil {
		t.Fatalf("写入 v1 数据失败: %v", err)
	}

	// 3) 运行完整迁移（0002 及之后新增的全部迁移）
	//
	// 断言对齐内嵌迁移集而不是写死版本号：每加一个迁移就改一次的测试，
	// 迟早会在某次「顺手改一下让它过」里丢掉真正的检查。
	latest, err := LatestVersion()
	if err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(db)
	if err != nil {
		t.Fatalf("升级失败: %v", err)
	}
	if applied != latest-1 {
		t.Fatalf("应从 v1 应用 %d 个新迁移，实际 %d", latest-1, applied)
	}
	if v, _ := SchemaVersion(db); v != latest {
		t.Fatalf("升级后应为 v%d，实际 %d", latest, v)
	}

	// 4) 旧数据必须还在，且新列可读（NULL）
	var url string
	var etag, lastModified, verifyState sql.NullString
	err = db.QueryRow(`
		SELECT url, etag, last_modified, verify_state FROM downloads WHERE id = 'old-1'`).
		Scan(&url, &etag, &lastModified, &verifyState)
	if err != nil {
		t.Fatalf("旧记录读不出来: %v", err)
	}
	if url != "https://example.com/a.zip" {
		t.Fatalf("数据被改动了: %q", url)
	}
	if etag.Valid || lastModified.Valid || verifyState.Valid {
		t.Fatal("新列对历史行应为 NULL")
	}

	// 5) 新列可写
	if _, err := db.Exec(
		`UPDATE downloads SET verify_state = 'ok', etag = 'W/"x"' WHERE id = 'old-1'`); err != nil {
		t.Fatalf("新列不可写: %v", err)
	}
}

// 升级后再跑一次必须幂等。
func TestMigrateAfterUpgradeIsIdempotent(t *testing.T) {
	db, _ := openTemp(t)
	if _, err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	n, err := Migrate(db)
	if err != nil {
		t.Fatalf("重复迁移失败: %v", err)
	}
	if n != 0 {
		t.Fatalf("应应用 0 个，实际 %d", n)
	}
}
