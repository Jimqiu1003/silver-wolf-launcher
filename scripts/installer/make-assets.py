# -*- coding: utf-8 -*-
"""生成 NSIS 安装向导用的品牌位图。

    python scripts/installer/make-assets.py

产物（提交进仓库，安装包构建时直接读，不需要每次重画）：

    scripts/installer/assets/header.bmp    150x57   标题栏右侧图
    scripts/installer/assets/sidebar.bmp   164x314  欢迎页/完成页左侧面板

两条硬约束来自 NSIS 本身，不是审美选择：
  - 尺寸固定，超出或不足会在向导里被裁/留白；
  - 必须是 24 位 BMP（32 位带 alpha 的 BMP 会在深色底上出黑角）。

设计沿用 art/brand 的调色与图层，不新造视觉：
  VOID (7,9,17) / INDIGO_DEEP (11,14,26) / VIOLET (129,116,232)。
品牌 README 明确写了"版面里不放任何线条装饰"，所以这里没有分隔线、
没有边框、没有发光描边——只有渐变底、徽记、字标和一处极轻的径向微光。

位图里**不含版本号**：版本每次发版都变，放进来就得为每个版本重画一张图，
而欢迎页的文字本来就写了版本，这里再写一遍只是重复。
"""
from __future__ import annotations

from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[2]
BRAND = ROOT / "art" / "brand" / "export"
OUT = Path(__file__).resolve().parent / "assets"

# 与 art/brand/build_brand.py 同一套调色
VOID = (7, 9, 17)
INDIGO_DEEP = (11, 14, 26)
HDR_BG = (18, 20, 28)
VIOLET = (129, 116, 232)
MUTED = (110, 104, 150)

LANCZOS = Image.Resampling.LANCZOS
SIDEBAR = (164, 314)
HEADER = (150, 57)
BG_HEX_OF_HEADER = "12141C"  # 必须与 setup.nsi 的 SW_HDR_BG 一致，否则标题带右侧会露出接缝


def vertical_gradient(size, top, bottom):
    w, h = size
    img = Image.new("RGB", size)
    px = img.load()
    for y in range(h):
        t = y / max(h - 1, 1)
        row = tuple(round(top[i] + (bottom[i] - top[i]) * t) for i in range(3))
        for x in range(w):
            px[x, y] = row
    return img


def radial_glow(size, center, radius, color, peak):
    """极轻的径向微光，叠加用。peak 是中心最大不透明度（0-255）。"""
    w, h = size
    glow = Image.new("L", size, 0)
    px = glow.load()
    cx, cy = center
    for y in range(h):
        for x in range(w):
            d = ((x - cx) ** 2 + (y - cy) ** 2) ** 0.5
            if d >= radius:
                continue
            t = 1.0 - d / radius
            px[x, y] = int(peak * t ** 2)
    layer = Image.new("RGB", size, color)
    base = Image.new("RGB", size, (0, 0, 0))
    return Image.composite(layer, base, glow), glow


def paste_center(canvas, art, center_x, top):
    x = round(center_x - art.width / 2)
    canvas.paste(art, (x, top), art if art.mode == "RGBA" else None)


def tracked_text(draw, xy, text, font, fill, tracking):
    """手工加字距：PIL 没有 letter-spacing，逐字画。"""
    x, y = xy
    for ch in text:
        draw.text((x, y), ch, font=font, fill=fill)
        x += draw.textlength(ch, font=font) + tracking
    return x - tracking


def load_font(candidates, size):
    for path in candidates:
        if Path(path).exists():
            return ImageFont.truetype(path, size)
    return ImageFont.load_default()


def build_sidebar():
    canvas = vertical_gradient(SIDEBAR, INDIGO_DEEP, VOID)

    # 徽记后面一团几乎看不见的紫光，把视线留在上半部；10% 上限，多了就成霓虹
    glow, mask = radial_glow(SIDEBAR, (82, 96), 118, VIOLET, 255)
    canvas = Image.composite(glow, canvas, mask.point(lambda v: int(v * 0.10)))

    emblem = Image.open(BRAND / "icon-512.png").convert("RGBA")
    k = 96 / emblem.width
    emblem = emblem.resize((96, max(1, round(emblem.height * k))), LANCZOS)
    paste_center(canvas, emblem, SIDEBAR[0] / 2, 46)

    wordmark = Image.open(BRAND / "layer-wordmark.png").convert("RGBA")
    k = 106 / wordmark.width
    wordmark = wordmark.resize((106, max(1, round(wordmark.height * k))), LANCZOS)
    paste_center(canvas, wordmark, SIDEBAR[0] / 2, 152)

    draw = ImageDraw.Draw(canvas)
    font = load_font(
        [r"C:\Windows\Fonts\seguisb.ttf", r"C:\Windows\Fonts\segoeui.ttf"], 9
    )
    label = "LAUNCHER"
    width = sum(draw.textlength(c, font=font) for c in label) + 3 * (len(label) - 1)
    tracked_text(draw, ((SIDEBAR[0] - width) / 2, 286), label, font, MUTED, 3)
    return canvas


def build_header():
    canvas = Image.new("RGB", HEADER, HDR_BG)
    emblem = Image.open(BRAND / "icon-512.png").convert("RGBA")
    k = 34 / emblem.width
    emblem = emblem.resize((34, max(1, round(emblem.height * k))), LANCZOS)
    canvas.paste(emblem, (HEADER[0] - 14 - emblem.width, (HEADER[1] - emblem.height) // 2), emblem)
    return canvas


def dump(img, path):
    if img.size not in (SIDEBAR, HEADER):
        raise SystemExit(f"{path.name} 尺寸不对: {img.size}")
    img.convert("RGB").save(path, "BMP")
    print(f"{path}  {img.width}x{img.height}  {path.stat().st_size} bytes")


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    actual = tuple(round(int(BG_HEX_OF_HEADER[i : i + 2], 16)) for i in (0, 2, 4))
    if actual != HDR_BG:
        raise SystemExit(f"标题带底色 {actual} 与 SW_HDR_BG 不一致，会出现接缝")
    dump(build_sidebar(), OUT / "sidebar.bmp")
    dump(build_header(), OUT / "header.bmp")


if __name__ == "__main__":
    main()
