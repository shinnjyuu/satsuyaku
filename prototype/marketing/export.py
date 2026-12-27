"""Export marketing stills from prototype/marketing/poster.html.

    python prototype/marketing/export.py

Needs Microsoft Edge (or set BROWSER to a Chromium binary) and Pillow.
Outputs (repo root):
    brand/satsuyaku.jpg          1600×1000  mygo.run/showcase   (< 300 KB, enforced)
    brand/readme-hero.png        1280×640   README (light)
    brand/readme-hero-dark.png   1280×640   README (dark, <picture> source)
    brand/social-preview.jpg     1280×640   GitHub → Settings → Social preview
"""
import io, os, subprocess, tempfile
from pathlib import Path
from PIL import Image

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
BRAND = ROOT / "brand"
BROWSER = os.environ.get("BROWSER") or next(
    (p for p in [
        os.path.expandvars(r"%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe"),
        os.path.expandvars(r"%ProgramFiles%\Microsoft\Edge\Application\msedge.exe"),
        "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        "/usr/bin/chromium", "/usr/bin/google-chrome",
    ] if os.path.exists(p)), None)

def shoot(query: str, w: int, h: int) -> Image.Image:
    url = (HERE / "poster.html").as_uri() + "?" + query
    with tempfile.TemporaryDirectory() as tmp:
        out = Path(tmp) / "shot.png"
        subprocess.run([BROWSER, "--headless=new", "--disable-gpu", "--hide-scrollbars",
                        "--allow-file-access-from-files", "--force-device-scale-factor=1",
                        f"--window-size={w},{h}", "--virtual-time-budget=8000",
                        f"--screenshot={out}", url], check=True, capture_output=True)
        im = Image.open(out).convert("RGB")
    assert im.size == (w, h), f"unexpected size {im.size}"
    return im

def jpeg_under(im: Image.Image, path: Path, limit_kb: int, start_q: int = 92):
    for q in range(start_q, 59, -2):
        buf = io.BytesIO(); im.save(buf, "JPEG", quality=q, optimize=True, progressive=True, subsampling=0 if q >= 88 else 2)
        if buf.tell() < limit_kb * 1024:
            path.write_bytes(buf.getvalue()); return q, buf.tell() // 1024
    raise SystemExit(f"cannot fit {path.name} under {limit_kb} KB")

if __name__ == "__main__":
    assert BROWSER, "No Chromium-based browser found; set BROWSER"
    q, kb = jpeg_under(shoot("preset=showcase&theme=light", 1600, 1000), BRAND / "satsuyaku.jpg", 240)
    print(f"brand/satsuyaku.jpg        1600x1000  q{q}  {kb} KB")
    shoot("preset=readme&theme=light", 1280, 640).save(BRAND / "readme-hero.png", optimize=True)
    shoot("preset=readme&theme=dark", 1280, 640).save(BRAND / "readme-hero-dark.png", optimize=True)
    print("brand/readme-hero(.png|-dark.png) 1280x640")
    q, kb = jpeg_under(shoot("preset=readme&theme=light", 1280, 640), BRAND / "social-preview.jpg", 900)
    print(f"brand/social-preview.jpg   1280x640   q{q}  {kb} KB")
