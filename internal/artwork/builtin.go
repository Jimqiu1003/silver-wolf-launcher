package artwork

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// 内置占位图：**我们自己画的**矢量图，不含任何游戏官方美术。
//
// 总览使用右侧星球构图，左侧为标题和操作区留白。
// 它不会伪装成官方素材，也不会因为"看起来像封面"而被误认为可分发的美术图。
//
// 配色纪律：只用 design system（frontend/src/styles/tokens.css）里已冻结的
// 颜色令牌，不新增色相、不新增十六进制值。柔和变体靠 stop-opacity 合成，
// 与 tokens.css 里 border/soft 的派生方式一致（基础色 + alpha）。

// accents 是允许使用的全部色相，每一项对应一个已冻结的令牌。
var accents = []string{
	"#8174e8", // --color-brand 品牌紫
	"#55c99a", // --color-success 成功
	"#e9b65d", // --color-warning 警告
	"#e56b78", // --color-danger 危险
}

const (
	tokenBaseBG  = "#181b25" // --color-base-bg
	tokenSurface = "#222634" // --color-surface
	tokenText    = "#f3f4fa" // --color-text
	// fontStack 与 tokens.css 的 --font-ui 同一个回退顺序，只是去掉引号
	// 以便安全写进 SVG 属性（多词族名在 CSS 里允许不加引号）。
	fontStack = "Inter, Segoe UI, Microsoft YaHei UI, system-ui, sans-serif"
)

// gradientVectors 是渐变方向，避免同一色相的两张图长得一模一样。
var gradientVectors = [][4]string{
	{"0", "0", "1", "1"},
	{"0", "1", "1", "0"},
	{"0", "0", "0", "1"},
}

