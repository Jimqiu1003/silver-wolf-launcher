package artwork

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useTempRoot 把素材目录指到临时目录。
//
// 每个用例都必须调用：默认 Root 会写到真实的
// %AppData%\SilverWolfLauncher\artwork\，测试不能碰用户的数据目录。
func useTempRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	prev := Root
	Root = func() (string, error) { return dir, nil }
	t.Cleanup(func() { Root = prev })
	return dir
}

// pngBytes 生成一张真 PNG（程序生成，不放真实图片进仓库）。
func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func writeFile(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("写 %s 失败: %v", path, err)
	}
	return path
}

func TestParseKind(t *testing.T) {
	cases := map[string]Kind{
		"hero":   KindHero,
		" CARD ": KindCard,
	}
	for in, want := range cases {
		got, err := ParseKind(in)
		if err != nil {
			t.Fatalf("%q 应可解析: %v", in, err)
		}
		if got != want {
			t.Fatalf("%q → %q，期望 %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "banner", "HERO_CARD"} {
		if _, err := ParseKind(bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q 应返回 ErrInvalid，实际 %v", bad, err)
		}
	}
}

// 内置图必须是「同游戏同色、同游戏同图」：每次调用完全一致。
func TestBuiltinIsStable(t *testing.T) {
	first, err := Builtin("hsr", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Builtin("hsr", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	if first.DataURI != second.DataURI {
		t.Fatal("同一游戏的两次生成结果不一致：配色或布局不稳定")
	}
	if first.Width != 1280 || first.Height != 720 {
		t.Fatalf("Hero 尺寸应为 1280×720，实际 %d×%d", first.Width, first.Height)
	}
	card, err := Builtin("hsr", KindCard)
	if err != nil {
		t.Fatal(err)
	}
	if card.Width != 600 || card.Height != 800 {
		t.Fatalf("卡片尺寸应为 600×800，实际 %d×%d", card.Width, card.Height)
	}
	if card.Source != SourceBuiltin || card.Path != "" {
		t.Fatalf("内置图不该有磁盘路径: %+v", card)
	}
}

// data URI 必须能被解回一段 SVG，且含游戏缩写。
func TestBuiltinDataURIIsInlineSVG(t *testing.T) {
	a, err := Builtin("hsr", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "data:image/svg+xml;base64,"
	if !strings.HasPrefix(a.DataURI, prefix) {
		t.Fatalf("data URI 前缀不对: %.40s", a.DataURI)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(a.DataURI, prefix))
	if err != nil {
		t.Fatalf("data URI 不是合法 base64: %v", err)
	}
	svg := string(raw)
	if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("不是完整 SVG: %.80s", svg)
	}
	if !strings.Contains(svg, ">HSR<") {
		t.Fatalf("应含游戏缩写 HSR: %.200s", svg)
	}
	// 版权红线：内置图里不能出现位图引用，只有我们自己画的矢量图元。
	for _, forbidden := range []string{"<image", "href=", "data:image/png"} {
		if strings.Contains(svg, forbidden) {
			t.Fatalf("内置图不该包含 %q", forbidden)
		}
	}
}

// 同一游戏的两类图必须同色（配色只由 gameID 决定）。
func TestBuiltinSameHueAcrossKinds(t *testing.T) {
	hero := accentOf(t, KindHero, "hsr")
	card := accentOf(t, KindCard, "hsr")
	if hero != card {
		t.Fatalf("同一游戏的 hero 用 %s、card 用 %s，配色应由 gameID 唯一决定", hero, card)
	}
}

// 不同游戏的配色/缩写不同 —— 同一套占位图不该长成一个样。
func TestLabArtworkIsSelfContained(t *testing.T) {
	for _, id := range []string{"hsr", "genshin", "zzz", "wuwa"} {
		for _, kind := range []Kind{KindHero, KindCard} {
			a, e := Builtin(id, kind)
			if e != nil {
				t.Fatal(e)
			}
			svg := decodeSVG(t, a.DataURI)
			var doc struct {
				XMLName xml.Name `xml:"svg"`
				Title   string   `xml:"title"`
			}
			if e = xml.Unmarshal([]byte(svg), &doc); e != nil || doc.Title != glyph(id) {
				t.Fatal(id, kind, e)
			}
			for _, bad := range []string{"href=", "<image", "<script", "%!", "<text"} {
				if strings.Contains(svg, bad) {
					t.Fatalf("%s %s contains %s", id, kind, bad)
				}
			}
		}
	}
}

func TestBuiltinDiffersByGame(t *testing.T) {
	a, err := Builtin("hsr", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Builtin("zzz", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	if a.DataURI == b.DataURI {
		t.Fatal("不同游戏生成了同一张图")
	}
}

// 配色必须只取自已有颜色令牌，不得出现新的十六进制值。
func TestBuiltinOnlyUsesExistingTokens(t *testing.T) {
	allowed := map[string]bool{tokenBaseBG: true, tokenSurface: true, tokenText: true}
	for _, a := range accents {
		allowed[a] = true
	}
	for _, id := range []string{"hsr", "zzz", "genshin", "wuwa", "a", "b", "c"} {
		a, err := Builtin(id, KindHero)
		if err != nil {
			t.Fatal(err)
		}
		svgs := decodeSVG(t, a.DataURI)
		for _, m := range hexColors(svgs) {
			if !allowed[m] {
				t.Fatalf("%s 的占位图用了令牌之外的颜色 %s", id, m)
			}
		}
	}
}

// 魔数优先于扩展名：文本文件改名成 .png 必须被拒。
func TestImportRejectsFakeExtension(t *testing.T) {
	useTempRoot(t)
	src := writeFile(t, filepath.Join(t.TempDir(), "fake.png"), []byte("这不是图片，只是改了扩展名"))

	_, err := Import("hsr", KindHero, src)
	if !errors.Is(err, ErrNotImage) {
		t.Fatalf("应返回 ErrNotImage，实际 %v", err)
	}
}

func TestImportRejectsOversize(t *testing.T) {
	useTempRoot(t)
	big := make([]byte, MaxBytes+1)
	copy(big, pngBytes(t, 1, 1))
	src := writeFile(t, filepath.Join(t.TempDir(), "big.png"), big)

	_, err := Import("hsr", KindHero, src)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("应返回 ErrTooLarge，实际 %v", err)
	}
}

// 正常导入：复制到素材目录、返回尺寸与 data URI、不引用源路径。
func TestImportCopiesAndDecodes(t *testing.T) {
	dir := useTempRoot(t)
	srcDir := t.TempDir()
	src := writeFile(t, filepath.Join(srcDir, "封面.png"), pngBytes(t, 7, 5))

	a, err := Import("hsr", KindHero, src)
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if a.Source != SourceUser {
		t.Fatalf("来源应为 user，实际 %q", a.Source)
	}
	if a.Path == src {
		t.Fatal("不应直接引用源路径")
	}
	if filepath.Dir(a.Path) != dir {
		t.Fatalf("应落在素材目录 %s，实际 %s", dir, a.Path)
	}
	if a.Width != 7 || a.Height != 5 {
		t.Fatalf("尺寸应为 7×5，实际 %d×%d", a.Width, a.Height)
	}
	if !strings.HasPrefix(a.DataURI, "data:image/png;base64,") {
		t.Fatalf("data URI 的媒体类型不对: %.40s", a.DataURI)
	}
	if a.UpdatedAt == "" {
		t.Fatal("用户图应带写入时间")
	}

	// 源文件被删掉之后仍然可用：这正是「不引用源路径」的意义。
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve("hsr", KindHero)
	if err != nil {
		t.Fatalf("源文件删掉后 Resolve 失败: %v", err)
	}
	if got.Source != SourceUser || got.DataURI != a.DataURI {
		t.Fatalf("源文件删掉后素材不该变: %+v", got)
	}
}

// 换格式必须清掉旧扩展名的同槽文件，否则 Resolve 会读到上一张。
func TestImportReplacesOtherExtensions(t *testing.T) {
	dir := useTempRoot(t)
	srcDir := t.TempDir()
	pngSrc := writeFile(t, filepath.Join(srcDir, "a.png"), pngBytes(t, 2, 2))
	if _, err := Import("hsr", KindCard, pngSrc); err != nil {
		t.Fatal(err)
	}

	// 第二张用 JPEG 魔数 + 足够的内容冒充（尺寸解码会失败，但格式判定要成立）。
	jpgSrc := writeFile(t, filepath.Join(srcDir, "b.jpg"),
		append([]byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00"), bytes.Repeat([]byte{0}, 64)...))
	if _, err := Import("hsr", KindCard, jpgSrc); err != nil {
		t.Fatalf("导入 JPEG 失败: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "hsr-card.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("旧 png 应被清掉，否则 Resolve 会读到旧图")
	}
	got, err := Resolve("hsr", KindCard)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got.Path, ".jpg") {
		t.Fatalf("应解析到 jpg，实际 %s", got.Path)
	}
}

// 用户图优先，Reset 之后回到内置图；Reset 是幂等的。
func TestResolvePrefersUserThenFallsBack(t *testing.T) {
	useTempRoot(t)
	src := writeFile(t, filepath.Join(t.TempDir(), "c.png"), pngBytes(t, 4, 4))
	if _, err := Import("hsr", KindHero, src); err != nil {
		t.Fatal(err)
	}

	user, err := Resolve("hsr", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	if user.Source != SourceUser {
		t.Fatalf("应优先用户图，实际 %q", user.Source)
	}

	if err := Reset("hsr", KindHero); err != nil {
		t.Fatal(err)
	}
	fallback, err := Resolve("hsr", KindHero)
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Source != SourceBuiltin {
		t.Fatalf("Reset 后应回到内置图，实际 %q", fallback.Source)
	}
	if fallback.Path != "" {
		t.Fatalf("内置图不该有路径: %q", fallback.Path)
	}
	if err := Reset("hsr", KindHero); err != nil {
		t.Fatalf("Reset 应幂等: %v", err)
	}
}

// gameID 会成为文件名前缀，路径穿越必须在这里被挡住。
func TestGameIDRejectsPathTraversal(t *testing.T) {
	dir := useTempRoot(t)
	src := writeFile(t, filepath.Join(t.TempDir(), "d.png"), pngBytes(t, 1, 1))

	for _, bad := range []string{"../evil", `..\evil`, "a/b", ".", "..", "", " hs", "hsr:x"} {
		if _, err := Import(bad, KindHero, src); !errors.Is(err, ErrInvalid) {
			t.Fatalf("gameID %q 应被拒绝，实际 %v", bad, err)
		}
		if _, err := Resolve(bad, KindHero); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Resolve(%q) 应被拒绝，实际 %v", bad, err)
		}
	}

	// 目录里不能多出任何东西（既没写文件，也没写临时文件）。
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("非法 gameID 不该产生文件: %v", entries)
	}
}

func TestBuiltinRejectsEmptyGameID(t *testing.T) {
	if _, err := Builtin("", KindHero); !errors.Is(err, ErrInvalid) {
		t.Fatalf("空 gameID 应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := Builtin("hsr", Kind("banner")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("未知 kind 应返回 ErrInvalid，实际 %v", err)
	}
}

// ── 辅助 ──────────────────────────────────────────────

func decodeSVG(t *testing.T, uri string) string {
	t.Helper()
	const prefix = "data:image/svg+xml;base64,"
	if !strings.HasPrefix(uri, prefix) {
		t.Fatalf("不是 SVG data URI: %.40s", uri)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, prefix))
	if err != nil {
		t.Fatalf("base64 解码失败: %v", err)
	}
	return string(raw)
}

// accentOf 返回该图实际使用的主色（第一个 stop-color）。
func accentOf(t *testing.T, kind Kind, gameID string) string {
	t.Helper()
	a, err := Builtin(gameID, kind)
	if err != nil {
		t.Fatal(err)
	}
	svg := decodeSVG(t, a.DataURI)
	const marker = `stop-color="`
	i := strings.Index(svg, marker)
	if i < 0 {
		t.Fatal("SVG 里没有 stop-color")
	}
	rest := svg[i+len(marker):]
	return rest[:strings.Index(rest, `"`)]
}

// hexColors 抽出 SVG 里所有 #rrggbb 字面量。
func hexColors(svg string) []string {
	var out []string
	for i := 0; i+7 <= len(svg); i++ {
		if svg[i] != '#' {
			continue
		}
		chunk := svg[i : i+7]
		ok := true
		for _, c := range chunk[1:] {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, chunk)
		}
	}
	return out
}
