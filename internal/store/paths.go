package store

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultDir 返回数据目录。
//
// 与 0.8.1 的配置目录保持一致（%AppData%\SilverWolfLauncher），
// 这样旧配置与新数据库在同一个地方，迁移时不必跨目录搬运。
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("定位配置目录失败: %w", err)
	}
	return filepath.Join(base, "SilverWolfLauncher"), nil
}

// DefaultPath 返回数据库文件路径。
func DefaultPath() (string, error) {
	dir, err := DefaultDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "launcher.db"), nil
}

// OpenDefault 打开默认数据库并确保 schema 已迁移。
//
// 这是应用启动时的入口：迁移在这里发生，调用方拿到的是一个可直接使用的 Repository。
func OpenDefault() (*Repository, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(path)
}

// OpenAt 打开指定路径的数据库、执行迁移、返回仓储。
func OpenAt(path string) (*Repository, error) {
	db, err := Open(path)
	if err != nil {
		return nil, err
	}
	if _, err := Migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("应用数据库迁移失败: %w", err)
	}
	return NewRepository(db), nil
}

// Backup 用 VACUUM INTO 生成一份一致的备份。
//
// 不用复制文件：WAL 模式下直接复制 .db 会漏掉未 checkpoint 的页面。
// VACUUM INTO 由 SQLite 自己保证一致性，且产物是普通库文件。
func Backup(r *Repository, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("备份目标已存在: %s（不覆盖既有备份）", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return fmt.Errorf("创建备份目录失败: %w", err)
	}
	// VACUUM INTO 的参数不能是标识符，必须作为字面量传入
	if _, err := r.db.Exec(`VACUUM INTO ?`, dest); err != nil {
		return fmt.Errorf("备份失败: %w", err)
	}
	return nil
}
