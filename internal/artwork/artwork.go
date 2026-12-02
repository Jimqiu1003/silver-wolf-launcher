// Package artwork 提供游戏素材：Dashboard 的 Hero 大图与游戏库的卡片图。
//
// 版权前提（任务书 §2 红线）：程序**不内置任何游戏官方美术**。
// 「内置」指的是运行时由我们自己画出来的矢量占位图——按游戏配色生成的渐变
// 加游戏标识缩写，不含立绘、LOGO、宣传图，因此可以随程序分发。
// 用户自己上传的图片只写本地磁盘，不进仓库、不随程序分发。
//
// 存储分工（0.9.5 P3 已冻结）：
//
//	文件    %AppData%\SilverWolfLauncher\artwork\<gameID>-<kind>.<ext>
//	元数据  launcher.db 的 artwork 表（internal/store/repo_artwork.go）
//
// 本包以**磁盘**为准，库里那一行只是索引镜像：Resolve 只看文件在不在，
// 这样「用户把文件删了」不会变成一个指向空文件的 <img>，而是安静地回退到内置图。
package artwork

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // 注册 GIF 解码器，供 image.DecodeConfig 读尺寸
	_ "image/jpeg" // 同上
	_ "image/png"  // 同上
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"silver-wolf-launcher/internal/store"
)

// 素材来源。写进数据库，也决定界面上的 IsDefault。
const (
	// SourceUser 是用户上传的图。
	SourceUser = "user"
	// SourceBuiltin 是运行时生成的内置占位图。
	SourceBuiltin = "builtin"
)

// MaxBytes 是用户图的大小上限。
//
// 2 MiB 是任务书定的：素材是装饰，不该让扫描/备份变慢。
// 真要放 4K 原图，应当先出缩略图（本期不做，见报告「已知限制」）。
const MaxBytes = 2 << 20

// Kind 是素材的用途。
type Kind string

const (
	// KindHero 是 Dashboard 大图（16:9）。
	KindHero Kind = "hero"
	// KindCard 是游戏库卡片（约 3:4）。
	KindCard Kind = "card"
)

// KnownKinds 是全部合法类型，顺序固定（测试与遍历按它走）。
var KnownKinds = []Kind{KindHero, KindCard}

// Valid 报告类型是否已知。
func (k Kind) Valid() bool { return k == KindHero || k == KindCard }

// ParseKind 解析前端传来的字符串（大小写不敏感）。
func ParseKind(s string) (Kind, error) {
	k := Kind(strings.ToLower(strings.TrimSpace(s)))
	if !k.Valid() {
		return "", fmt.Errorf("%w: 未知素材类型 %q（只支持 hero / card）", ErrInvalid, s)
	}
	return k, nil
}

// size 是内置图的画布尺寸：hero 16:9，card 3:4。
func (k Kind) size() (int, int) {
	if k == KindCard {
		return 600, 800
	}
	return 1280, 720
}

// Asset 是一份可用的素材。
//
// DataURI 是给界面用的：Base64 内联比再挂一个自定义协议可靠得多——
// WebView2 里自定义 scheme 需要注册与 CSP 配合，而 data: 直接就能进 <img src>。
type Asset struct {
	GameID  string
	Kind    Kind
	Source  string // SourceUser / SourceBuiltin
	Path    string // 磁盘路径；内置图为空（不落盘）
	DataURI string // data:<mime>;base64,...
	Width   int
	Height  int
	// UpdatedAt 是用户图的写入时间；内置图留空——它每次调用现生成，
	// 没有「更新过」这回事，编一个时间戳只会误导。
	UpdatedAt string
}

// 领域错误。调用方用 errors.Is 区分，不靠字符串。
var (
	// ErrInvalid 参数不合法（gameID 含非法字符、kind 未知、路径为空）。
	ErrInvalid = errors.New("参数不合法")
	// ErrNotImage 文件头不是受支持的图片格式。
	ErrNotImage = errors.New("不是受支持的图片")
	// ErrTooLarge 超过 MaxBytes。
	ErrTooLarge = errors.New("图片超过大小上限")
)

