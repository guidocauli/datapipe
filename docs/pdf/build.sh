#!/usr/bin/env bash
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
#
# Costruisce il manuale PDF in italiano e in inglese da docs/manual/*.md con
# pandoc e xelatex.
#
#   docs/pdf/build.sh [--shots] [-o cartella]
#
#   --shots   rigenera le immagini (test della GUI) in docs/manual/img
#   -o        cartella di destinazione (default dist/manual)
#
# Richiede: pandoc, xelatex (texlive-xetex, texlive-latex-extra), i font DejaVu.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out="$root/dist/manual"
shots=0
while [ $# -gt 0 ]; do
  case "$1" in
    --shots) shots=1 ;;
    -o) out=$2; shift ;;
    *) echo "uso: $0 [--shots] [-o cartella]" >&2; exit 2 ;;
  esac
  shift
done
mkdir -p "$out"
out=$(cd "$out" && pwd)
img="$root/docs/manual/img"

if [ "$shots" = 1 ]; then
  mkdir -p "$img"
  (cd "$root" && PNS_MANUAL_IMG="$img" go test ./gui -run TestManualScreenshots -count=1)
  # immagini più leggere: 256 colori bastano per le schermate
  if command -v pngquant >/dev/null; then
    pngquant --force --skip-if-larger --ext .png --quality 70-90 "$img"/*.png || true
  else
    python3 - "$img" <<'PY' || true
import glob, sys
from PIL import Image
for f in glob.glob(sys.argv[1] + "/*.png"):
    Image.open(f).convert("RGB").quantize(colors=256, method=Image.Quantize.MEDIANCUT).save(f, optimize=True)
PY
  fi
fi

version=${VERSION:-$(sed -n 's/^const version = "\(.*\)"/\1/p' "$root/main.go")}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

for lang in it en; do
  if [ "$lang" = it ]; then
    title="PipeNode Studio"; subtitle="Manuale d'uso"; tagline="Editor grafico di pipeline a nodi con anteprima live"
    vlabel="Versione"; name="PipeNodeStudio-manuale"; toc="Indice"
  else
    title="PipeNode Studio"; subtitle="User manual"; tagline="Graphical editor of node pipelines with live preview"
    vlabel="Version"; name="PipeNodeStudio-manual"; toc="Contents"
  fi
  python3 "$here/prep.py" "$lang" "$img" > "$tmp/$lang.md"
  cat > "$tmp/vars-$lang.tex" <<EOF
\\newcommand{\\dptitle}{$title}
\\newcommand{\\dpsubtitle}{$subtitle}
\\newcommand{\\dptagline}{$tagline}
\\newcommand{\\dpversion}{$version}
\\newcommand{\\dpversionlabel}{$vlabel}
\\newcommand{\\dpicon}{$root/gui/icons/pipenode-256.png}
EOF
  pandoc "$tmp/$lang.md" \
    --from markdown+pipe_tables+backtick_code_blocks+implicit_figures-tex_math_dollars \
    --to pdf --pdf-engine=xelatex \
    --shift-heading-level-by=-1 --top-level-division=chapter \
    --number-sections --toc --toc-depth=2 \
    --highlight-style=tango \
    --resource-path="$root/docs/manual:$img" \
    -V documentclass=report -V papersize=a4 -V fontsize=11pt \
    -V geometry:margin=2.4cm -V geometry:top=2.6cm -V geometry:bottom=2.6cm \
    -V mainfont="DejaVu Serif" -V sansfont="DejaVu Sans" -V monofont="DejaVu Sans Mono" \
    -V monofontoptions="Scale=0.86" \
    -V lang="$lang" -V toc-title="$toc" \
    -V colorlinks=true -V linkcolor=dpaccent -V urlcolor=dpaccent -V toccolor=dpdark \
    -M title-meta="$title — $subtitle" -M author-meta="Guido Cauli" \
    -H "$tmp/vars-$lang.tex" -H "$here/header.tex" \
    -B "$here/title.tex" \
    -o "$out/$name.pdf"
  echo "scritto $out/$name.pdf"
done
