package app

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/artwork"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// useTempArtworkRoot 把素材目录指到临时目录。
//
// 素材默认写真实的 %AppData%\SilverWolfLauncher\artwork\，
// 测试必须隔离，否则会覆盖用户自己的图。
func useTempArtworkRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	prev := artwork.Root
	artwork.Root = func() (string, error) { return dir, nil }
	t.Cleanup(func() { artwork.Root = prev })
	return dir
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func writeTempImage(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("写测试图片失败: %v", err)
	}
	return path
}

// 全新环境：两张图都来自内置占位图，且都能渲染。
func TestArtworkFallsBackToBuiltin(t *testing.T) {
	useTempStore(t)
	useTempArtworkRoot(t)

	l := &Launcher{}
	v := l.Artwork("")

	if v.GameID != "hsr" {
		t.Fatalf("gameID 为空时应回填当前游戏，实际 %q", v.GameID)
	}
	if !v.Hero.IsUsable() || !v.Hero.Value.IsDefault {
		t.Fatalf("Hero 应为内置图: %+v", v.Hero)
	}
	if !v.Card.IsUsable() || !v.Card.Value.IsDefault {
		t.Fatalf("卡片应为内置图: %+v", v.Card)
	}
	if v.Hero.Value.URI == v.Card.Value.URI {
		t.Fatal("Hero 与卡片应是两张不同的图（比例不同）")
	}
}

// 换图全链路：文件落地、索引入库、视图变成用户图。
func TestSetArtworkImportsAndRecords(t *testing.T) {
	r := useTempStore(t)
	dir := useTempArtworkRoot(t)
	src := writeTempImage(t, "mine.png", testPNG(t, 9, 6))

	l := &Launcher{}
	msg, err := l.SetArtwork("hsr", "hero", src)
	if err != nil {
		t.Fatalf("设置素材失败: %v", err)
	}
	if !strings.Contains(msg, "Hero") {
		t.Fatalf("返回消息应说明换了哪一类: %q", msg)
	}

	// 文件落在素材目录，而不是引用源路径。
	if _, err := os.Stat(filepath.Join(dir, "hsr-hero.png")); err != nil {
		t.Fatalf("素材未落盘: %v", err)
	}

	// 索引入库。
	rec, err := r.GetArtwork("hsr", "hero")
	if err != nil {
		t.Fatalf("素材索引未入库: %v", err)
	}
	if rec.Source != artwork.SourceUser || !strings.HasSuffix(rec.Path, "hsr-hero.png") {
		t.Fatalf("索引内容不对: %+v", rec)
	}

	// 视图立刻反映新图。
	v := l.Artwork("hsr")
	if v.Hero.Value.IsDefault {
		t.Fatal("导入后 Hero 不该还是默认图")
	}
	if v.Hero.Value.Width != 9 || v.Hero.Value.Height != 6 {
		t.Fatalf("尺寸应来自导入的图: %dx%d", v.Hero.Value.Width, v.Hero.Value.Height)
	}
	// 另一类不受影响。
	if !v.Card.Value.IsDefault {
		t.Fatal("只换了 Hero，卡片应仍是默认图")
	}
}

// Reset 回到内置图，索引跟着清掉。
func TestResetArtworkReturnsToBuiltin(t *testing.T) {
	r := useTempStore(t)
	useTempArtworkRoot(t)
	src := writeTempImage(t, "mine.png", testPNG(t, 4, 3))

	l := &Launcher{}
	if _, err := l.SetArtwork("hsr", "card", src); err != nil {
		t.Fatal(err)
	}
	msg, err := l.ResetArtwork("hsr", "card")
	if err != nil {
		t.Fatalf("恢复默认失败: %v", err)
	}
	if !strings.Contains(msg, "默认") {
		t.Fatalf("返回消息应说明已恢复默认: %q", msg)
	}
	if v := l.Artwork("hsr"); !v.Card.Value.IsDefault {
		t.Fatal("Reset 后应回到内置图")
	}
	if _, err := r.GetArtwork("hsr", "card"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("索引应被删除，实际 %v", err)
	}

	// 幂等：没有用户图时也不报错。
	if _, err := l.ResetArtwork("hsr", "card"); err != nil {
		t.Fatalf("重复 Reset 不该失败: %v", err)
	}
}

// 非图片文件必须被拒，且不能留下任何文件或索引。
func TestSetArtworkRejectsNonImage(t *testing.T) {
	r := useTempStore(t)
	dir := useTempArtworkRoot(t)
	src := writeTempImage(t, "fake.png", []byte("not an image"))

	l := &Launcher{}
	_, err := l.SetArtwork("hsr", "hero", src)
	if !errors.Is(err, artwork.ErrNotImage) {
		t.Fatalf("应返回 ErrNotImage，实际 %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("失败时不该留下文件: %v", entries)
	}
	if _, err := r.GetArtwork("hsr", "hero"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("失败时不该写索引，实际 %v", err)
	}
}

// 未登记的游戏不能设置素材：artwork.game_id 有外键，
// 这一步要在动磁盘之前拦住。
func TestSetArtworkRejectsUnknownGame(t *testing.T) {
	useTempStore(t)
	dir := useTempArtworkRoot(t)
	src := writeTempImage(t, "mine.png", testPNG(t, 2, 2))

	l := &Launcher{}
	_, err := l.SetArtwork("genshin", "hero", src)
	if err == nil {
		t.Fatal("未登记的游戏不该写入成功")
	}
	if !strings.Contains(err.Error(), "未登记") {
		t.Fatalf("错误应说明游戏未登记，实际 %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("未登记的游戏不该在磁盘留下文件: %v", entries)
	}
}

// kind 是前端传来的字符串，必须校验。
func TestArtworkRejectsUnknownKind(t *testing.T) {
	useTempStore(t)
	useTempArtworkRoot(t)

	l := &Launcher{}
	if _, err := l.SetArtwork("hsr", "banner", "whatever.png"); !errors.Is(err, artwork.ErrInvalid) {
		t.Fatalf("未知 kind 应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := l.ResetArtwork("hsr", "banner"); !errors.Is(err, artwork.ErrInvalid) {
		t.Fatalf("未知 kind 应返回 ErrInvalid，实际 %v", err)
	}
}

// 建库失败时 Artwork() 仍要给出可渲染的结果：
// 素材只依赖磁盘，数据库打不开不该让界面出空图。
func TestArtworkWorksWithoutDatabase(t *testing.T) {
	useTempArtworkRoot(t)

	prevOpen := openLauncherStore
	openLauncherStore = func() (*store.Repository, error) { return nil, errors.New("库打不开") }
	t.Cleanup(func() { openLauncherStore = prevOpen })

	l := &Launcher{}
	v := l.Artwork("hsr")
	if !v.Hero.IsUsable() || !v.Card.IsUsable() {
		t.Fatalf("数据库不可用不该影响内置图: %+v / %+v", v.Hero, v.Card)
	}
	if v.Hero.State == uiview.Error {
		t.Fatalf("不该是错误态: %s", v.Hero.Message)
	}
}
