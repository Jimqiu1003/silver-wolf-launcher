package store

import (
	"fmt"
	"strings"
)

// Operation 是一条操作历史。
//
// operations 表在 0001 就建好了，但 0.9.0 之前从未写入过（空转）。
// U5 起由应用层在下载任务的开始/完成/失败时写入，界面「下载与任务」
// 中心与排障都读它。
//
// 设计上刻意是**追加**的：不更新、不删除。历史的价值在于"发生过"，
// 允许改写就等于允许篡改证据。
type Operation struct {
	ID        string
	Kind      string
	GameID    string
	Detail    string
	Result    string
	CreatedAt string
}

// 操作结果的取值。只有两种：成功与失败。
//
// 不做 "partial"：一条历史描述的是"这件事做没做成"，
// 中间态属于任务（tasks 表），不属于历史。
const (
	OperationOK     = "ok"
	OperationFailed = "failed"
)

// 操作类型的推荐前缀。调用方可以自由拼（如 download.start），
// 常量只保证最常用的几个拼写一致。
const (
	OperationKindDownloadStart = "download.start"
	OperationKindDownloadDone  = "download.done"
	OperationKindDownloadFail  = "download.failed"
)

// RecordOperation 追加一条操作历史。
//
// kind 必填：没有类型的记录在列表里无法分组，等于噪音。
// gameID / detail 可为空（全局操作、无需细说）。
func (r *Repository) RecordOperation(kind, gameID, detail, result string) error {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return fmt.Errorf("%w: 操作类型不能为空", ErrInvalid)
	}
	if strings.TrimSpace(result) == "" {
		result = OperationOK
	}
	_, err := r.db.Exec(`
		INSERT INTO operations (id, kind, game_id, detail, result, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		newRowID("op"), kind, nullIfEmpty(gameID), nullIfEmpty(detail), result, nowUTC())
	return wrapErr(err, "写入操作历史失败")
}

// ListOperations 按时间倒序返回最近的操作历史。
//
// limit 默认 50、上限 500：界面一次只展示一屏，而"全部历史"会随使用无界增长，
// 让它有上限是这一层唯一能做的保护。超上限按上限截断而不是报错——
// 调用方要的是"最近的"，不是"精确的第 N 条"。
func (r *Repository) ListOperations(limit int) ([]Operation, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := r.db.Query(`
		SELECT id, kind, COALESCE(game_id,''), COALESCE(detail,''),
		       COALESCE(result,''), created_at
		FROM operations ORDER BY created_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, wrapErr(err, "读取操作历史失败")
	}
	defer rows.Close()

	out := make([]Operation, 0, limit)
	for rows.Next() {
		var o Operation
		if err := rows.Scan(&o.ID, &o.Kind, &o.GameID, &o.Detail, &o.Result, &o.CreatedAt); err != nil {
			return nil, wrapErr(err, "扫描操作历史失败")
		}
		out = append(out, o)
	}
	return out, wrapErr(rows.Err(), "遍历操作历史失败")
}
