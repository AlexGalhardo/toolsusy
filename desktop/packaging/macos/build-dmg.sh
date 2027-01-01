#!/usr/bin/env bash
# Builds a macOS disk image that contains Toolsusy.app. Runs on macOS (hdiutil).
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
repo_root="$(cd "$here/../../.." && pwd)"
[ -f "$desktop" ] || {
	echo "build-dmg: no desktop binary at $desktop" >&2
	exit 1
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
stage="$work/stage"
app="$stage/Toolsusy.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$out"
install -m 0755 "$desktop" "$app/Contents/MacOS/toolsusy"
install -m 0644 "$here/icon.icns" "$app/Contents/Resources/icon.icns"
install -m 0644 "$here/../THIRD_PARTY_LICENSES.txt" "$app/Contents/Resources/THIRD_PARTY_LICENSES.txt"
sed "s/@VERSION@/${version}/g" "$here/Info.plist" >"$app/Contents/Info.plist"

if [ "${BUNDLE_ENGINES:-1}" != "0" ] && [ -f "$repo_root/scripts/fetch-bundled-engines.sh" ]; then
	bash "$repo_root/scripts/fetch-bundled-engines.sh" darwin "$arch" "$app/Contents/Resources/engines"
	# Ad-hoc sign nested bundled Mach-O libraries and binaries before sealing the app bundle.
	if [ -d "$app/Contents/Resources/engines" ]; then
		while IFS= read -r -d '' nested; do
			codesign --force --sign - "$nested"
		done < <(find "$app/Contents/Resources/engines" -type f \( -name "*.dylib" -o -perm -111 \) -print0)
		"$app/Contents/Resources/engines/vtracer/vtracer" --version >/dev/null
		"$app/Contents/Resources/engines/qpdf/bin/qpdf" --version >/dev/null
		"$app/Contents/Resources/engines/homebrew/bin/vips" --version >/dev/null
		"$app/Contents/Resources/engines/homebrew/bin/pdftoppm" -v >/dev/null 2>&1
		GS_LIB="$app/Contents/Resources/engines/homebrew/share/ghostscript/Resource/Init:$app/Contents/Resources/engines/homebrew/share/ghostscript/lib" \
			"$app/Contents/Resources/engines/homebrew/bin/gs" --version >/dev/null
	fi
fi

codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"
ln -s /Applications "$stage/Applications"

dmg="$out/toolsusy-${slug}-darwin-${arch}.dmg"
rm -f "$dmg"
hdiutil create -quiet -volname "Toolsusy" -srcfolder "$stage" -ov -format UDZO "$dmg"
echo "$dmg"