// formats 是受支持的格式，顺序即 Resolve 的查找顺序。
//
// 只认这四种，且只认魔数：SVG **不在**其中——SVG 是活动内容（可含 script），
// 让用户上传的 SVG 进 WebView 等于开一个 XSS 口子。
var formats = []struct {
	ext  string
	mime string
}{
	{".png", "image/png"},
	{".jpg", "image/jpeg"},
	{".webp", "image/webp"},
	{".gif", "image/gif"},
}

// Root 返回素材目录。测试替换它指向 t.TempDir()。
//
// 复用 store.DefaultDir()（%AppData%\SilverWolfLauncher）而不是自己再拼一遍：
// 素材必须和 launcher.db 待在同一个数据目录里，搬家（备份、换机）时才是一件事。
var Root = func() (string, error) {
	dir, err := store.DefaultDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "artwork"), nil
}

// ── 内置占位图 ────────────────────────────────────────

// Builtin 生成内置占位图，返回可直接用于 <img src> 的 data URI。
//
// 配色由 gameID 稳定散列决定（见 builtin.go）：同一游戏在任何机器、
// 任何一次运行、任何版本都必须同色。
func Builtin(gameID string, kind Kind) (Asset, error) {
	if err := checkGameID(gameID); err != nil {
		return Asset{}, err
	}
	if !kind.Valid() {
		return Asset{}, fmt.Errorf("%w: 未知素材类型 %q", ErrInvalid, string(kind))
	}
	w, h := kind.size()
	svg := renderSVG(gameID, kind, w, h)
	return Asset{
		GameID:  gameID,
		Kind:    kind,
		Source:  SourceBuiltin,
		DataURI: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)),
		Width:   w,
		Height:  h,
	}, nil
}

// ── 用户图 ────────────────────────────────────────────

