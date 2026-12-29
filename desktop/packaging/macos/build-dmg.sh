#!/usr/bin/env bash
# Builds a macOS disk image that contains Transylo.app. Runs on macOS (hdiutil).
# There is no Apple certificate, by the owner's decision, so macOS asks before the
# first start. The ad-hoc signature below identifies nobody: it seals the bundle,
# because macOS calls an unsealed one damaged and offers no way to open it.
set -euo pipefail

if [ $# -ne 4 ]; then
	echo "usage: build-dmg.sh <desktop binary> <version> <amd64|arm64> <output directory>" >&2
	exit 2
fi

desktop="$1"
version="${2#v}"
slug="${version//./-}"
arch="$3"
out="$4"
case "$arch" in
amd64 | arm64) ;;
*)
	echo "build-dmg: unknown architecture $arch" >&2
	exit 2
	;;
esac

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[ -f "$desktop" ] || {
	echo "build-dmg: no desktop binary at $desktop" >&2
	exit 1
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
stage="$work/stage"
app="$stage/Transylo.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$out"
install -m 0755 "$desktop" "$app/Contents/MacOS/transylo"
install -m 0644 "$here/icon.icns" "$app/Contents/Resources/icon.icns"
sed "s/@VERSION@/${version}/g" "$here/Info.plist" >"$app/Contents/Info.plist"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
ln -s /Applications "$stage/Applications"

dmg="$out/transylo-${slug}-darwin-${arch}.dmg"
rm -f "$dmg"
hdiutil create -quiet -volname "Transylo" -srcfolder "$stage" -ov -format UDZO "$dmg"
echo "$dmg"
