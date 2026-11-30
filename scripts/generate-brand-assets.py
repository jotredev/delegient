#!/usr/bin/env python3
"""Genera los iconos de Delegient que no son el icono de escritorio: extension de
navegador, app movil (icon, adaptive, splash, favicon, notificacion, mascota,
bundle Delegient.icon) y el logo del centro del QR. Dibuja el logo robot director
con la misma geometria que frontend/src/renderer/components/DelegientLogo.tsx
(viewBox 0 0 20 20) y que assets/brand/delegient-icon/make-source.py.

El icono de escritorio (icon.png/icns/ico, Assets.car) y los iconos de la barra de
menu se generan con los scripts de assets/brand/delegient-icon/.

Uso (necesita Pillow y numpy):  python3 scripts/generate-brand-assets.py"""
import json
from pathlib import Path
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parent.parent
SS = 4
WHITE, CYAN, AMBER, MAGENTA = (244, 244, 246), (63, 216, 242), (255, 176, 46), (255, 79, 179)
C0, C1 = (38, 38, 44), (14, 14, 18)  # degradado grafito (arriba-izq -> abajo-der)


def logo(px, mono=False):
    """Logo en RGBA transparente; el viewBox -1..21 (22 unidades) llena px x px.
    El visor del casco es hueco (alfa 0). mono=True: silueta blanca, sin colores."""
    n = px * SS
    u = n / 22
    P = lambda x, y: ((x + 1) * u, (y + 1) * u)
    col = lambda c: WHITE if mono else c
    out = Image.new("RGBA", (n, n), (0, 0, 0, 0))

    def layer(fn, fill):
        m = Image.new("L", (n, n), 0)
        fn(ImageDraw.Draw(m))
        out.paste(Image.new("RGBA", (n, n), (*fill, 255)), (0, 0), m)

    def ell(cx, cy, r, fill):
        layer(lambda d: d.ellipse((*P(cx - r, cy - r), *P(cx + r, cy + r)), fill=255), fill)

    def helmet(d):
        d.ellipse((*P(5, 5), *P(18, 17)), fill=255)
        d.rounded_rectangle((*P(6.6, 7.9), *P(16.2, 14.1)), radius=2.6 * u, fill=0)
    layer(helmet, WHITE)
    layer(lambda d: d.rounded_rectangle((*P(16.6, 8.8), *P(19, 13.2)), radius=u, fill=255), col(MAGENTA))
    if not mono:
        ell(9.65, 10.95, 1.25, CYAN); ell(13.15, 10.95, 1.25, CYAN)
    else:  # en monocromo los ojos son huecos
        m = Image.new("L", (n, n), 0); d = ImageDraw.Draw(m)
        for cx in (9.65, 13.15):
            d.ellipse((*P(cx - 1.25, 10.95 - 1.25), *P(cx + 1.25, 10.95 + 1.25)), fill=255)
        a = out.getchannel("A"); a.paste(0, (0, 0), m); out.putalpha(a)
    ell(2, 10.8, 1.4, WHITE)
    def baton(d):
        d.line((*P(2, 10.8), *P(5.4, 0.8)), fill=255, width=round(1.3 * u))
        d.ellipse((*P(4.75, 0.15), *P(6.05, 1.45)), fill=255)
    layer(baton, col(AMBER))
    ell(2, 10.8, 1.4, WHITE)
    ell(7.6, 18.6, 1.1, col(CYAN)); ell(11.5, 18.9, 1.1, col(AMBER)); ell(15.4, 18.6, 1.1, col(MAGENTA))
    return out.resize((px, px), Image.LANCZOS)


def gradient(px):
    t = np.add.outer(np.arange(px), np.arange(px)) / (2 * (px - 1))
    g = np.array(C0) * (1 - t[..., None]) + np.array(C1) * t[..., None]
    return Image.fromarray(g.astype("uint8")).convert("RGBA")


def squircle(px, power=5.0, ss=4):
    N = px * ss
    c = (np.arange(N) + 0.5) / N * 2 - 1
    X, Y = np.meshgrid(c, c)
    m = (np.abs(X) ** power + np.abs(Y) ** power) <= 1.0
    return Image.fromarray((m * 255).astype("uint8")).resize((px, px), Image.LANCZOS)


