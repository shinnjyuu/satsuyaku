"""Render in memory, then sync the public suite, console and Android resources."""
from io import BytesIO
from pathlib import Path
from shutil import copyfile
from xml.etree import ElementTree as ET

from PIL import Image
from resvg_py import svg_to_bytes

SRC = Path(__file__).resolve().parent
BRAND = SRC.parent
ROOT = BRAND.parent.parent
APP = ROOT / "app" / "resources"


def render(svg, side=1024):
    data = svg_to_bytes(svg_string=svg, width=side, height=side, skip_system_fonts=True)
    with Image.open(BytesIO(data)) as im:
        return im.convert("RGBA")


def resize(im, side):
    return im.resize((side, side), Image.Resampling.LANCZOS)


mark_svg = (BRAND / "logo-mark.svg").read_text(encoding="utf-8")
mark = render(mark_svg)
mask = render((BRAND / "icon-maskable.svg").read_text(encoding="utf-8"))
fav = render((BRAND / "favicon.svg").read_text(encoding="utf-8"))
fav.save(BRAND / "favicon.ico", sizes=[(16, 16), (32, 32), (48, 48)])
for size in (192, 512):
    resize(mark, size).save(BRAND / f"icon-{size}.png")
resize(mask, 512).save(BRAND / "icon-maskable-512.png")
resize(mask, 180).convert("RGB").save(BRAND / "apple-touch-icon.png")

# The legacy icon is full bleed. Android supplies its own background and mask
# for the adaptive icon, whose centered artwork fits the 66/108 safe circle.
ET.register_namespace("", "http://www.w3.org/2000/svg")
svg = ET.fromstring(mark_svg)
group = svg[1]
rect = group[0]
rect.set("rx", "0")
resize(render(ET.tostring(svg, encoding="unicode")), 512).save(APP / "icon.png")
group.remove(rect)
svg.set("viewBox", "1.2 1.6 60.8 60.8")
foreground = resize(render(ET.tostring(svg, encoding="unicode"), 1728), 432)
foreground.save(APP / "icon-foreground.png")

copyfile(BRAND / "logo-mark.svg", APP / "logo-mark.svg")

console = ("favicon.ico", "favicon.svg", "apple-touch-icon.png", "logo-mark.svg",
           "icon-192.png", "icon-512.png")
public = console + ("logo.svg", "logo-inverse.svg", "logo-stacked.svg",
                    "logo-mark-inverse.svg", "icon-maskable-512.png")
for folder, files in ((ROOT / "brand", public), (ROOT / "web" / "public", console)):
    folder.mkdir(exist_ok=True)
    for name in files:
        copyfile(BRAND / name, folder / name)
