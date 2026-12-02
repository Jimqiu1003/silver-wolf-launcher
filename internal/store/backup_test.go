package store

import (
	"os"
	"path/filepath"
	"testing"
)

// 备份必须是一份可独立打开的完整库（VACUUM INTO，而不是复制文件）。
func TestBackupProducesUsableCopy(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")
	_ = r.SetSetting("k", "v")

	dir := t.TempDir()
	dest := filepath.Join(dir, "backup.db")

	if err := Backup(r, dest); err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("备份文件不存在: %v", err)
	}

	// 备份必须能被正常打开、迁移检查通过、数据在
	db2, err := Open(dest)
	if err != nil {
		t.Fatalf("备份文件无法打开: %v", err)
	}
	defer db2.Close()

	if err := QuickCheck(db2); err != nil {
		t.Fatalf("备份文件完整性检查失败: %v", err)
	}

	var n int
	if err := db2.QueryRow(`SELECT COUNT(*) FROM games`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("备份里游戏数 %d，期望 1", n)
	}
	if err := db2.QueryRow(`SELECT value FROM settings WHERE key='k'`).Scan(new(string)); err != nil {
		t.Fatalf("备份里设置丢失: %v", err)
	}
}

// 备份不得覆盖既有文件（避免手滑毁掉唯一一份好备份）。
func TestBackupRefusesToOverwrite(t *testing.T) {
	r := newRepo(t)

	dest := filepath.Join(t.TempDir(), "existing.db")
	if err := os.WriteFile(dest, []byte("important"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Backup(r, dest); err == nil {
		t.Fatal("目标已存在时应拒绝备份")
	}

	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "important" {
		t.Fatal("既有文件被改动了")
	}
}

// 备份后原库仍可继续写入（VACUUM INTO 不应影响源库）。
func TestBackupDoesNotDisturbSource(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")

	dest := filepath.Join(t.TempDir(), "b.db")
	if err := Backup(r, dest); err != nil {
		t.Fatal(err)
	}

	if err := r.SetSetting("after", "ok"); err != nil {
		t.Fatalf("备份后写入失败: %v", err)
	}
	if v, ok, _ := r.GetSetting("after"); !ok || v != "ok" {
		t.Fatal("备份后数据不一致")
	}
}
