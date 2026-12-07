#!/usr/bin/env bash
# DataPipe — Guido Cauli <guido.cauli@gmail.com>
# Compila i binari e li impacchetta in dist/: un pacchetto per sistema
# (.tar.gz per Linux, .zip per Windows e macOS), senza versione nel nome,
# poi riuniti in datapipe-<versione>-bin.tar.gz.
#
# GUI nativa (Fyne, richiede CGO):
#   linux/amd64   zig cc con glibc 2.28 come obiettivo, se disponibile (zig nel PATH
#                 o pip install ziglang): il binario gira anche su AlmaLinux/RHEL 8-9,
#                 Debian 11-12, Ubuntu 20.04+; altrimenti il compilatore di sistema
#                 (il binario richiede allora la glibc del sistema di compilazione)
#   windows/amd64 x86_64-w64-mingw32-gcc
#   darwin/*      solo compilando su un Mac (vedi .github/workflows/release.yml)
# Le altre piattaforme sono compilate con -tags nogui: CLI + editor nel browser.
#
# Installer (facoltativi, creati se gli strumenti ci sono):
#   Linux    install.sh nel pacchetto; .deb, .rpm e Arch con nfpm
#            (go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest)
#   Windows  datapipe-windows-setup.exe con NSIS (makensis); icona e versione
#            dell'eseguibile con go-winres (go install github.com/tc-hib/go-winres@latest)
#   macOS    DataPipe.app e .dmg dalla GitHub Action (packaging/macos/make-app.sh)
set -euo pipefail
cd "$(dirname "$0")"

VERSION=$(sed -n 's/^const version = "\(.*\)"/\1/p' main.go)
OUT=dist
rm -rf "$OUT"
mkdir -p "$OUT"
LDF="-s -w"

# Compilatore C per la GUI Linux: zig con una glibc vecchia come obiettivo.
LINUXCC=""
ZIG=""
if command -v zig >/dev/null; then ZIG="zig"
elif python3 -m ziglang version >/dev/null 2>&1; then ZIG="python3 -m ziglang"; fi
if [ -n "$ZIG" ]; then
  LINUXCC=$(mktemp)
  trap 'rm -f "$LINUXCC"' EXIT
  cat > "$LINUXCC" <<EOF
#!/bin/sh
exec $ZIG cc -target x86_64-linux-gnu.2.28 -idirafter /usr/include -idirafter /usr/include/x86_64-linux-gnu -L/usr/lib/x86_64-linux-gnu -Wl,--allow-shlib-undefined "\$@"
EOF
  chmod +x "$LINUXCC"
fi

build() { # os arch gui(1/0) out [ldflags extra]
  local os=$1 arch=$2 gui=$3 out=$4 extra=${5:-}
  local tags="" cgo=0 cc=""
  if [ "$gui" = 0 ]; then tags="-tags nogui"; fi
  if [ "$gui" = 1 ]; then
    cgo=1
    [ "$os" = windows ] && cc=x86_64-w64-mingw32-gcc
    [ "$os" = linux ] && [ -n "$LINUXCC" ] && cc=$LINUXCC
  fi
  echo "compilo $os/$arch $( [ "$gui" = 1 ] && echo '(GUI nativa)' || echo '(senza GUI nativa)')"
  CGO_ENABLED=$cgo CC=${cc:-${CC:-cc}} GOOS=$os GOARCH=$arch \
    go build -trimpath $tags -ldflags "$LDF $extra" -o "$out" .
}

# Manuale PDF (pandoc + xelatex), se gli strumenti ci sono (NO_PDF=1 lo salta).
PDFDIR="$OUT/manual"
if [ -z "${NO_PDF:-}" ] && command -v pandoc >/dev/null && command -v xelatex >/dev/null; then
  if VERSION="$VERSION" docs/pdf/build.sh -o "$PDFDIR" >"$OUT/manual.log" 2>&1; then
    echo "manuale PDF creato"
  else
    echo "ATTENZIONE: manuale PDF non creato (vedi $OUT/manual.log)" >&2
    tail -20 "$OUT/manual.log" >&2
  fi
fi

