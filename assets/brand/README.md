# Marca de Delegient

El logo oficial es el robot director de [`DelegientLogo.tsx`](../../frontend/src/renderer/components/DelegientLogo.tsx) (casco blanco con visor hueco, ojos cian `#3fd8f2`, batuta ámbar `#ffb02e`, auricular magenta `#ff4fb3` y tres puntos de agente).

| Qué | Dónde |
| --- | --- |
| Icono de escritorio (`icon.png`, `.icns`, `.ico`, `Assets.car`) y iconos de la barra de menú | [`delegient-icon/`](delegient-icon/README.md) |
| Iconos de la extensión de navegador, de la app móvil (`icon`, adaptive, splash, favicon, notificación, mascota, `Delegient.icon`) y logo del centro del QR | [`scripts/generate-brand-assets.py`](../../scripts/generate-brand-assets.py) |

Regenerar los segundos (Python con Pillow y numpy):

```sh
python3 scripts/generate-brand-assets.py
```

Escribe en `frontend/src/browser-extension/icons/`, `frontend/src/renderer/assets/ao-qr-logo.png` y `packages/mobile/assets/` con los mismos tamaños y formatos de siempre.
