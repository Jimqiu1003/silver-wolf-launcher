package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// U2-1 的验收证据：ADS-008 要求的每一项都在 CGO_ENABLED=0 下逐条证明。
//
// 这些测试存在的理由：ADR-008 冻结时**没有**验证过纯 Go 驱动。
// 如果这里失败，正确做法是回到 ADR-008 的备选方案，
// 而不是在未验证的前提下继续写业务代码。

func openTemp(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "launcher.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db, path
}

// ADR-008 要求 WAL 模式。
func TestWALModeEnabled(t *testing.T) {
	db, _ := openTemp(t)

	v, err := PragmaValue(db, "journal_mode")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(v, "wal") {
		t.Fatalf("journal_mode 应为 wal，实际 %q", v)
	}
}

// ADR-008 要求外键开启，且违反外键时插入必须失败。
func TestForeignKeysEnforced(t *testing.T) {
	db, _ := openTemp(t)

	v, err := PragmaValue(db, "foreign_keys")
	if err != nil {
		t.Fatal(err)
	}
	if v != "1" {
		t.Fatalf("foreign_keys 应为 1，实际 %q", v)
	}

	// 建一对父子表
	mustExec(t, db, `CREATE TABLE parent (id TEXT PRIMARY KEY)`)
	mustExec(t, db, `CREATE TABLE child (
		id TEXT PRIMARY KEY,
		parent_id TEXT NOT NULL REFERENCES parent(id) ON DELETE CASCADE
	)`)

	// 引用不存在的父行 → 必须失败
	_, err = db.Exec(`INSERT INTO child (id, parent_id) VALUES ('c1', 'ghost')`)
	if err == nil {
		t.Fatal("违反外键的插入应当失败")
	}

	// 正常插入 → 成功
	mustExec(t, db, `INSERT INTO parent (id) VALUES ('p1')`)
	mustExec(t, db, `INSERT INTO child (id, parent_id) VALUES ('c1', 'p1')`)

	// 级联删除
	mustExec(t, db, `DELETE FROM parent WHERE id = 'p1'`)
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM child`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("级联删除未生效，子表仍有 %d 行", n)
	}
}

// 事务必须真的能回滚：这是"不留下半安装状态"的基础。
func TestTransactionRollback(t *testing.T) {
	db, _ := openTemp(t)
	mustExec(t, db, `CREATE TABLE items (id TEXT PRIMARY KEY)`)

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO items (id) VALUES ('a')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("回滚后仍有 %d 行", n)
	}
}

// 提交的事务必须持久化（重新打开后仍能看到）。
func TestTransactionCommitPersists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "launcher.db")

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `CREATE TABLE items (id TEXT PRIMARY KEY)`)
	mustExec(t, db, `INSERT INTO items (id) VALUES ('kept')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db2, err := Open(path)
	if err != nil {
		t.Fatalf("重新打开失败: %v", err)
	}
	defer db2.Close()

	var n int
	if err := db2.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("提交的数据丢失，实际 %d 行", n)
	}
}

// 健康的库 quick_check 通过。
func TestQuickCheckOK(t *testing.T) {
	db, _ := openTemp(t)
	if err := QuickCheck(db); err != nil {
		t.Fatalf("新库应通过完整性检查: %v", err)
	}
	if err := IntegrityCheck(db); err != nil {
		t.Fatalf("新库应通过完整检查: %v", err)
	}
}

// 损坏的库必须被发现，而不是静默继续。
//
// 做法：写一个合法库 → 关闭 → 用随机字节覆盖文件头部
// （SQLite 文件头有自己的 magic，覆盖后立即不可读）。
func TestCorruptDatabaseIsDetected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.db")

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)`)
	mustExec(t, db, `INSERT INTO t (v) VALUES ('x')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	// 破坏文件头
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("NOT-A-SQLITE-FILE"), 0); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	if _, err := Open(path); err == nil {
		t.Fatal("损坏的数据库应被拒绝打开")
	}
}

// 打开时不得把已损坏的库"修复"成空库（那等于静默丢数据）。
func TestOpenDoesNotSilentlyRecreate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.db")

	db, _ := Open(path)
	mustExec(t, db, `CREATE TABLE t (id TEXT PRIMARY KEY)`)
	db.Close()

	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	// 用无效内容替换
	if err := os.WriteFile(path, []byte("garbage garbage garbage"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); err == nil {
		t.Fatal("应拒绝打开被破坏的库")
	}

	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != int64(len("garbage garbage garbage")) {
		t.Fatalf("被拒绝打开时不得改写文件（原 %d，现 %d）", before.Size(), after.Size())
	}
}

// 并发读在 WAL 下应可用（一写多读是选 WAL 的理由）。
func TestConcurrentReads(t *testing.T) {
	db, _ := openTemp(t)
	mustExec(t, db, `CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)`)
	for i := 0; i < 20; i++ {
		if _, err := db.Exec(`INSERT INTO t (v) VALUES (?)`, fmt.Sprintf("v%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var n int
			if err := db.QueryRow(`SELECT COUNT(*) FROM t`).Scan(&n); err != nil {
				errs <- err
				return
			}
			if n != 20 {
				errs <- fmt.Errorf("读到的行数 %d，期望 20", n)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// 空路径要明确报错，而不是打开一个奇怪的临时库。
func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open("  "); err == nil {
		t.Fatal("空路径应报错")
	}
}

// DSN 拼装：Windows 路径必须被正确转义（反斜杠 + 盘符冒号）。
func TestDSNHandlesWindowsPath(t *testing.T) {
	d := dsn(`D:\Some Dir\launcher.db`)
	if strings.Contains(d, `\`) {
		t.Fatalf("DSN 里不应出现反斜杠: %s", d)
	}
	if !strings.HasPrefix(d, "file:") {
		t.Fatalf("DSN 应以 file: 开头: %s", d)
	}
	if !strings.Contains(d, "_pragma=") {
		t.Fatalf("DSN 应带 pragma: %s", d)
	}
	for _, want := range []string{"foreign_keys", "journal_mode", "busy_timeout"} {
		if !strings.Contains(d, want) {
			t.Errorf("DSN 缺少 %s: %s", want, d)
		}
	}
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("执行失败 %q: %v", q, err)
	}
}

// 确保 errors 被使用（避免将来删测试时留下未用导入）
var _ = errors.Is
