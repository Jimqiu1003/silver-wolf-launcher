// Package store 是结构化状态的唯一入口。
//
// 决策依据：docs/adr/ADR-008-storage.md
//
// 本文件只负责「把数据库打开到可用状态」这一件事：
// 建目录、设置 pragma、做完整性检查。表结构与迁移在 migrate.go（U2-2）。
package store

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 纯 Go 驱动，CGO_ENABLED=0 可构建
)

// DriverName 是注册到 database/sql 的驱动名。
const DriverName = "sqlite"

// nowUTC 统一时间戳格式。
//
// 全库时间一律 UTC RFC3339 文本：本地时间会让"同一台机器换时区"变成数据不一致，
// 而 SQLite 没有原生时间类型，格式必须由代码保证一致。
func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// pragmas 是每次打开都必须生效的连接级设置。
//
// 都写成 DSN 参数而不是打开后执行 SET：连接池里的每条连接都要带上，
// 打开后执行单条 PRAGMA 只作用于当时那条连接。
var pragmas = []string{
	// WAL：允许一写多读，避免读操作阻塞写事务
	"journal_mode(WAL)",
	// 外键：ADR-008 的硬性要求，关系由数据库保证而不是代码约定
	"foreign_keys(1)",
	// 忙等待：并发写冲突时等待而不是立刻失败
	"busy_timeout(5000)",
	// NORMAL：WAL 下的常用折中，崩溃不会损坏数据库
	"synchronous(NORMAL)",
}

// Open 打开（必要时创建）数据库并校验可用性。
//
// 返回的错误分两类，调用方应当区分处理：
//   - 打开失败：路径不可写、驱动问题 —— 属于环境故障
//   - 完整性检查失败：数据库损坏 —— 属于数据故障，必须提示恢复而不是重建
func Open(path string) (*sql.DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("打开数据库失败: 路径为空")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据库目录失败: %w", err)
	}

	db, err := sql.Open(DriverName, dsn(path))
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}

	// SQLite 的写入是单写者模型：限制连接数可以避免自己和自己抢锁。
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	// 打开即校验：损坏的库要在这里暴露，而不是等到写坏数据之后。
	if err := QuickCheck(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// dsn 拼出带 pragma 的连接串。
//
// 路径必须做 URL 转义：Windows 路径含反斜杠与盘符冒号，
// 直接拼进 file: URI 会被解析错（这是 SQLite URI 的常见坑）。
func dsn(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	// Windows 路径转成 file URI 需要正斜杠
	slash := filepath.ToSlash(abs)

	// 必须先补一个前导斜杠，否则 url.URL 会生成 file://C:/...
	// 而 SQLite 会把 `C:` 当成 URI 的 authority 并报 "invalid uri authority: C:"。
	// 补上之后是 file:///C:/...，这才是合法的绝对路径形式。
	// 实测记录：Path 不带前导斜杠 → file://C:/Users/...（错）；
	//          Path 带前导斜杠 → file:///C:/Users/...（对）。
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	u := url.URL{Scheme: "file", Path: slash}

	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// QuickCheck 执行 SQLite 的完整性检查。
//
// 用 quick_check 而不是 integrity_check：后者在大型库上很慢，
// 而 quick_check 已能发现绝大多数结构性损坏。
func QuickCheck(db *sql.DB) error {
	var result string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&result); err != nil {
		return fmt.Errorf("完整性检查失败: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("数据库损坏（quick_check 返回 %q）；请从备份恢复，不要删除数据库文件", result)
	}
	return nil
}

// IntegrityCheck 是完整检查，供诊断命令使用（比 quick_check 慢）。
func IntegrityCheck(db *sql.DB) error {
	rows, err := db.Query("PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("完整性检查失败: %w", err)
	}
	defer rows.Close()

	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("数据库存在 %d 处问题: %s", len(problems), strings.Join(problems, "; "))
	}
	return nil
}

// PragmaValue 读取单个 pragma 的当前值，供测试与诊断使用。
func PragmaValue(db *sql.DB, name string) (string, error) {
	var v string
	if err := db.QueryRow("PRAGMA " + name).Scan(&v); err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", name, err)
	}
	return v, nil
}