// renderSVG 画出占位图。
//
// 入参 gameID 已经过 checkGameID 校验（只含字母数字与 -_.），glyph 再筛一遍，
// 因此这里不需要 XML 转义：写进文档的字符集被限制在 [A-Z0-9?]。
func renderSVG(gameID string, kind Kind, w, h int) string {
	if gameID == "genshin" || gameID == "zzz" || gameID == "wuwa" {
		return labCover(gameID, kind, w, h)
	}
	accent := accents[pick("hue:"+gameID, len(accents))]
	if gameID == "hsr" {
		accent = accents[0]
	}
	if kind == KindHero || gameID == "hsr" {
		return orbitCover(glyph(gameID), accent, kind, w, h)
	}
	vec := gradientVectors[pick("vec:"+gameID, len(gradientVectors))]
	base := tokenBaseBG
	if pick("tone:"+gameID, 2) == 1 {
		base = tokenSurface
	}

	label := glyph(gameID)
	// 字号跟着短边走：hero(1280×720) 用短边，card(600×800) 用宽边，
	// 两种比例的观感才一致（否则卡片里的字会顶到边）。
	edge := w
	if h < edge {
		edge = h
	}
	fontSize := edge / 3
	// 字距会追加在**每个**字形之后（包括最后一个），text-anchor="middle"
	// 是按含末尾间距的宽度居中的，因此字形整体左偏半个字距。
	// 给 x 补回来，否则大字看起来没对齐。
	tracking := fontSize / 20

	var b strings.Builder
	fmt.Fprintf(&b,
		`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		w, h, w, h, label)
	fmt.Fprintf(&b, `<defs><linearGradient id="g" x1="%s" y1="%s" x2="%s" y2="%s">`,
		vec[0], vec[1], vec[2], vec[3])
	fmt.Fprintf(&b, `<stop offset="0" stop-color="%s" stop-opacity="0.40"/>`, accent)
	fmt.Fprintf(&b, `<stop offset="1" stop-color="%s" stop-opacity="0.06"/>`, accent)
	b.WriteString(`</linearGradient></defs>`)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s"/>`, w, h, base)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="url(#g)"/>`, w, h)
	fmt.Fprintf(&b,
		`<rect x="0.5" y="0.5" width="%d" height="%d" fill="none" stroke="%s" stroke-opacity="0.08"/>`,
		w-1, h-1, tokenText)
	fmt.Fprintf(&b,
		`<text x="%d" y="%d" text-anchor="middle" dominant-baseline="central" font-family="%s" font-size="%d" font-weight="600" letter-spacing="%d" fill="%s" fill-opacity="0.92">%s</text>`,
		w/2+tracking/2, h/2, fontStack, fontSize, tracking, tokenText, label)
	b.WriteString(`</svg>`)
	return b.String()
}

// glyph 取游戏标识的缩写（最多 3 个字符，大写）。
//
// 刻意不读游戏中文名：素材包不该依赖 adapters，而 gameID 是数据模型里
// 已冻结的稳定标识（如 "hsr"），用它不会因为改名而变。
func glyph(gameID string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(gameID) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			if b.Len() >= 3 {
				break
			}
		}
	}
	if b.Len() == 0 {
		return "?"
	}
	return b.String()
}

// pick 用 FNV-1a 把 key 稳定映射到 [0, n)。
//
// 为什么是散列而不是随机数：同一 gameID 在任何机器、任何一次运行、
// 任何版本都必须落到同一个色相，否则用户每次开程序看到的颜色都在变。
// FNV-1a 的算法由标准库固定，不受 map 遍历顺序与 Go 版本影响。
//
// 三个不同的 key 前缀（hue/vec/tone）让三个维度互不相关：
// 低比特直接复用同一个散列会让「色相索引」和「方向索引」同步变化，
// 四种色相 × 三种方向就退化成四种外观。
func pick(key string, n int) int {
	if n <= 0 {
		return 0
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum64() % uint64(n))
}

// orbitCover 的焦点在横向 74%、纵向 40% 处，适配桌面窗口的宽屏裁切。
func orbitCover(label, accent string, kind Kind, w, h int) string {
	view := "0 0 1280 720"
	if kind == KindCard {
		// 游戏库对竖版素材做居中宽屏裁切，保持星球和轨道在卡片中心。
		view = "600 -178 690 920"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="%s" role="img">
<title>%s</title><defs>
<radialGradient id="sky" cx=".72" cy=".38" r=".56">
<stop stop-color="%s"/><stop offset="1" stop-color="%s"/></radialGradient>
<radialGradient id="sphere" cx=".67" cy=".73" r=".78">
<stop stop-color="%s"/><stop offset=".6" stop-color="%s"/>
<stop offset=".91" stop-color="%s"/><stop offset=".99" stop-color="%s"/></radialGradient>
<linearGradient id="ring"><stop stop-color="%s" stop-opacity=".08"/>
<stop offset=".48" stop-color="%s"/><stop offset="1" stop-color="%s" stop-opacity=".3"/></linearGradient>
</defs>`, w, h, view, label, accent, tokenBaseBG, tokenBaseBG, tokenSurface, accent, tokenText, accent, tokenText, accent)
	if kind == KindCard {
		b.WriteString(`<rect x="600" y="-178" width="690" height="920" fill="url(#sky)"/>`)
	} else {
		b.WriteString(`<path fill="url(#sky)" d="M0 0h1280v720H0z"/>`)
	}
	fmt.Fprintf(&b, `<g fill="%s">`, tokenText)
	// 固定序列让启动与切换时的星空位置一致。
	for i := 1; i <= 170; i++ {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%.1f" opacity=".%d"/>`,
			(i*389+i*i*31)%1280, (i*67+i*i*17)%719, 0.5+float64(i%6)*0.26, 1+i%9)
	}
	b.WriteString(`<path d="M683 185l3 13 13 3-13 3-3 13-3-13-13-3 13-3zM1150 294l2 10 10 2-10 2-2 10-2-10-10-2 10-2z"/>
</g><g transform="translate(945 282) rotate(-19)" fill="none" stroke="url(#ring)">
<ellipse rx="460" ry="180" stroke-opacity=".45"/>
<ellipse rx="495" ry="184" stroke-opacity=".2"/>
<ellipse rx="328" ry="62" stroke-width="9" stroke-opacity=".5"/>
<ellipse rx="350" ry="68"/>
<circle r="138" fill="url(#sphere)" stroke-width="1.2"/>
<path d="M-328 0a328 62 0 0 0 656 0" stroke-width="9" stroke-opacity=".85"/>
<path d="M-350 0a350 68 0 0 0 700 0M-304 0a304 55 0 0 0 608 0"/>
<circle cx="-218" cy="-100" r="19" fill="url(#sphere)"/>
<circle cx="237" cy="102" r="9" fill="url(#sphere)"/>
</g></svg>`)
	return b.String()
}
