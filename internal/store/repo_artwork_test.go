package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// artwork 表（迁移 0003）的仓储行为。
//
// 重点不是 CRUD 本身，而是三条数据库保住的约束：
//   - game_id 外键到 games：素材不能挂在不存在的游戏上
//   - UNIQUE(game_id, kind)：一个游戏一类素材只有一条「当前生效」的记录
//   - 级联删除：删游戏时素材元数据跟着走，不留孤儿行

func openArtworkRepo(t *testing.T) (*Repository, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "launcher.db")
	r, err := OpenAt(path)
	if err != nil {
		t.Fatalf("打开临时库失败: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if err := r.UpsertGame(Game{ID: "hsr", Name: "崩坏：星穹铁道", AdapterID: "hsr"}); err != nil {
		t.Fatalf("登记游戏失败: %v", err)
	}
	return r, path
}

func TestArtworkTableExists(t *testing.T) {
	r, _ := openArtworkRepo(t)

	rows, err := r.DB().Query(`PRAGMA table_info(artwork)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		cols[name] = true
	}
	for _, want := range []string{"id", "game_id", "kind", "path", "source", "updated_at"} {
		if !cols[want] {
			t.Errorf("artwork 缺少列 %s（迁移 0003）", want)
		}
	}
}

func TestUpsertArtworkWritesAndUpdates(t *testing.T) {
	r, _ := openArtworkRepo(t)

	if err := r.UpsertArtwork(Artwork{
		GameID: "hsr", Kind: "hero", Path: `C:\art\hsr-hero.png`,
		Source: "user", UpdatedAt: "2026-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("写入失败: %v", err)
	}

	got, err := r.GetArtwork("hsr", "hero")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "hsr:hero" {
		t.Fatalf("ID 应由 (game_id, kind) 生成，实际 %q", got.ID)
	}
	if got.Path != `C:\art\hsr-hero.png` || got.Source != "user" {
		t.Fatalf("读回不一致: %+v", got)
	}

	// 同槽再写一次必须是更新，不是新增行。
	if err := r.UpsertArtwork(Artwork{
		GameID: "hsr", Kind: "hero", Path: `C:\art\new.jpg`,
		Source: "user", UpdatedAt: "2026-02-02T00:00:00Z",
	}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	list, err := r.ListArtwork("hsr")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("同 (game_id, kind) 应只有一条记录，实际 %d", len(list))
	}
	if list[0].Path != `C:\art\new.jpg` || list[0].UpdatedAt != "2026-02-02T00:00:00Z" {
		t.Fatalf("更新没生效: %+v", list[0])
	}
}

// 内置图没有文件：path 允许为空，不能让 NULL 读失败。
func TestArtworkAllowsEmptyPath(t *testing.T) {
	r, _ := openArtworkRepo(t)
	if err := r.UpsertArtwork(Artwork{GameID: "hsr", Kind: "card", Source: "builtin"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetArtwork("hsr", "card")
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != "" || got.Source != "builtin" {
		t.Fatalf("内置图记录不对: %+v", got)
	}
}

// 外键：素材不能挂在不存在的游戏上。
//
// 这是任务书特别点出的坑——artwork.game_id 有外键，
// 少了 games 里那一行，写库会在运行时报 FOREIGN KEY。
func TestUpsertArtworkRejectsUnknownGame(t *testing.T) {
	r, _ := openArtworkRepo(t)
	err := r.UpsertArtwork(Artwork{GameID: "genshin", Kind: "hero", Source: "user"})
	if err == nil {
		t.Fatal("未登记的游戏不该写入成功")
	}
	if !strings.Contains(err.Error(), "关联记录不存在") {
		t.Fatalf("错误应说明关联记录不存在，实际: %v", err)
	}
}

func TestArtworkDeleteAndCascade(t *testing.T) {
	r, _ := openArtworkRepo(t)
	for _, kind := range []string{"hero", "card"} {
		if err := r.UpsertArtwork(Artwork{GameID: "hsr", Kind: kind, Source: "user"}); err != nil {
			t.Fatal(err)
		}
	}

	if err := r.DeleteArtwork("hsr", "hero"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := r.GetArtwork("hsr", "hero"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("删除后应 ErrNotFound，实际 %v", err)
	}
	// 重复删除要能区分出来：Reset 需要它来判「本来就没有覆盖」。
	if err := r.DeleteArtwork("hsr", "hero"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复删除应 ErrNotFound，实际 %v", err)
	}

	// 删游戏 → 素材行级联消失。
	if _, err := r.DB().Exec(`DELETE FROM games WHERE id = 'hsr'`); err != nil {
		t.Fatal(err)
	}
	if list, err := r.ListArtwork("hsr"); err != nil {
		t.Fatal(err)
	} else if len(list) != 0 {
		t.Fatalf("游戏删除后素材应级联清理，实际 %d 条", len(list))
	}
}

func TestUpsertArtworkValidatesArgs(t *testing.T) {
	r, _ := openArtworkRepo(t)
	for _, a := range []Artwork{
		{Kind: "hero"},
		{GameID: "hsr"},
		{GameID: "  ", Kind: "hero"},
	} {
		if err := r.UpsertArtwork(a); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v 应返回 ErrInvalid，实际 %v", a, err)
		}
	}
}