def tile(px, frac, rounded=True):
    """Cuadrado grafito (squircle si rounded) con el logo a frac del lado."""
    t = gradient(px)
    lp = round(px * frac)
    t.alpha_composite(logo(lp), ((px - lp) // 2, (px - lp) // 2))
    if rounded:
        t.putalpha(squircle(px))
    return t


def on_canvas(img, w, h):
    c = Image.new("RGBA", (w, h), (0, 0, 0, 0)); c.alpha_composite(img, ((w - img.width) // 2, (h - img.height) // 2)); return c


def save(img, rel, mode=None):
    p = ROOT / rel
    if mode: img = img.convert(mode)
    img.save(p); print("ok", rel, img.size)


def svg_logo(size, frac):
    """logo.svg para el bundle .icon (mismo dibujo, lienzo size x size)."""
    s = size * frac / 22
    o = (size - 22 * s) / 2 + s
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="0 0 {size} {size}">
<g transform="translate({o:.3f} {o:.3f}) scale({s:.4f})">
<path fill="#f4f4f6" fill-rule="evenodd" d="M5 11a6.5 6 0 1 0 13 0a6.5 6 0 1 0 -13 0Z M9.2 7.9h4.4a2.6 2.6 0 0 1 2.6 2.6v1a2.6 2.6 0 0 1 -2.6 2.6h-4.4a2.6 2.6 0 0 1 -2.6 -2.6v-1a2.6 2.6 0 0 1 2.6 -2.6Z"/>
<rect x="16.6" y="8.8" width="2.4" height="4.4" rx="1" fill="#ff4fb3"/>
<circle cx="9.65" cy="10.95" r="1.25" fill="#3fd8f2"/><circle cx="13.15" cy="10.95" r="1.25" fill="#3fd8f2"/>
<circle cx="2" cy="10.8" r="1.4" fill="#f4f4f6"/>
<path d="M2 10.8L5.4 0.8" stroke="#ffb02e" stroke-width="1.3" stroke-linecap="round" fill="none"/>
<circle cx="2" cy="10.8" r="1.4" fill="#f4f4f6"/>
<circle cx="7.6" cy="18.6" r="1.1" fill="#3fd8f2"/><circle cx="11.5" cy="18.9" r="1.1" fill="#ffb02e"/><circle cx="15.4" cy="18.6" r="1.1" fill="#ff4fb3"/>
</g></svg>
'''


def main():
    # Extension de navegador: tile redondeado con el logo; en tamanos pequenos el logo es mayor.
    for px in (16, 32, 48, 128):
        save(tile(px, 0.84 if px <= 32 else 0.72), f"frontend/src/browser-extension/icons/icon-{px}.png")
    # Logo del centro del QR: tile grafito (el papel del QR es blanco y el casco tambien).
    save(on_canvas(tile(135, 0.72), 160, 135), "frontend/src/renderer/assets/ao-qr-logo.png")

    m = "packages/mobile/assets/"
    save(tile(1024, 0.62, rounded=False), m + "icon.png", "RGB")
    save(gradient(1024), m + "android-icon-background.png", "RGB")
    save(on_canvas(logo(560), 1024, 1024), m + "android-icon-foreground.png")
    save(on_canvas(logo(560, mono=True), 1024, 1024), m + "android-icon-monochrome.png")
    save(on_canvas(logo(760), 1024, 1024), m + "splash-icon.png")
    save(tile(256, 0.72), m + "favicon.png")
    save(on_canvas(logo(80, mono=True), 96, 96), m + "notification-icon.png")
    save(on_canvas(tile(200, 0.80), 256, 200), m + "mascot.png")

    # Bundle de Icon Composer para iOS 26 (una capa de vidrio con el logo).
    b = ROOT / "packages/mobile/assets/Delegient.icon"
    (b / "Assets").mkdir(parents=True, exist_ok=True)
    (b / "Assets/logo.svg").write_text(svg_logo(1024, 0.62))
    (b / "icon.json").write_text(json.dumps({
        "fill": {"linear-gradient": ["srgb:0.14902,0.14902,0.17255,1.00000", "srgb:0.05490,0.05490,0.07059,1.00000"],
                 "orientation": {"start": {"x": 0.3, "y": 0}, "stop": {"x": 0.6, "y": 1}}},
        "groups": [{"layers": [{"glass": True, "image-name": "logo.svg", "name": "Delegient",
                                "position": {"scale": 1, "translation-in-points": [0, 0]}}],
                    "name": "Delegient", "shadow": {"kind": "neutral", "opacity": 0.5},
                    "specular": True, "translucency": {"enabled": False, "value": 0.5}}],
        "supported-platforms": {"circles": ["watchOS"], "squares": "shared"}}, indent=2) + "\n")
    print("ok Delegient.icon")


if __name__ == "__main__":
    main()
