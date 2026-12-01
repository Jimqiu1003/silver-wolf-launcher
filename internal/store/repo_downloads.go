package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Download 是一条下载任务记录。
//
// 谁写它：只有 internal/downloads 的队列。界面通过队列的视图读，不直接改。
//
// 两个 `NOT NULL` 不是格式洁癖，是产品约束：
//   - expected_sha256 为空 = 没有可校验的目标，任务根本不允许开始（沿用 R6）
//   - state 为空 = 重启后无法判断该继续还是重来
//
// VerifyState 的取值见下面的常量；空字符串表示「从未校验」。
type Download struct {
	ID             string
	GameID         string
	URL            string
	AssetName      string
	DestPath       string // 最终文件路径（不是目录）
	ExpectedSHA256 string
	SizeBytes      int64 // 0 = 服务端未声明
	ReceivedBytes  int64
	State          string
	Attempts       int
	LastError      string
	ETag           string
	LastModified   string
	VerifyState    string
	CreatedAt      string
	UpdatedAt      string
}

// 校验状态。与 downloads 包的常量同名同值，但这里不 import 它：
// store 是底层，不能反过来依赖业务包（ADR-008 规则 9）。
const (
	VerifyNone     = ""
	VerifyPending  = "pending"
	VerifyOK       = "ok"
	VerifyMismatch = "mismatch"
)

