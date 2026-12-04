#!/usr/bin/env bash
# DataPipe — Guido Cauli <guido.cauli@gmail.com>
# Genera le icone da datapipe.svg (e datapipe-small.svg per le misure piccole):
# PNG per Linux e per la finestra, .ico per Windows, .icns per macOS.
# Richiede rsvg-convert (librsvg) e python3 con Pillow.
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p png
for s in 16 24 32 48 64 128 256 512 1024; do
  src=datapipe.svg
  [ "$s" -le 32 ] && src=datapipe-small.svg
  rsvg-convert -w "$s" -h "$s" "$src" -o "png/datapipe-$s.png"
done
python3 - <<'PY'
from PIL import Image
sizes = [16, 24, 32, 48, 64, 128, 256]
imgs = [Image.open(f"png/datapipe-{s}.png").convert("RGBA") for s in sizes]
imgs[-1].save("datapipe.ico", sizes=[(s, s) for s in sizes], append_images=imgs[:-1])
Image.open("png/datapipe-1024.png").convert("RGBA").save("datapipe.icns")
PY
mkdir -p ../../gui/icons
for s in 16 24 32 48 64 128 256; do cp "png/datapipe-$s.png" ../../gui/icons/; done
cp datapipe.svg ../../gui/icons/
cp png/datapipe-64.png ../../web/static/favicon.png
echo "icone generate in $(pwd)"
