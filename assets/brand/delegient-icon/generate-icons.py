#!/usr/bin/env python3
"""Genera icon.png, icon-dev.png, icon.icns, icon.ico y la fuente del Assets.car
del icono Delegient a partir de source.png. Necesita Pillow y numpy, y macOS
(iconutil) para el .icns. Uso:  python3 generate-icons.py [directorio-de-trabajo]
Salida en <trabajo>/: icon.png icon-dev.png icon.icns icon.ico AppIcon.icon/"""
import json, subprocess, sys, shutil
from pathlib import Path
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = Path(__file__).resolve().parent
OUT = Path(sys.argv[1]) if len(sys.argv) > 1 else HERE / "build"
OUT.mkdir(parents=True, exist_ok=True)
src = Image.open(HERE / "source.png").convert("RGB")
a = np.asarray(src).astype(int)

# 1. Limites del cuadrado oscuro (el fondo exterior es gris claro/blanco).
dark = a.sum(2) < 300
ys, xs = np.where(dark)
x0, x1, y0, y1 = xs.min(), xs.max() + 1, ys.min(), ys.max() + 1
INSET = 6  # se descarta el borde con antialiasing/bisel claro
size = min(x1 - x0, y1 - y0) - 2 * INSET
cx, cy = (x0 + x1) / 2, (y0 + y1) / 2
box = (round(cx - size / 2), round(cy - size / 2), round(cx - size / 2) + size, round(cy - size / 2) + size)
tile = src.crop(box)
print("tile box", box, "size", size)

def squircle_mask(n, ss=4, power=5.0):
    """Mascara de esquinas continuas (superelipse) con antialiasing por supermuestreo."""
    N = n * ss
    c = (np.arange(N) + 0.5) / N * 2 - 1
    X, Y = np.meshgrid(c, c)
    m = (np.abs(X) ** power + np.abs(Y) ** power) <= 1.0
    return Image.fromarray((m * 255).astype("uint8")).resize((n, n), Image.LANCZOS)

# 2. icon.png: tile de 824 px con squircle, centrado en 1024 con sombra suave.
T = 824
t = tile.resize((T, T), Image.LANCZOS).convert("RGBA")
mask = squircle_mask(T)
t.putalpha(mask)
canvas = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0))
sh = Image.new("L", (1024, 1024), 0)
sh.paste(mask, (100, 100 + 10))
sh = sh.filter(ImageFilter.GaussianBlur(12)).point(lambda v: int(v * 0.35))
shadow = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0)); shadow.putalpha(sh)
canvas = Image.alpha_composite(canvas, shadow)
canvas.alpha_composite(t, (100, 100))
canvas.save(OUT / "icon.png")

# 3. icon-dev.png: insignia naranja DEV (copiada de la anterior: x 352-671, y 770-928).
badge = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0))
d = ImageDraw.Draw(badge)
bx0, by0, bx1, by1 = 352, 770, 672, 922
d.rounded_rectangle((bx0, by0, bx1 - 1, by1 - 1), radius=44, fill=(255, 168, 33, 255))
font = None
for p in ("/System/Library/Fonts/Supplemental/Arial Black.ttf", "/System/Library/Fonts/Helvetica.ttc"):
    try: font = ImageFont.truetype(p, 104); break
    except OSError: pass
d.text(((bx0 + bx1) / 2, (by0 + by1) / 2 + 4), "DEV", font=font, fill=(26, 16, 0, 255), anchor="mm")
dev_shadow = Image.new("L", (1024, 1024), 0)
dev_shadow.paste(badge.getchannel("A"), (0, 6))
dev_shadow = dev_shadow.filter(ImageFilter.GaussianBlur(5)).point(lambda v: int(v * 0.45))
sh2 = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0)); sh2.putalpha(dev_shadow)
dev = Image.alpha_composite(Image.alpha_composite(canvas, sh2), badge)
dev.save(OUT / "icon-dev.png")

# 4. icns (iconset 16..512 @1x/@2x) e ico.
iconset = OUT / "icon.iconset"
shutil.rmtree(iconset, ignore_errors=True); iconset.mkdir()
for s in (16, 32, 128, 256, 512):
    canvas.resize((s, s), Image.LANCZOS).save(iconset / f"icon_{s}x{s}.png")
    canvas.resize((s * 2, s * 2), Image.LANCZOS).save(iconset / f"icon_{s}x{s}@2x.png")
subprocess.run(["iconutil", "-c", "icns", str(iconset), "-o", str(OUT / "icon.icns")], check=True)
shutil.rmtree(iconset)
canvas.save(OUT / "icon.ico", sizes=[(s, s) for s in (16, 24, 32, 48, 64, 72, 96, 128, 256)])

# 5. Bundle de Icon Composer para Assets.car: arte a sangre (cuadrado sin redondear,
#    sin alfa) porque macOS 26 aplica su propia mascara. Las esquinas que el tile
#    original ya tenia redondeadas se rellenan con el color vecino mas cercano.
full = np.asarray(tile.resize((1024, 1024), Image.LANCZOS)).astype(float)
inside = np.asarray(squircle_mask(1024, power=4.2)) > 250
filled = inside.copy()
for _ in range(120):
    if filled.all(): break
    new = filled.copy()
    for dy, dx in ((1, 0), (-1, 0), (0, 1), (0, -1)):
        sh_v = np.roll(full, (dy, dx), (0, 1)); sh_f = np.roll(filled, (dy, dx), (0, 1))
        pick = ~new & sh_f
        full[pick] = sh_v[pick]; new |= pick
    filled = new
icon = OUT / "AppIcon.icon"
shutil.rmtree(icon, ignore_errors=True); (icon / "Assets").mkdir(parents=True)
Image.fromarray(full.astype("uint8")).save(icon / "Assets" / "delegient.png")
(icon / "icon.json").write_text(json.dumps({
    "fill": {"solid": "srgb:0.09804,0.09804,0.10588,1.00000"},
    "groups": [{"layers": [{"glass": False, "image-name": "delegient.png", "name": "delegient"}],
                "shadow": {"kind": "none", "opacity": 0}, "specular": False,
                "translucency": {"enabled": False, "value": 0}}],
    "supported-platforms": {"circles": ["watchOS"], "squares": "shared"}}, indent=2) + "\n")
print("ok ->", OUT)
