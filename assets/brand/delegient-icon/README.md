# Icono de Delegient

Logo de Delegient (robot director con los colores de sus tres agentes) sobre un cuadrado grafito. `make-source.py` dibuja `source.png`; `robot-3d.png` es el icono 3D anterior.

- `source.png`: imagen retocada 1024x1024 (incluye su propio cuadrado oscuro y un fondo claro exterior que se elimina al generar).
- `AppIcon.icon/`: bundle de Icon Composer con el arte a sangre (cuadrado sin redondear, sin alfa) para `Assets.car`; macOS 26 aplica su propia máscara.
- `generate-icons.py`: recorta el cuadrado oscuro, aplica la máscara squircle, compone el tile de 824 px con sombra y genera `icon.png`, `icon-dev.png`, `icon.icns`, `icon.ico` y `AppIcon.icon/`.

Regenerar (macOS 26+ con Xcode 26+, Python con Pillow y numpy):

```sh
cd assets/brand/delegient-icon
python3 make-source.py
python3 generate-icons.py /tmp/delegient-icons
cp /tmp/delegient-icons/{icon.png,icon-dev.png,icon.icns,icon.ico} ../../../frontend/assets/
mkdir -p /tmp/delegient-icons/c
xcrun actool /tmp/delegient-icons/AppIcon.icon --compile /tmp/delegient-icons/c \
  --output-format human-readable-text --notices --warnings \
  --output-partial-info-plist /tmp/delegient-icons/p.plist --app-icon AppIcon \
  --include-all-app-icons --enable-on-demand-resources NO --development-region en \
  --target-device mac --minimum-deployment-target 26.0 --platform macosx
cp /tmp/delegient-icons/c/Assets.car ../../../frontend/assets/Assets.car
cp -R /tmp/delegient-icons/AppIcon.icon/. AppIcon.icon/
(cd AppIcon.icon && shasum -a 256 icon.json Assets/delegient.png) > ../../../frontend/assets/Assets.car.sha256
```

Nota: `scripts/generate-brand-assets.swift` sigue generando los iconos antiguos (Ruto); no lo ejecutes sobre estos ficheros.