// Import 校验并复制一张用户图片到素材目录。
//
// 五条硬性行为：
//  1. **不信扩展名**，只看文件头魔数。
//  2. 先看大小再看内容：超限的文件根本不读进来。
//  3. 唯一临时名 + 原子替换：中途失败不会留下半张图（而 Resolve 只判存在，
//     半张图会被当成有效素材）。
//  4. **不从源路径引用**：源文件可能被删、被移动、被改。
//  5. 返回落盘那一份的 Base64 data URI：界面拿到的就是磁盘上的东西。
func Import(gameID string, kind Kind, srcPath string) (Asset, error) {
	if err := checkGameID(gameID); err != nil {
		return Asset{}, err
	}
	if !kind.Valid() {
		return Asset{}, fmt.Errorf("%w: 未知素材类型 %q", ErrInvalid, string(kind))
	}
	src := strings.TrimSpace(srcPath)
	if src == "" {
		return Asset{}, fmt.Errorf("%w: 源文件路径为空", ErrInvalid)
	}

	in, err := os.Open(src)
	if err != nil {
		return Asset{}, fmt.Errorf("打开源图片失败: %w", err)
	}
	defer in.Close()

	st, err := in.Stat()
	if err != nil {
		return Asset{}, fmt.Errorf("读取源图片信息失败: %w", err)
	}
	if st.IsDir() {
		return Asset{}, fmt.Errorf("%w: %s 是目录", ErrInvalid, src)
	}
	if st.Size() > MaxBytes {
		return Asset{}, fmt.Errorf("%w: %s 有 %d 字节，上限 %d 字节（2 MiB）",
			ErrTooLarge, filepath.Base(src), st.Size(), MaxBytes)
	}
	if st.Size() == 0 {
		return Asset{}, fmt.Errorf("%w: %s 是空文件", ErrNotImage, filepath.Base(src))
	}

	head := make([]byte, 16)
	n, err := io.ReadFull(in, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Asset{}, fmt.Errorf("读取源图片失败: %w", err)
	}
	ext, mime, ok := detect(head[:n])
	if !ok {
		return Asset{}, fmt.Errorf(
			"%w: %s 的文件头是 % x（只看内容不看扩展名；支持 PNG / JPEG / WebP / GIF）",
			ErrNotImage, filepath.Base(src), head[:minInt(n, 8)])
	}

	dir, err := dir()
	if err != nil {
		return Asset{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Asset{}, fmt.Errorf("创建素材目录失败: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".import-*")
	if err != nil {
		return Asset{}, fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	discard := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(head[:n]); err != nil {
		discard()
		return Asset{}, fmt.Errorf("写入素材失败: %w", err)
	}
	// 只多读一个字节就够判超限：源文件可能在 Stat 之后被换成更大的。
	copied, err := io.Copy(tmp, io.LimitReader(in, MaxBytes+1))
	if err != nil {
		discard()
		return Asset{}, fmt.Errorf("复制图片失败: %w", err)
	}
	if total := int64(n) + copied; total > MaxBytes {
		discard()
		return Asset{}, fmt.Errorf("%w: %s 在读取过程中增长到超过 %d 字节（2 MiB）",
			ErrTooLarge, filepath.Base(src), MaxBytes)
	}
	// Sync 在 Rename 之前：断电时不能出现「文件名对、内容是旧的或空的」。
	if err := tmp.Sync(); err != nil {
		discard()
		return Asset{}, fmt.Errorf("落盘素材失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return Asset{}, fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		_ = os.Remove(tmpName)
		return Asset{}, fmt.Errorf("设置素材权限失败: %w", err)
	}

	final := filepath.Join(dir, fileStem(gameID, kind)+ext)
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return Asset{}, fmt.Errorf("写入素材失败: %w", err)
	}
	// 换格式（png → jpg）时要清掉旧扩展名的同槽文件：否则 Resolve 按
	// formats 的顺序找，会读到上一次的 png，用户看到的是「换了没反应」。
	// 清理失败不作数——文件都删不掉时，报错也帮不上忙。
	for _, f := range formats {
		if f.ext == ext {
			continue
		}
		_ = os.Remove(filepath.Join(dir, fileStem(gameID, kind)+f.ext))
	}

	raw, err := os.ReadFile(final)
	if err != nil {
		return Asset{}, fmt.Errorf("读回素材失败: %w", err)
	}
	w, h := imageSize(raw)
	return Asset{
		GameID:    gameID,
		Kind:      kind,
		Source:    SourceUser,
		Path:      final,
		DataURI:   dataURI(mime, raw),
		Width:     w,
		Height:    h,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// Resolve 返回某游戏某类素材：优先用户图，没有则回退内置占位图。
func Resolve(gameID string, kind Kind) (Asset, error) {
	if err := checkGameID(gameID); err != nil {
		return Asset{}, err
	}
	if !kind.Valid() {
		return Asset{}, fmt.Errorf("%w: 未知素材类型 %q", ErrInvalid, string(kind))
	}
	a, found, err := loadUser(gameID, kind)
	if err != nil {
		return Asset{}, err
	}
	if found {
		return a, nil
	}
	return Builtin(gameID, kind)
}

// Reset 删除用户图，回到内置占位图。没有用户图时是空操作。
func Reset(gameID string, kind Kind) error {
	if err := checkGameID(gameID); err != nil {
		return err
	}
	if !kind.Valid() {
		return fmt.Errorf("%w: 未知素材类型 %q", ErrInvalid, string(kind))
	}
	dir, err := dir()
	if err != nil {
		return err
	}
	for _, f := range formats {
		if err := os.Remove(filepath.Join(dir, fileStem(gameID, kind)+f.ext)); err != nil &&
			!errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("删除素材失败: %w", err)
		}
	}
	return nil
}

// ── 内部 ──────────────────────────────────────────────

func dir() (string, error) {
	d, err := Root()
	if err != nil {
		return "", fmt.Errorf("定位素材目录失败: %w", err)
	}
	if strings.TrimSpace(d) == "" {
		return "", fmt.Errorf("%w: 素材目录为空", ErrInvalid)
	}
	return d, nil
}

func fileStem(gameID string, kind Kind) string { return gameID + "-" + string(kind) }

// checkGameID 校验会变成文件名前缀的 gameID。
//
// 放行分隔符或 `..` 就是给路径穿越开口子（`..\..\x` 会把文件写到目录外），
// 因此只允许字母、数字与 - _ .，且不接受 "." / ".." 本身。
func checkGameID(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%w: 游戏 ID 为空", ErrInvalid)
	}
	if id != strings.TrimSpace(id) {
		return fmt.Errorf("%w: 游戏 ID 含首尾空白（%q）", ErrInvalid, id)
	}
	if len(id) > 64 {
		return fmt.Errorf("%w: 游戏 ID 过长（%d 字节）", ErrInvalid, len(id))
	}
	for _, r := range id {
		safe := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if !safe {
			return fmt.Errorf("%w: 游戏 ID 只能含字母、数字、'-'、'_'、'.'（%q）", ErrInvalid, id)
		}
	}
	if id == "." || id == ".." {
		return fmt.Errorf("%w: 游戏 ID 不能是 %q", ErrInvalid, id)
	}
	return nil
}

// detect 只看文件头，返回扩展名与媒体类型。
func detect(head []byte) (ext, mime string, ok bool) {
	switch {
	case len(head) >= 4 && bytes.HasPrefix(head, []byte("\x89PNG")):
		return formats[0].ext, formats[0].mime, true
	case len(head) >= 3 && bytes.HasPrefix(head, []byte("\xFF\xD8\xFF")):
		return formats[1].ext, formats[1].mime, true
	// RIFF....WEBP：4 字节 "RIFF" + 4 字节长度 + "WEBP"
	case len(head) >= 12 && bytes.HasPrefix(head, []byte("RIFF")) &&
		bytes.Equal(head[8:12], []byte("WEBP")):
		return formats[2].ext, formats[2].mime, true
	case len(head) >= 6 &&
		(bytes.HasPrefix(head, []byte("GIF87a")) || bytes.HasPrefix(head, []byte("GIF89a"))):
		return formats[3].ext, formats[3].mime, true
	}
	return "", "", false
}

// loadUser 找用户覆盖的图。以磁盘为准，不看数据库。
func loadUser(gameID string, kind Kind) (Asset, bool, error) {
	d, err := dir()
	if err != nil {
		return Asset{}, false, err
	}
	stem := fileStem(gameID, kind)
	for _, f := range formats {
		path := filepath.Join(d, stem+f.ext)
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Asset{}, false, fmt.Errorf("读取素材失败: %w", err)
		}
		w, h := imageSize(raw)

		updated := ""
		if st, err := os.Stat(path); err == nil {
			updated = st.ModTime().UTC().Format(time.RFC3339)
		}
		return Asset{
			GameID:    gameID,
			Kind:      kind,
			Source:    SourceUser,
			Path:      path,
			DataURI:   dataURI(f.mime, raw),
			Width:     w,
			Height:    h,
			UpdatedAt: updated,
		}, true, nil
	}
	return Asset{}, false, nil
}

func dataURI(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// imageSize 读图片尺寸，读不出来就返回 0。
//
// WebP 在标准库里没有解码器（任务约束：不新增第三方依赖，golang.org/x/image
// 不引入），因此 WebP 的尺寸是 0——这是诚实的「不知道」，不是 0×0 的图。
// 界面用 data URI 交给浏览器排版，尺寸缺失不影响显示。
func imageSize(raw []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