// InsertDownload 新建一条下载任务。
//
// 缺 ID / URL / state 都属于调用方 bug，返回 ErrInvalid 而不是写半行。
func (r *Repository) InsertDownload(d Download) error {
	if strings.TrimSpace(d.ID) == "" {
		return fmt.Errorf("%w: 下载任务 ID 不能为空", ErrInvalid)
	}
	if strings.TrimSpace(d.URL) == "" {
		return fmt.Errorf("%w: 下载任务 %s 缺少地址", ErrInvalid, d.ID)
	}
	if strings.TrimSpace(d.State) == "" {
		return fmt.Errorf("%w: 下载任务 %s 缺少状态", ErrInvalid, d.ID)
	}
	// NOT NULL 的列在这里就先拦下：等 SQLite 报约束错误时，
	// 消息里只有列名，看不出是哪一步漏了。
	if strings.TrimSpace(d.ExpectedSHA256) == "" {
		return fmt.Errorf("%w: 下载任务 %s 没有 expected_sha256，不允许开始", ErrInvalid, d.ID)
	}
	if strings.TrimSpace(d.AssetName) == "" {
		return fmt.Errorf("%w: 下载任务 %s 缺少资产名", ErrInvalid, d.ID)
	}

	now := nowUTC()
	var gameArg any
	if strings.TrimSpace(d.GameID) != "" {
		gameArg = d.GameID
	}
	var sizeArg any
	if d.SizeBytes > 0 {
		sizeArg = d.SizeBytes
	}

	_, err := r.db.Exec(`
		INSERT INTO downloads
			(id, game_id, url, asset_name, dest_path, expected_sha256,
			 size_bytes, received_bytes, state, attempts, last_error,
			 etag, last_modified, verify_state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, gameArg, d.URL, d.AssetName, d.DestPath, strings.ToLower(d.ExpectedSHA256),
		sizeArg, d.ReceivedBytes, d.State, d.Attempts, nullIfEmpty(d.LastError),
		nullIfEmpty(d.ETag), nullIfEmpty(d.LastModified), nullIfEmpty(d.VerifyState),
		firstNonEmpty(d.CreatedAt, now), firstNonEmpty(d.UpdatedAt, now))
	return wrapErr(err, "创建下载任务失败")
}

const downloadColumns = `id, COALESCE(game_id,''), url, asset_name, dest_path,
	expected_sha256, COALESCE(size_bytes,0), received_bytes, state, attempts,
	COALESCE(last_error,''), COALESCE(etag,''), COALESCE(last_modified,''),
	COALESCE(verify_state,''), created_at, updated_at`

func scanDownload(s interface {
	Scan(dest ...any) error
}) (Download, error) {
	var d Download
	err := s.Scan(&d.ID, &d.GameID, &d.URL, &d.AssetName, &d.DestPath,
		&d.ExpectedSHA256, &d.SizeBytes, &d.ReceivedBytes, &d.State, &d.Attempts,
		&d.LastError, &d.ETag, &d.LastModified, &d.VerifyState, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

// GetDownload 按 ID 取一条下载任务。
func (r *Repository) GetDownload(id string) (Download, error) {
	row := r.db.QueryRow(`SELECT `+downloadColumns+` FROM downloads WHERE id = ?`, id)
	d, err := scanDownload(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Download{}, fmt.Errorf("%w: 下载任务 %s", ErrNotFound, id)
	}
	if err != nil {
		return Download{}, wrapErr(err, "读取下载任务失败")
	}
	return d, nil
}

// ListDownloads 按创建时间列出下载任务；states 为空表示不筛选。
//
// 顺序固定为倒序（最新的在前）：界面是「下载与任务」中心，
// 用户先看到的是刚发生的事。
func (r *Repository) ListDownloads(states ...string) ([]Download, error) {
	q := `SELECT ` + downloadColumns + ` FROM downloads`
	args := make([]any, 0, len(states))
	if len(states) > 0 {
		q += ` WHERE state IN (` + placeholders(len(states)) + `)`
		for _, s := range states {
			args = append(args, s)
		}
	}
	q += ` ORDER BY created_at DESC, rowid DESC`

	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, wrapErr(err, "读取下载列表失败")
	}
	defer rows.Close()

	var out []Download
	for rows.Next() {
		d, err := scanDownload(rows)
		if err != nil {
			return nil, wrapErr(err, "扫描下载任务失败")
		}
		out = append(out, d)
	}
	return out, wrapErr(rows.Err(), "遍历下载列表失败")
}

// ListResumableDownloads 返回重启后需要接手的任务。
//
// 「未完成」不是"最近改过的"，而是这三个显式状态：queued / running / paused。
// running 出现在这里说明上次进程在下载中途退出——那正是要恢复的情形。
func (r *Repository) ListResumableDownloads() ([]Download, error) {
	return r.ListDownloads("queued", "running", "paused")
}

// UpdateDownloadProgress 记录已下载字节。
//
// 只动这一列：进度每秒可能写几次，顺带改 updated_at 会让"最后变化时间"
// 变成"最后心跳时间"，恢复时反而看不出任务是什么时候真停下的。
func (r *Repository) UpdateDownloadProgress(id string, received int64) error {
	if received < 0 {
		return fmt.Errorf("%w: 已下载字节不能为负（%d）", ErrInvalid, received)
	}
	res, err := r.db.Exec(
		`UPDATE downloads SET received_bytes = ? WHERE id = ?`, received, id)
	if err != nil {
		return wrapErr(err, "更新下载进度失败")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 下载任务 %s", ErrNotFound, id)
	}
	return nil
}

// SetDownloadState 写状态、错误与尝试次数。
func (r *Repository) SetDownloadState(id, state, lastError string, attempts int) error {
	if strings.TrimSpace(state) == "" {
		return fmt.Errorf("%w: 状态不能为空", ErrInvalid)
	}
	res, err := r.db.Exec(`
		UPDATE downloads SET state = ?, last_error = ?, attempts = ?, updated_at = ?
		WHERE id = ?`,
		state, nullIfEmpty(lastError), attempts, nowUTC(), id)
	if err != nil {
		return wrapErr(err, "更新下载状态失败")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 下载任务 %s", ErrNotFound, id)
	}
	return nil
}

// SetDownloadRemote 记录服务端的大小与版本标识，用于断点续传。
//
// 三个参数都可能缺：分块传输没有 Content-Length，服务端也可能不给 ETag。
// 缺的那一项保持原值——被后续一次"信息更少"的响应抹掉，会让续传直接失去依据。
func (r *Repository) SetDownloadRemote(id string, sizeBytes int64, etag, lastModified string) error {
	if sizeBytes < 0 {
		return fmt.Errorf("%w: 资产大小不能为负（%d）", ErrInvalid, sizeBytes)
	}
	res, err := r.db.Exec(`
		UPDATE downloads SET
			size_bytes    = CASE WHEN ? > 0 THEN ? ELSE size_bytes END,
			etag          = COALESCE(NULLIF(?, ''), etag),
			last_modified = COALESCE(NULLIF(?, ''), last_modified),
			updated_at    = ?
		WHERE id = ?`,
		sizeBytes, sizeBytes, etag, lastModified, nowUTC(), id)
	if err != nil {
		return wrapErr(err, "记录续传信息失败")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 下载任务 %s", ErrNotFound, id)
	}
	return nil
}

// SetDownloadVerify 写校验状态（VerifyNone / VerifyPending / VerifyOK / VerifyMismatch）。
func (r *Repository) SetDownloadVerify(id, verify string) error {
	res, err := r.db.Exec(`
		UPDATE downloads SET verify_state = ?, updated_at = ? WHERE id = ?`,
		nullIfEmpty(verify), nowUTC(), id)
	if err != nil {
		return wrapErr(err, "更新校验状态失败")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 下载任务 %s", ErrNotFound, id)
	}
	return nil
}

// placeholders 生成 "?, ?, ?"。
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// newRowID 生成本地表的主键。
//
// 不用自增整数：下载任务 ID 会出现在目录名（downloads\<taskID>\）与界面里，
// 需要在跨库导入、重装之后仍然唯一，且不能靠"查最大值"来决定。
func newRowID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand 失败在 Windows 上意味着系统级问题；
		// 退回纳秒时间戳，宁可可能重复也不要在这里 panic。
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}
