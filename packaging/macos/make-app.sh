#!/usr/bin/env bash
# DataPipe — Guido Cauli <guido.cauli@gmail.com>
# Crea DataPipe.app e datapipe-macos.dmg (da eseguire su macOS):
#   packaging/macos/make-app.sh <versione> <binario amd64> <binario arm64> <cartella di uscita>
# Il binario dell'app è universale (lipo); il .dmg contiene l'app, il
# collegamento ad Applicazioni, README, manuale ed esempi.
set -euo pipefail
VERSION=$1 AMD=$2 ARM=$3 OUT=$4
root=$(cd "$(dirname "$0")/../.." && pwd)
stage=$(mktemp -d)
app="$stage/DataPipe.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/datapipe" "$AMD" "$ARM"
chmod 755 "$app/Contents/MacOS/datapipe"
sed "s/@VERSION@/$VERSION/g" "$root/packaging/macos/Info.plist" > "$app/Contents/Info.plist"
cp "$root/assets/icon/datapipe.icns" "$app/Contents/Resources/datapipe.icns"
printf 'APPL????' > "$app/Contents/PkgInfo"
# firma ad hoc: senza firma l'app su Apple Silicon non parte affatto
codesign --force --deep --sign - "$app"
ln -s /Applications "$stage/Applications"
cp "$root/LICENSE" "$root/README.md" "$root/README.it.md" "$stage/"
cp "$root/docs/manual/en.md" "$stage/MANUAL.md"
cp "$root/docs/manual/it.md" "$stage/MANUALE.md"
# manuali PDF, se build.sh li ha creati (o scaricati dalla release)
for f in "$root/dist/manual/DataPipe-manual.pdf" "$root/dist/manual/DataPipe-manuale.pdf"; do
  if [ -f "$f" ]; then cp "$f" "$stage/"; fi
done
cp -R "$root/examples" "$stage/examples"
mkdir -p "$OUT"
hdiutil create -volname "DataPipe $VERSION" -srcfolder "$stage" -ov -format UDZO "$OUT/datapipe-macos.dmg"
(cd "$stage" && zip -qry "$OUT/datapipe-macos-app.zip" DataPipe.app)
rm -rf "$stage"
echo "creati $OUT/datapipe-macos.dmg e $OUT/datapipe-macos-app.zip"
