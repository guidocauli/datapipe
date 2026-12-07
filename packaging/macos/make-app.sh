#!/usr/bin/env bash
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
# Crea PipeNode Studio.app, l'installer pipenode-macos.pkg e pipenode-macos.dmg
# (da eseguire su macOS):
#   packaging/macos/make-app.sh <versione> <binario amd64> <binario arm64> <cartella di uscita>
# Il binario dell'app è universale (lipo). Gli esempi sono anche dentro l'app
# (Contents/Resources/examples) e incorporati nel programma (Apri esempio…).
# L'installer copia l'app in Applicazioni e documentazione ed esempi in
# Library/PipeNodeStudio: per tutti gli utenti (/Applications, /Library/PipeNodeStudio)
# o solo per l'utente attuale (~/Applications, ~/Library/PipeNodeStudio).
# Il .dmg contiene l'installer, l'app con il collegamento ad Applicazioni,
# la cartella Examples, README e manuali.
set -euo pipefail
VERSION=$1 AMD=$2 ARM=$3 OUT=$4
root=$(cd "$(dirname "$0")/../.." && pwd)
stage=$(mktemp -d)
app="$stage/PipeNode Studio.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/pipenode" "$AMD" "$ARM"
chmod 755 "$app/Contents/MacOS/pipenode"
sed "s/@VERSION@/$VERSION/g" "$root/packaging/macos/Info.plist" > "$app/Contents/Info.plist"
cp "$root/assets/icon/pipenode.icns" "$app/Contents/Resources/pipenode.icns"
printf 'APPL????' > "$app/Contents/PkgInfo"
# esempi dentro l'app: viaggiano sempre con il programma
cp -R "$root/examples" "$app/Contents/Resources/examples"
rm -rf "$app/Contents/Resources/examples/generate.py" "$app/Contents/Resources/examples/examples.go" \
  "$app/Contents/Resources/examples/examples_test.go"
find "$app/Contents/Resources/examples" \( -name results -o -name .pipenode \) -type d -prune -exec rm -rf {} +
# firma ad hoc: senza firma l'app su Apple Silicon non parte affatto
codesign --force --deep --sign - "$app"
# documentazione comune a .pkg e .dmg
docs=$(mktemp -d)
cp "$root/LICENSE" "$root/README.md" "$root/README.it.md" "$docs/"
cp "$root/docs/manual/en.md" "$docs/MANUAL.md"
cp "$root/docs/manual/it.md" "$docs/MANUALE.md"
# manuali PDF, se build.sh li ha creati (o scaricati dalla release)
for f in "$root/dist/manual/PipeNodeStudio-manual.pdf" "$root/dist/manual/PipeNodeStudio-manuale.pdf"; do
  if [ -f "$f" ]; then cp "$f" "$docs/"; fi
done

# installer .pkg: Applications/PipeNode Studio.app e Library/PipeNodeStudio/{examples,doc}
pkgroot=$(mktemp -d)
mkdir -p "$pkgroot/Applications" "$pkgroot/Library/PipeNodeStudio"
cp -R "$app" "$pkgroot/Applications/"
cp -R "$app/Contents/Resources/examples" "$pkgroot/Library/PipeNodeStudio/examples"
cp -R "$docs" "$pkgroot/Library/PipeNodeStudio/doc"
pkgs=$(mktemp -d)
cat > "$pkgs/components.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><array><dict>
  <key>RootRelativeBundlePath</key><string>Applications/PipeNode Studio.app</string>
  <key>BundleIsRelocatable</key><false/>
  <key>BundleIsVersionChecked</key><false/>
  <key>BundleHasStrictIdentifier</key><true/>
  <key>BundleOverwriteAction</key><string>upgrade</string>
</dict></array></plist>
PLIST
pkgbuild --root "$pkgroot" --install-location / --identifier it.guidocauli.pns \
  --version "$VERSION" --component-plist "$pkgs/components.plist" "$pkgs/pipenode.pkg" >/dev/null
sed -e "s/@VERSION@/$VERSION/g" "$root/packaging/macos/distribution.xml" > "$pkgs/distribution.xml"
mkdir -p "$OUT"
res=$(mktemp -d)
cp -R "$root/packaging/macos/resources/." "$res/"
cp "$root/LICENSE" "$res/LICENSE.txt"
productbuild --distribution "$pkgs/distribution.xml" --package-path "$pkgs" \
  --resources "$res" "$OUT/pipenode-macos.pkg"

# .dmg: installer, app + Applicazioni, Examples, documentazione
ln -s /Applications "$stage/Applications"
cp "$OUT/pipenode-macos.pkg" "$stage/Install PipeNode Studio.pkg"
cp -R "$app/Contents/Resources/examples" "$stage/Examples"
cp -R "$docs/." "$stage/"
hdiutil create -volname "PipeNode Studio $VERSION" -srcfolder "$stage" -ov -format UDZO "$OUT/pipenode-macos.dmg"
(cd "$stage" && zip -qry "$OUT/pipenode-macos-app.zip" "PipeNode Studio.app")
rm -rf "$stage" "$pkgroot" "$pkgs" "$docs" "$res"
echo "creati $OUT/pipenode-macos.pkg, $OUT/pipenode-macos.dmg e $OUT/pipenode-macos-app.zip"
