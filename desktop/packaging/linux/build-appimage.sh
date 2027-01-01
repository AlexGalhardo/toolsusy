#!/usr/bin/env bash
# Builds toolsusy-<version>-linux-amd64.AppImage from the desktop binary.
# Dots in the version become hyphens: 0.7.0 is toolsusy-0-7-0-linux-amd64.AppImage.
# appimagetool 1.9.1 is downloaded and checked before it runs.
set -euo pipefail

if [ $# -ne 3 ]; then
	echo "usage: build-appimage.sh <desktop binary> <version> <output directory>" >&2
	exit 2
fi

desktop="$1"
version="${2#v}"
slug="${version//./-}"
out="$3"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$here/../../.." && pwd)"

[ -f "$desktop" ] || {
	echo "build-appimage: no desktop binary at $desktop" >&2
	exit 1
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

url="https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage"
sum="ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0"
tool="${APPIMAGETOOL:-}"
if [ -z "$tool" ]; then
	tool="$work/appimagetool"
	curl -fsSL -o "$tool" "$url"
	echo "$sum  $tool" | sha256sum -c -
	chmod +x "$tool"
fi

appdir="$work/toolsusy.AppDir"
mkdir -p "$appdir/usr/bin" "$appdir/usr/share/doc/toolsusy" "$out"
install -m 0755 "$desktop" "$appdir/usr/bin/toolsusy"
install -m 0755 "$here/AppRun" "$appdir/AppRun"
install -m 0644 "$here/toolsusy.desktop" "$appdir/toolsusy.desktop"
install -m 0644 "$here/toolsusy.png" "$appdir/toolsusy.png"
install -m 0644 "$here/../THIRD_PARTY_LICENSES.txt" "$appdir/usr/share/doc/toolsusy/THIRD_PARTY_LICENSES.txt"

if [ "${BUNDLE_ENGINES:-1}" != "0" ] && [ -f "$repo_root/scripts/fetch-bundled-engines.sh" ]; then
	bash "$repo_root/scripts/fetch-bundled-engines.sh" linux amd64 "$appdir/usr/engines"
	"$appdir/usr/engines/vtracer/vtracer" --version >/dev/null
	LD_LIBRARY_PATH="$appdir/usr/engines/qpdf/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" \
		"$appdir/usr/engines/qpdf/bin/qpdf" --version >/dev/null
fi

file="$out/toolsusy-${slug}-linux-amd64.AppImage"
ARCH=x86_64 APPIMAGE_EXTRACT_AND_RUN=1 "$tool" --no-appstream "$appdir" "$file" >&2
echo "$file"
