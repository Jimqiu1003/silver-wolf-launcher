package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// 素材的元数据仓储（迁移 0003）。
//
// 这张表是**索引镜像**，不是素材的真相：图片本体在
// %AppData%\SilverWolfLauncher\artwork\ 下，由 internal/artwork 直接读磁盘。
// 这样安排的理由是「文件被删了怎么办」——以磁盘为准时，删掉文件只会回退到
// 内置图；以数据库为准时会得到一个指向空文件的路径。
//
// 因此这里的读写都是旁路性质：写入失败要让调用方知道（app 层会回滚刚落的文件），
// 但读不到不影响界面出图。

// Artwork 是一条素材元数据。
type Artwork struct {
	ID     string
	GameID string
	// Kind 是 "hero" / "card"。取值由 internal/artwork 定义，
	// store 不 import 它（底层不依赖业务包，ADR-008 规则 9），只做非空校验。
	Kind      string
	Path      string // 用户图路径；内置图为空
	Source    string // "user" / "builtin"
	UpdatedAt string
}

const artworkColumns = `id, game_id, kind, COALESCE(path,''), COALESCE(source,''), COALESCE(updated_at,'')`

// UpsertArtwork 登记或更新一条素材元数据。
//
// 键是 (game_id, kind)：同一游戏同一类素材只有一条「当前生效」的记录，
// 换图是更新而不是追加，因此不需要历史表。
func (r *Repository) UpsertArtwork(a Artwork) error {
	if strings.TrimSpace(a.GameID) == "" {
		return fmt.Errorf("%w: game_id 不能为空", ErrInvalid)
	}
	if strings.TrimSpace(a.Kind) == "" {
		return fmt.Errorf("%w: kind 不能为空", ErrInvalid)
	}
	id := a.ID
	if id == "" {
		id = a.GameID + ":" + a.Kind
	}
	_, err := r.db.Exec(`
		INSERT INTO artwork (id, game_id, kind, path, source, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(game_id, kind) DO UPDATE SET
			path       = excluded.path,
			source     = excluded.source,
			updated_at = excluded.updated_at`,
		id, a.GameID, a.Kind, nullIfEmpty(a.Path), nullIfEmpty(a.Source),
		firstNonEmpty(a.UpdatedAt, nowUTC()))
	return wrapErr(err, "写入素材元数据失败")
}

// GetArtwork 取一条素材元数据，不存在时返回 ErrNotFound。
func (r *Repository) GetArtwork(gameID, kind string) (Artwork, error) {
	var a Artwork
	err := r.db.QueryRow(`SELECT `+artworkColumns+` FROM artwork WHERE game_id = ? AND kind = ?`,
		gameID, kind).Scan(&a.ID, &a.GameID, &a.Kind, &a.Path, &a.Source, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Artwork{}, fmt.Errorf("%w: 素材 %s/%s", ErrNotFound, gameID, kind)
	}
	if err != nil {
		return Artwork{}, wrapErr(err, "读取素材元数据失败")
	}
	return a, nil
}

// ListArtwork 返回某游戏的全部素材记录，按 kind 排序。
func (r *Repository) ListArtwork(gameID string) ([]Artwork, error) {
	rows, err := r.db.Query(`SELECT `+artworkColumns+` FROM artwork WHERE game_id = ? ORDER BY kind`,
		gameID)
	if err != nil {
		return nil, wrapErr(err, "读取素材列表失败")
	}
	defer rows.Close()

	var out []Artwork
	for rows.Next() {
		var a Artwork
		if err := rows.Scan(&a.ID, &a.GameID, &a.Kind, &a.Path, &a.Source, &a.UpdatedAt); err != nil {
			return nil, wrapErr(err, "扫描素材失败")
		}
		out = append(out, a)
	}
	return out, wrapErr(rows.Err(), "遍历素材失败")
}

// DeleteArtwork 删除一条素材元数据（不动磁盘文件）。
//
// 记录不存在时返回 ErrNotFound：调用方（Reset）需要区分「本来就没有覆盖」
// 与「删除失败」，前者是正常状态。
func (r *Repository) DeleteArtwork(gameID, kind string) error {
	res, err := r.db.Exec(`DELETE FROM artwork WHERE game_id = ? AND kind = ?`, gameID, kind)
	if err != nil {
		return wrapErr(err, "删除素材元数据失败")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 素材 %s/%s", ErrNotFound, gameID, kind)
	}
	return nil
}
