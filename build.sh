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
#   darwin/*      solo compilando su un Mac (vedi .github/workflows/build.yml)
# Le altre piattaforme sono compilate con -tags nogui: CLI + editor nel browser.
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

pkg() { # nome sistema
  local name=$1 dir="$OUT/$1"
  cp README.md README.it.md "$dir/"
  cp docs/manual/en.md "$dir/MANUAL.md"
  cp docs/manual/it.md "$dir/MANUALE.md"
  cp -r examples "$dir/"
  case "$name" in
    *linux*) tar -C "$OUT" -czf "$OUT/$name.tar.gz" "$name" ;;
    *) (cd "$OUT" && zip -qr "$name.zip" "$name") ;;
  esac
  rm -rf "$dir"
}

# Linux: amd64 con GUI, arm64 senza GUI nativa.
mkdir -p "$OUT/datapipe-linux/amd64" "$OUT/datapipe-linux/arm64"
build linux amd64 1 "$OUT/datapipe-linux/amd64/datapipe"
build linux arm64 0 "$OUT/datapipe-linux/arm64/datapipe"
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

tar -C "$OUT" -czf "$OUT/datapipe-$VERSION-bin.tar.gz" datapipe-linux.tar.gz datapipe-windows.zip datapipe-macos.zip
echo "DataPipe $VERSION: pacchetti in $OUT/"
ls -1 "$OUT"
