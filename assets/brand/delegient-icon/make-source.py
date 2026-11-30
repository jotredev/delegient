#!/usr/bin/env python3
"""Dibuja source.png para generate-icons.py: el logo de Delegient (robot director
con los colores de sus tres agentes) centrado sobre un cuadrado grafito con
degradado, rodeado de fondo blanco (generate-icons.py recorta el cuadrado oscuro).
Misma geometría que frontend/src/renderer/components/DelegientLogo.tsx
(viewBox 0 0 20 20). Uso: python3 make-source.py"""
from pathlib import Path
import numpy as np
from PIL import Image, ImageDraw

HERE = Path(__file__).resolve().parent
SS = 4                      # supermuestreo
N = 1024 * SS
TILE0, TILE1 = 40 * SS, 984 * SS   # cuadrado oscuro (sin redondear)
LOGO = 0.62                 # fracción del cuadrado que ocupa el viewBox (con 1 de margen)

WHITE = (244, 244, 246)
CYAN, AMBER, MAGENTA = (63, 216, 242), (255, 176, 46), (255, 79, 179)

img = Image.new("RGB", (N, N), (255, 255, 255))
# Degradado diagonal de #26262c (arriba-izquierda) a #0e0e12 (abajo-derecha).
side = TILE1 - TILE0
t = np.add.outer(np.arange(side), np.arange(side)) / (2 * (side - 1))
c0, c1 = np.array([38, 38, 44]), np.array([14, 14, 18])
grad = (c0 * (1 - t[..., None]) + c1 * t[..., None]).astype("uint8")
img.paste(Image.fromarray(grad), (TILE0, TILE0))

# viewBox -1..21 (22 unidades) ocupa LOGO del cuadrado, centrado.
u = side * LOGO / 22
ox = TILE0 + (side - 22 * u) / 2 + u
oy = TILE0 + (side - 22 * u) / 2 + u
P = lambda x, y: (ox + x * u, oy + y * u)
d = ImageDraw.Draw(img)

def ellipse(cx, cy, rx, ry, fill):
    d.ellipse((*P(cx - rx, cy - ry), *P(cx + rx, cy + ry)), fill=fill)

def rrect(x, y, w, h, r, fill):
    d.rounded_rectangle((*P(x, y), *P(x + w, y + h)), radius=r * u, fill=fill)

# Casco con el visor hueco: se pinta el casco y luego el visor con el fondo
# que tenga debajo (se copia del degradado).
helmet = Image.new("L", (N, N), 0); hd = ImageDraw.Draw(helmet)
hd.ellipse((*P(5, 5), *P(18, 17)), fill=255)
hd.rounded_rectangle((*P(6.6, 7.9), *P(16.2, 14.1)), radius=2.6 * u, fill=0)
img.paste(Image.new("RGB", (N, N), WHITE), (0, 0), helmet)

rrect(16.6, 8.8, 2.4, 4.4, 1, MAGENTA)          # auricular
ellipse(9.65, 10.95, 1.25, 1.25, CYAN)           # ojos
ellipse(13.15, 10.95, 1.25, 1.25, CYAN)
ellipse(2, 10.8, 1.4, 1.4, WHITE)                # mano
# Batuta: línea con extremos redondeados de (2,10.8) a (5.4,0.8).
d.line((*P(2, 10.8), *P(5.4, 0.8)), fill=AMBER, width=round(1.3 * u))
ellipse(5.4, 0.8, 0.65, 0.65, AMBER)
ellipse(2, 10.8, 1.4, 1.4, WHITE)                # la mano tapa el inicio de la batuta
ellipse(7.6, 18.6, 1.1, 1.1, CYAN)               # agentes
ellipse(11.5, 18.9, 1.1, 1.1, AMBER)
ellipse(15.4, 18.6, 1.1, 1.1, MAGENTA)

img.resize((1024, 1024), Image.LANCZOS).save(HERE / "source.png")
print("ok ->", HERE / "source.png")
