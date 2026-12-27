"""Build Satsuyaku brand assets: SVG mark / lockup / favicon (text converted to paths)."""
import math
import os
from pathlib import Path

from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen

SRC = Path(__file__).resolve().parent
OUT = SRC.parent


def noto(name):
    dirs = [SRC / "fonts", OUT / "fonts"]
    if os.getenv("NOTO_FONT_DIR"):
        dirs.insert(0, Path(os.environ["NOTO_FONT_DIR"]))
    for folder in dirs:
        path = folder / (name + ".otf")
        if path.is_file():
            font = TTFont(path)
            names = font["name"]
            if names.getDebugName(6) != name or "SIL Open Font License, Version 1.1" not in (names.getDebugName(13) or ""):
                raise ValueError(f"Unexpected face or license in {path}")
            return font
    raise FileNotFoundError(f"Set NOTO_FONT_DIR to the folder containing {name}.otf")


def _enso(w0=5.8, w1=1.4):
    """filled ensō: one brush sweep, heavy start -> tapered tail, small gap at upper-right."""
    N = 140; a0 = math.radians(-52); sweep = math.radians(318); rot = math.radians(-6)
    c, L, R = [], [], []
    for i in range(N + 1):
        t = i / N; a = a0 - sweep * t
        r = 15.2 + .5 * math.sin(t * math.pi)
        x, y = r * math.cos(a) * 1.03, r * math.sin(a) * .98
        c.append((32.2 + x * math.cos(rot) - y * math.sin(rot), 32.3 + x * math.sin(rot) + y * math.cos(rot)))
    for i, (x, y) in enumerate(c):
        t = i / N; w = w1 + (w0 - w1) * (1 - t) ** .8
        p, q = c[max(i - 1, 0)], c[min(i + 1, N)]
        dx, dy = q[0] - p[0], q[1] - p[1]; l = math.hypot(dx, dy)
        nx, ny = -dy / l, dx / l
        L.append((x + nx * w / 2, y + ny * w / 2)); R.append((x - nx * w / 2, y - ny * w / 2))
    poly = L + R[::-1]
    d = "M" + "L".join(f"{x:.2f} {y:.2f}" for x, y in poly) + "Z"
    sx, sy = c[0]
    d += f"M{sx + w0/2:.2f} {sy:.2f}a{w0/2:.2f} {w0/2:.2f} 0 1 0 {-w0:.2f} 0a{w0/2:.2f} {w0/2:.2f} 0 1 0 {w0:.2f} 0Z"
    ex, ey = c[-1]
    d += f"M{ex + w1/2:.2f} {ey:.2f}a{w1/2:.2f} {w1/2:.2f} 0 1 0 {-w1:.2f} 0a{w1/2:.2f} {w1/2:.2f} 0 1 0 {w1:.2f} 0Z"
    return d
ENSO = _enso(); ENSO_FAV = _enso(6.6, 2.6)
DOT = (32.2, 32.3)

def mark(fg, bg, size=64, x=0, y=0, rx=15):
    s = size / 64
    return (f'<g transform="translate({x:g} {y:g}) scale({s:g})">'
            f'<rect width="64" height="64" rx="{rx}" fill="{bg}"/>'
            f'<path d="{ENSO}" fill="{fg}" fill-rule="nonzero"/>'
            f'<circle cx="{DOT[0]}" cy="{DOT[1]}" r="2.6" fill="{fg}"/></g>')

def text_path(font, text, size, x, y, tracking=0.0):
    gs = font.getGlyphSet(); cmap = font.getBestCmap(); upm = font["head"].unitsPerEm
    sc = size / upm; d = []; cx = x
    for ch in text:
        g = cmap[ord(ch)]; pen = SVGPathPen(gs)
        gs[g].draw(TransformPen(pen, (sc, 0, 0, -sc, cx, y)))
        d.append(pen.getCommands())
        cx += gs[g].width * sc + tracking * size
    return " ".join(d), cx - x - tracking * size

mincho = noto("NotoSerifCJKjp-SemiBold")
gothic = noto("NotoSansCJKjp-Medium")

def svg(w, h, body, title="撮訳 Satsuyaku"):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w:g} {h:g}" width="{w:g}" height="{h:g}">'
            f'<title>{title}</title>{body}</svg>\n')

def lockup(fg, bg_mark, fg_mark):
    jp, jw = text_path(mincho, "撮訳", 40, 86, 44)
    en, ew = text_path(gothic, "SATSUYAKU", 8.6, 87.5, 60, tracking=0.42)
    w = 86 + max(jw, ew) + 2
    body = mark(fg_mark, bg_mark) + f'<path d="{jp}" fill="{fg}"/><path d="{en}" fill="{fg}" opacity=".55"/>'
    return svg(round(w, 1), 64, body)

def stacked(fg, bg_mark, fg_mark):
    jp, jw = text_path(mincho, "撮訳", 30, 0, 0)
    en, ew = text_path(gothic, "SATSUYAKU", 7.2, 0, 0, tracking=0.42)
    W = 120
    jp, _ = text_path(mincho, "撮訳", 30, (W - jw) / 2, 108)
    en, _ = text_path(gothic, "SATSUYAKU", 7.2, (W - ew) / 2, 126, tracking=0.42)
    body = mark(fg_mark, bg_mark, 64, (W - 64) / 2, 0) + f'<path d="{jp}" fill="{fg}"/><path d="{en}" fill="{fg}" opacity=".55"/>'
    return svg(W, 130, body)

files = {
    "logo-mark.svg": svg(64, 64, mark("#fff", "#0c0c0c")),
    "logo-mark-inverse.svg": svg(64, 64, mark("#0c0c0c", "#fff")),
    "logo.svg": lockup("#0c0c0c", "#0c0c0c", "#fff"),
    "logo-inverse.svg": lockup("#fff", "#fff", "#0c0c0c"),
    "logo-stacked.svg": stacked("#0c0c0c", "#0c0c0c", "#fff"),
    # favicon: adapts to dark browser UI
    "favicon.svg": ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">'
                    '<style>rect{fill:#0c0c0c}.f,.d{fill:#fff}'
                    '@media(prefers-color-scheme:dark){rect{fill:#fff}.f,.d{fill:#0c0c0c}}</style>'
                    f'<rect width="64" height="64" rx="15"/><path class="f" d="{ENSO_FAV}"/>'
                    f'<circle class="d" cx="{DOT[0]}" cy="{DOT[1]}" r="3.2"/></svg>\n'),
    # android adaptive / maskable: full-bleed, mark in safe zone
    "icon-maskable.svg": ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" fill="#0c0c0c"/>'
                          f'<g transform="translate(32 32) scale(.72) translate(-32 -32)"><path d="{ENSO}" fill="#fff"/>'
                          f'<circle cx="{DOT[0]}" cy="{DOT[1]}" r="2.6" fill="#fff"/></g></svg>\n'),
}
for n, c in files.items():
    path = OUT / n
    if not path.exists() or path.read_text(encoding="utf-8") != c:
        path.write_text(c, encoding="utf-8", newline="\n")
print("ok", list(files))
