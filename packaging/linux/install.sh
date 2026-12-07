#!/bin/sh
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
#
# Installa PipeNode Studio dal pacchetto Linux: programma, icone, voce nel menu
# delle applicazioni (.desktop) e tipo di file per i .pipe.yaml.
#
#   ./install.sh               per l'utente (~/.local), o per tutti se eseguito da root (/usr/local)
#   ./install.sh --system      per tutti gli utenti, in /usr/local (richiede root)
#   ./install.sh --prefix DIR  in una cartella a scelta
#   ./install.sh --uninstall   rimuove quanto installato (con le stesse opzioni)
set -eu

here=$(cd "$(dirname "$0")" && pwd)
mode=""
prefix=""
uninstall=0
while [ $# -gt 0 ]; do
  case "$1" in
    --user) mode=user ;;
    --system) mode=system ;;
    --prefix) shift; prefix=${1:?--prefix vuole una cartella}; mode=prefix ;;
    --uninstall) uninstall=1 ;;
    -h|--help) sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "opzione sconosciuta: $1" >&2; exit 2 ;;
  esac
  shift
done
if [ -z "$mode" ]; then
  if [ "$(id -u)" = 0 ]; then mode=system; else mode=user; fi
fi
case "$mode" in
  user) prefix=${XDG_DATA_HOME:-$HOME/.local/share}; prefix=${prefix%/share}; bindir=$HOME/.local/bin ;;
  system) prefix=/usr/local; bindir=$prefix/bin
    [ "$(id -u)" = 0 ] || { echo "--system richiede root (sudo $0 --system)" >&2; exit 1; } ;;
  prefix) bindir=$prefix/bin ;;
esac
share=$prefix/share

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "architettura non supportata: $(uname -m)" >&2; exit 1 ;;
esac

files="$bindir/pipenode
$bindir/pns
$share/applications/it.guidocauli.pns.desktop
$share/mime/packages/pipenode.xml
$share/icons/hicolor/scalable/apps/pipenode.svg"
for s in 16 24 32 48 64 128 256 512; do
  files="$files
$share/icons/hicolor/${s}x${s}/apps/pipenode.png"
done

refresh() {
  command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "$share/applications" 2>/dev/null || true
  command -v update-mime-database >/dev/null 2>&1 && update-mime-database "$share/mime" >/dev/null 2>&1 || true
  command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$share/icons/hicolor" 2>/dev/null || true
  command -v xdg-desktop-menu >/dev/null 2>&1 && xdg-desktop-menu forceupdate 2>/dev/null || true
}

if [ "$uninstall" = 1 ]; then
  echo "$files" | while IFS= read -r f; do
    if [ -e "$f" ] || [ -L "$f" ]; then rm -f "$f" && echo "rimosso $f"; fi
  done
  refresh
  echo "PipeNode Studio disinstallato."
  exit 0
fi

src="$here/$arch/pipenode"
[ -x "$src" ] || { echo "binario non trovato: $src" >&2; exit 1; }
install -d "$bindir" "$share/applications" "$share/mime/packages" "$share/icons/hicolor/scalable/apps"
install -m 755 "$src" "$bindir/pipenode"
ln -sf pipenode "$bindir/pns" # scorciatoia
# installazione precedente con il nome DataPipe: si rimuove
old="$bindir/datapipe
$share/applications/it.guidocauli.datapipe.desktop
$share/mime/packages/datapipe.xml
$share/icons/hicolor/scalable/apps/datapipe.svg"
for s in 16 24 32 48 64 128 256 512; do
  old="$old
$share/icons/hicolor/${s}x${s}/apps/datapipe.png"
done
echo "$old" | while IFS= read -r f; do
  [ -e "$f" ] && rm -f "$f" && echo "rimosso $f (DataPipe, nome precedente)"
done
# Exec con il percorso completo: ~/.local/bin non sempre è nel PATH dell'ambiente grafico.
sed "s#^Exec=pipenode#Exec=$bindir/pipenode#" "$here/share/applications/it.guidocauli.pns.desktop" > "$share/applications/it.guidocauli.pns.desktop"
chmod 644 "$share/applications/it.guidocauli.pns.desktop"
install -m 644 "$here/share/mime/packages/pipenode.xml" "$share/mime/packages/pipenode.xml"
install -m 644 "$here/share/icons/hicolor/scalable/apps/pipenode.svg" "$share/icons/hicolor/scalable/apps/pipenode.svg"
for s in 16 24 32 48 64 128 256 512; do
  install -d "$share/icons/hicolor/${s}x${s}/apps"
  install -m 644 "$here/share/icons/hicolor/${s}x${s}/apps/pipenode.png" "$share/icons/hicolor/${s}x${s}/apps/pipenode.png"
done
refresh

echo "PipeNode Studio installato in $bindir/pipenode ($arch)."
[ "$arch" = arm64 ] && echo "Nota: su arm64 PipeNode Studio apre l'editor nel browser (la GUI nativa è solo amd64)."
case ":$PATH:" in
  *":$bindir:"*) ;;
  *) echo "Per usarlo da terminale aggiungi $bindir al PATH." ;;
esac