docs_to() { # cartella: licenza, README, manuali (Markdown e PDF) ed esempi
  cp LICENSE README.md README.it.md "$1/"
  cp docs/manual/en.md "$1/MANUAL.md"
  cp docs/manual/it.md "$1/MANUALE.md"
  if [ -f "$PDFDIR/DataPipe-manual.pdf" ]; then
    cp "$PDFDIR/DataPipe-manual.pdf" "$PDFDIR/DataPipe-manuale.pdf" "$1/"
  fi
  cp -r examples "$1/"
  rm -rf "$1"/examples/*/*/results "$1"/examples/*/*/.datapipe "$1"/examples/*/results "$1"/examples/*/.datapipe
  rm -f "$1"/examples/*.go "$1"/examples/generate.py
}

pkg() { # nome sistema
  local name=$1 dir="$OUT/$1"
  docs_to "$dir"
  case "$name" in
    *linux*) tar -C "$OUT" -czf "$OUT/$name.tar.gz" "$name" ;;
    *) (cd "$OUT" && zip -qr "$name.zip" "$name") ;;
  esac
  rm -rf "$dir"
}

# Risorse Windows (icona e informazioni di versione) con la versione corrente.
if command -v go-winres >/dev/null || [ -x "$HOME/go/bin/go-winres" ]; then
  WINRES=$(command -v go-winres || echo "$HOME/go/bin/go-winres")
  "$WINRES" make --arch amd64,arm64 --product-version "$VERSION.0" --file-version "$VERSION.0"
fi

# linuxshare DEST: menu (.desktop), tipo di file e icone per Linux.
linuxshare() {
  local d=$1
  install -Dm644 packaging/linux/it.guidocauli.datapipe.desktop "$d/applications/it.guidocauli.datapipe.desktop"
  install -Dm644 packaging/linux/datapipe-mime.xml "$d/mime/packages/datapipe.xml"
  install -Dm644 assets/icon/datapipe.svg "$d/icons/hicolor/scalable/apps/datapipe.svg"
  for s in 16 24 32 48 64 128 256 512; do
    install -Dm644 "assets/icon/png/datapipe-$s.png" "$d/icons/hicolor/${s}x${s}/apps/datapipe.png"
  done
}

# Linux: amd64 con GUI, arm64 senza GUI nativa; install.sh installa menu e icone.
mkdir -p "$OUT/datapipe-linux/amd64" "$OUT/datapipe-linux/arm64"
build linux amd64 1 "$OUT/datapipe-linux/amd64/datapipe"
build linux arm64 0 "$OUT/datapipe-linux/arm64/datapipe"
linuxshare "$OUT/datapipe-linux/share"
install -m755 packaging/linux/install.sh "$OUT/datapipe-linux/install.sh"

# Pacchetti .deb, .rpm e Arch (nfpm), se disponibile.
NFPM=$(command -v nfpm || { [ -x "$HOME/go/bin/nfpm" ] && echo "$HOME/go/bin/nfpm"; } || true)
if [ -n "$NFPM" ]; then
  for arch in amd64 arm64; do
    stage=$(mktemp -d)
    cp "$OUT/datapipe-linux/$arch/datapipe" "$stage/datapipe"
    linuxshare "$stage/share"
    mkdir -p "$stage/doc"
    docs_to "$stage/doc"
    sed -e "s#\${STAGE}#$stage#g" -e "s#\${ARCH}#$arch#g" -e "s#\${VERSION}#$VERSION#g" packaging/linux/nfpm.yaml > "$stage/nfpm.yaml"
    for f in deb rpm archlinux; do
      "$NFPM" package -f "$stage/nfpm.yaml" -p "$f" -t "$OUT/" >/dev/null
    done
    rm -rf "$stage"
  done
  echo "pacchetti .deb, .rpm e Arch creati"
fi
pkg datapipe-linux

# Windows: amd64 con GUI (console + finestra), arm64 senza GUI nativa.
mkdir -p "$OUT/datapipe-windows/amd64" "$OUT/datapipe-windows/arm64"
if command -v x86_64-w64-mingw32-gcc >/dev/null; then
  build windows amd64 1 "$OUT/datapipe-windows/amd64/datapipe.exe"
  build windows amd64 1 "$OUT/datapipe-windows/amd64/datapipe-gui.exe" "-H=windowsgui"
else
  build windows amd64 0 "$OUT/datapipe-windows/amd64/datapipe.exe"
fi
build windows arm64 0 "$OUT/datapipe-windows/arm64/datapipe.exe"
cp assets/icon/datapipe.ico "$OUT/datapipe-windows/"

# Installer Windows (NSIS), se disponibile e se c'è la GUI amd64.
if command -v makensis >/dev/null && [ -f "$OUT/datapipe-windows/amd64/datapipe-gui.exe" ]; then
  src=$(mktemp -d)
  cp "$OUT/datapipe-windows/amd64/datapipe.exe" "$OUT/datapipe-windows/amd64/datapipe-gui.exe" assets/icon/datapipe.ico "$src/"
  docs_to "$src"
  pdf=""
  [ -f "$src/DataPipe-manual.pdf" ] && pdf="-DHAVEPDF"
  makensis -V2 $pdf -DVERSION="$VERSION" -DSRCDIR="$src" -DOUTFILE="$PWD/$OUT/datapipe-windows-setup.exe" packaging/windows/datapipe.nsi
  rm -rf "$src"
  echo "installer Windows creato"
fi
pkg datapipe-windows

# macOS: GUI nativa solo compilando su un Mac.
mkdir -p "$OUT/datapipe-macos/amd64" "$OUT/datapipe-macos/arm64"
if [ "$(uname)" = Darwin ]; then
  build darwin amd64 1 "$OUT/datapipe-macos/amd64/datapipe"
  build darwin arm64 1 "$OUT/datapipe-macos/arm64/datapipe"
else
  build darwin amd64 0 "$OUT/datapipe-macos/amd64/datapipe"
  build darwin arm64 0 "$OUT/datapipe-macos/arm64/datapipe"
fi
pkg datapipe-macos

(cd "$OUT" && tar -czf "datapipe-$VERSION-bin.tar.gz" datapipe-linux.tar.gz datapipe-windows.zip datapipe-macos.zip \
  $(ls datapipe-windows-setup.exe *.deb *.rpm *.pkg.tar.zst 2>/dev/null))
echo "DataPipe $VERSION: pacchetti in $OUT/"
ls -1 "$OUT"
