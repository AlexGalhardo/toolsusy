#!/usr/bin/env bash
# Builds the Windows 10/11 desktop executable, the Inno Setup 7 (x64) installer and the portable zip.
# Needs Inno Setup 7 (ISCC.exe) installed (or on PATH) and zip, 7z, or powershell.exe for the zip.
# usage: build-windows.sh <version X.Y.Z> <output directory>
set -euo pipefail

if [ $# -ne 2 ]; then
	echo "usage: build-windows.sh <version> <output directory>" >&2
	exit 2
fi
version="${1#v}"
slug="${version//./-}"
out="$2"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
numeric="${version%%[-+]*}"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
# The staging directory sits under the output directory, not in /tmp: the native
# iscc.exe and go.exe must see the same files Git Bash created.
work="$out/.stage"
rm -rf "$work"
mkdir -p "$work"
trap 'rm -rf "$work"' EXIT

# native <path>: the path in the form the running OS expects (C:\... on Windows).
native() {
	if command -v cygpath >/dev/null 2>&1; then cygpath -w "$1"; else printf '%s' "$1"; fi
}

iscc_bin=""
candidates=()
if [ -n "${LOCALAPPDATA:-}" ]; then
	if command -v cygpath >/dev/null 2>&1; then
		candidates+=("$(cygpath -u "$LOCALAPPDATA")/Programs/Inno Setup 7/ISCC.exe")
	else
		candidates+=("$LOCALAPPDATA/Programs/Inno Setup 7/ISCC.exe")
	fi
fi
candidates+=(
	"/c/Program Files/Inno Setup 7/ISCC.exe"
	"/c/Program Files (x86)/Inno Setup 7/ISCC.exe"
)
for candidate in "${candidates[@]}"; do
	if [ -x "$candidate" ]; then
		iscc_bin="$candidate"
		break
	fi
done
if [ -z "$iscc_bin" ]; then
	iscc_bin="$(command -v iscc || command -v ISCC || true)"
fi
if [ -z "$iscc_bin" ]; then
	echo "build-windows: Inno Setup 7 (ISCC.exe) not found" >&2
	exit 1
fi
iscc_version="$("$iscc_bin" --version 2>/dev/null | tr -d '\r' | head -n 1 || true)"
if [[ "$iscc_version" != 7.* ]]; then
	echo "build-windows: expected Inno Setup 7 (ISCC.exe), got '${iscc_version:-unknown}' from $iscc_bin" >&2
	exit 1
fi

exe="$work/toolsusy.exe"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags mygo_nowebview,mygo_noinspector -trimpath \
	-ldflags "-s -w -H windowsgui -X main.version=${version}" \
	-o "$(native "$exe")" ./cmd/desktop

setup_base="toolsusy-${slug}-windows-amd64-setup"
setup="$out/${setup_base}.exe"
echo "build-windows: exe   = $exe -> $(native "$exe")"
echo "build-windows: setup = $setup -> $(native "$setup")"
echo "build-windows: iss   = $(native "$here/desktop/packaging/windows/installer.iss")"
ls -l "$exe"
# A PE file starts with "MZ"; a broken build fails here, not on the owner's machine.
[ "$(head -c 2 "$exe")" = "MZ" ] || {
	echo "build-windows: $exe is not a PE file" >&2
	exit 1
}

cp "$here/desktop/packaging/THIRD_PARTY_LICENSES.txt" "$work/THIRD_PARTY_LICENSES.txt"

engines_args=()
zip_items=(toolsusy.exe THIRD_PARTY_LICENSES.txt)
if [ "${BUNDLE_ENGINES:-1}" != "0" ] && [ -f "$here/scripts/fetch-bundled-engines.sh" ]; then
	bash "$here/scripts/fetch-bundled-engines.sh" windows amd64 "$work/engines"
	engines_args+=("/DENGINES_DIR=$(native "$work/engines")")
	zip_items+=(engines)
fi

# MSYS2_ARG_CONV_EXCL stops Git Bash from rewriting /D... flags and paths.
MSYS2_ARG_CONV_EXCL='*' "$iscc_bin" \
	"/DVERSION=$numeric" \
	"/DEXE=$(native "$exe")" \
	"${engines_args[@]}" \
	"/DOUTDIR=$(native "$out")" \
	"/DOUTBASE=$setup_base" \
	"$(native "$here/desktop/packaging/windows/installer.iss")"
ls -l "$setup"

zipfile="$out/toolsusy-${slug}-windows-amd64-portable.zip"
rm -f "$zipfile"
if command -v zip >/dev/null 2>&1; then
	(cd "$work" && zip -qr "$zipfile" "${zip_items[@]}")
elif command -v 7z >/dev/null 2>&1; then
	(cd "$work" && 7z a -tzip -bso0 "$(native "$zipfile")" "${zip_items[@]}")
elif command -v powershell.exe >/dev/null 2>&1; then
	powershell.exe -NoProfile -Command "Compress-Archive -Path '$(native "$work")\\*' -DestinationPath '$(native "$zipfile")' -Force"
else
	echo "build-windows: zip, 7z, or powershell.exe is required to create the portable zip" >&2
	exit 1
fi
ls -l "$out"
