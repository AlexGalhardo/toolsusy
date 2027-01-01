#!/usr/bin/env bash
# Fetches, verifies (by pinned version + SHA-256), and bundles the full offline
# conversion engine suite shipped inside Toolsusy desktop releases:
#   - macOS arm64:   vtracer 1.1.0, qpdf 12.4.4, libvips, Poppler, Ghostscript
#   - Linux amd64:   vtracer 1.1.0, qpdf 12.4.4, libvips, Poppler, Ghostscript
#   - Windows amd64: vtracer 1.1.0, qpdf 12.4.4, libvips 8.19.0, Poppler 26.09.0-0, Ghostscript 10.08.1
#
# Optional heavy suites (OCRmyPDF, LibreOffice) remain on-demand via the
# 1-click in-app engine installer in Settings -> Conversion engines.
#
# usage: fetch-bundled-engines.sh <darwin|linux|windows> <amd64|arm64> <output dir>
set -euo pipefail

if [ $# -ne 3 ]; then
	echo "usage: fetch-bundled-engines.sh <darwin|linux|windows> <amd64|arm64> <output dir>" >&2
	exit 2
fi

os="$1"
arch="$2"
dest="$3"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

VTRACER_VERSION="1.1.0"
QPDF_VERSION="12.4.4"
LIBVIPS_VERSION="8.19.0"
POPPLER_WIN_VERSION="26.09.0-0"
GS_WIN_TAG="gs10081"
GS_WIN_NUM="10081"

mkdir -p "$dest"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

verify_sha256() {
	local file="$1"
	local expected="$2"
	local actual=""
	if command -v sha256sum >/dev/null 2>&1; then
		actual="$(sha256sum "$file" | awk '{print $1}')"
	elif command -v shasum >/dev/null 2>&1; then
		actual="$(shasum -a 256 "$file" | awk '{print $1}')"
	else
		echo "fetch-bundled-engines: need sha256sum or shasum" >&2
		exit 1
	fi
	if [ "$actual" != "$expected" ]; then
		echo "fetch-bundled-engines: SHA-256 mismatch for $(basename "$file"): expected $expected, got $actual" >&2
		exit 1
	fi
}

download_verified() {
	local url="$1"
	local expected_sha="$2"
	local out_file="$3"
	echo "fetch-bundled-engines: downloading $(basename "$out_file")..." >&2
	curl -fsSL --retry 3 --retry-delay 2 --proto "=https" --proto-redir "=https" -o "$out_file" "$url"
	verify_sha256 "$out_file" "$expected_sha"
}

extract_zip() {
	local archive="$1"
	local target="$2"
	mkdir -p "$target"
	if command -v unzip >/dev/null 2>&1; then
		unzip -q "$archive" -d "$target"
	elif command -v 7z >/dev/null 2>&1; then
		7z x -y "-o$target" "$archive" >/dev/null
	elif command -v powershell.exe >/dev/null 2>&1; then
		local win_arc win_dst
		win_arc="$(cygpath -w "$archive")"
		win_dst="$(cygpath -w "$target")"
		powershell.exe -NoProfile -Command "Expand-Archive -LiteralPath '$win_arc' -DestinationPath '$win_dst' -Force"
	else
		echo "fetch-bundled-engines: need unzip, 7z, or powershell.exe" >&2
		exit 1
	fi
}

case "${os}/${arch}" in
darwin/arm64)
	# 1. vtracer (MIT)
	arc="$work/vtracer.tar.gz"
	download_verified \
		"https://github.com/visioncortex/vtracer/releases/download/${VTRACER_VERSION}/vtracer-aarch64-apple-darwin.tar.gz" \
		"a6b8c12d4961015b807b66b2282a3c857c9d686020d66af813e872ff5d85dca4" \
		"$arc"
	mkdir -p "$dest/vtracer"
	tar -xzf "$arc" -C "$work"
	bin="$(find "$work" -maxdepth 3 -name vtracer -type f | head -n 1)"
	[ -n "$bin" ] || { echo "fetch-bundled-engines: vtracer binary missing" >&2; exit 1; }
	install -m 0755 "$bin" "$dest/vtracer/vtracer"

	# 2. qpdf (Apache-2.0, self-contained @rpath/libqpdf.dylib)
	qarc="$work/qpdf.zip"
	download_verified \
		"https://github.com/qpdf/qpdf/releases/download/v${QPDF_VERSION}/qpdf-${QPDF_VERSION}-bin-macos-arm64.zip" \
		"135c637c7219a18d246360b31c4fde0d6bafb618efab39a19e9fa205bdfad1eb" \
		"$qarc"
	extract_zip "$qarc" "$work/qpdf-raw"
	mkdir -p "$dest/qpdf/bin" "$dest/qpdf/lib"
	qbin="$(find "$work/qpdf-raw" -name qpdf -type f | head -n 1)"
	[ -n "$qbin" ] || { echo "fetch-bundled-engines: qpdf binary missing" >&2; exit 1; }
	install -m 0755 "$qbin" "$dest/qpdf/bin/qpdf"
	qlib_dir="$(dirname "$qbin")/../lib"
	cp -a "$qlib_dir"/libqpdf*.dylib "$dest/qpdf/lib/"

	# 3-5. libvips (LGPL-2.1+), Poppler (GPL-2.0+), Ghostscript (AGPL-3.0+)
	# Relocated into self-contained @loader_path dylibs with zero /opt/homebrew refs.
	python3 "$here/bundle-macos-engines.py" "$dest/homebrew"
	;;

linux/amd64)
	# 1. vtracer (MIT, static musl)
	arc="$work/vtracer.tar.gz"
	download_verified \
		"https://github.com/visioncortex/vtracer/releases/download/${VTRACER_VERSION}/vtracer-x86_64-unknown-linux-musl.tar.gz" \
		"e1551c28b94a617b865b9cacb2c155e8ef6015c5298b1754cf8762feff13d6d5" \
		"$arc"
	mkdir -p "$dest/vtracer"
	tar -xzf "$arc" -C "$work"
	bin="$(find "$work" -maxdepth 3 -name vtracer -type f | head -n 1)"
	[ -n "$bin" ] || { echo "fetch-bundled-engines: vtracer binary missing" >&2; exit 1; }
	install -m 0755 "$bin" "$dest/vtracer/vtracer"

	# 2. qpdf (Apache-2.0)
	qarc="$work/qpdf.zip"
	download_verified \
		"https://github.com/qpdf/qpdf/releases/download/v${QPDF_VERSION}/qpdf-${QPDF_VERSION}-bin-linux-x86_64.zip" \
		"97a6a97d983827e9e89694b02936c41bd832af0646a7dd0058825cb4f6da4f04" \
		"$qarc"
	extract_zip "$qarc" "$work/qpdf-raw"
	mkdir -p "$dest/qpdf/bin" "$dest/qpdf/lib"
	qbin="$(find "$work/qpdf-raw" -name qpdf -type f | head -n 1)"
	[ -n "$qbin" ] || { echo "fetch-bundled-engines: qpdf binary missing" >&2; exit 1; }
	install -m 0755 "$qbin" "$dest/qpdf/bin/qpdf"
	qlib_dir="$(dirname "$qbin")/../lib"
	if [ -d "$qlib_dir" ]; then
		cp -a "$qlib_dir"/libqpdf.so* "$dest/qpdf/lib/"
	fi

	# 3-5. libvips (LGPL-2.1+), Poppler (GPL-2.0+), Ghostscript (AGPL-3.0+)
	python3 "$here/bundle-linux-engines.py" "$dest/system"
	;;

windows/amd64)
	# 1. vtracer (MIT)
	arc="$work/vtracer.zip"
	download_verified \
		"https://github.com/visioncortex/vtracer/releases/download/${VTRACER_VERSION}/vtracer-x86_64-pc-windows-msvc.zip" \
		"35be4cefa831da55f9c32327ac633f2596f59810cf6e6aa942f89df1f494204e" \
		"$arc"
	extract_zip "$arc" "$work/vtracer-raw"
	mkdir -p "$dest/vtracer"
	bin="$(find "$work/vtracer-raw" -iname vtracer.exe -type f | head -n 1)"
	[ -n "$bin" ] || { echo "fetch-bundled-engines: vtracer.exe missing" >&2; exit 1; }
	cp "$bin" "$dest/vtracer/vtracer.exe"

	# 2. qpdf (Apache-2.0 — runtime bin/ only, no headers/docs)
	qarc="$work/qpdf.zip"
	download_verified \
		"https://github.com/qpdf/qpdf/releases/download/v${QPDF_VERSION}/qpdf-${QPDF_VERSION}-mingw64.zip" \
		"d169daa7986b9da34e336e6f8be10b873f65ae39cf280658f16e168230c00f7f" \
		"$qarc"
	extract_zip "$qarc" "$work/qpdf-raw"
	qbin="$(find "$work/qpdf-raw" -iname qpdf.exe -type f | head -n 1)"
	[ -n "$qbin" ] || { echo "fetch-bundled-engines: qpdf.exe missing" >&2; exit 1; }
	qbin_dir="$(dirname "$qbin")"
	mkdir -p "$dest/qpdf/bin"
	cp "$qbin_dir"/qpdf.exe "$dest/qpdf/bin/"
	cp "$qbin_dir"/*.dll "$dest/qpdf/bin/"

	# 3. libvips (LGPL-2.1+ — runtime bin/ DLLs + vips.exe + vipsheader.exe)
	varc="$work/libvips.zip"
	download_verified \
		"https://github.com/libvips/build-win64-mxe/releases/download/v${LIBVIPS_VERSION}/vips-dev-x64-web-${LIBVIPS_VERSION}.zip" \
		"daf0c7323d890263dddc20bbaa769bd42d01a7c499b146accb805ae2727f69f5" \
		"$varc"
	extract_zip "$varc" "$work/vips-raw"
	vbin="$(find "$work/vips-raw" -iname vips.exe -type f | head -n 1)"
	[ -n "$vbin" ] || { echo "fetch-bundled-engines: vips.exe missing" >&2; exit 1; }
	vbin_dir="$(dirname "$vbin")"
	mkdir -p "$dest/libvips/bin"
	cp "$vbin_dir"/vips.exe "$vbin_dir"/vipsheader.exe "$dest/libvips/bin/"
	cp "$vbin_dir"/*.dll "$dest/libvips/bin/"

	# 4. Poppler (GPL-2.0+ — pdftoppm.exe, pdftotext.exe, DLLs, share/poppler)
	parc="$work/poppler.zip"
	download_verified \
		"https://github.com/oschwartz10612/poppler-windows/releases/download/v${POPPLER_WIN_VERSION}/Release-${POPPLER_WIN_VERSION}.zip" \
		"7a6f256a0ddf7536182246a5733331bf4677cbcc34f4663774947ad34556c8d0" \
		"$parc"
	extract_zip "$parc" "$work/poppler-raw"
	pbin="$(find "$work/poppler-raw" -iname pdftoppm.exe -type f | head -n 1)"
	[ -n "$pbin" ] || { echo "fetch-bundled-engines: pdftoppm.exe missing" >&2; exit 1; }
	pbin_dir="$(dirname "$pbin")"
	mkdir -p "$dest/poppler/bin"
	cp "$pbin_dir"/pdftoppm.exe "$pbin_dir"/pdftotext.exe "$dest/poppler/bin/"
	cp "$pbin_dir"/*.dll "$dest/poppler/bin/"
	pshare="$(find "$work/poppler-raw" -type d -path "*/share/poppler" | head -n 1)"
	if [ -n "$pshare" ]; then
		mkdir -p "$dest/poppler/share"
		cp -R "$pshare" "$dest/poppler/share/poppler"
	fi

	# 5. Ghostscript (AGPL-3.0+ — extracted from official Artifex NSIS archive via 7z)
	gsarc="$work/gs${GS_WIN_NUM}w64.exe"
	download_verified \
		"https://github.com/ArtifexSoftware/ghostpdl-downloads/releases/download/${GS_WIN_TAG}/gs${GS_WIN_NUM}w64.exe" \
		"e661bfbbbbbd3935a5b6f26dd5e5856e3b1434288178a1132be1cdd5fc28adb8" \
		"$gsarc"
	mkdir -p "$work/gs-raw"
	if command -v 7z >/dev/null 2>&1; then
		7z x -y "-o$work/gs-raw" "$gsarc" >/dev/null
	else
		echo "fetch-bundled-engines: 7z is required on Windows to unpack Ghostscript" >&2
		exit 1
	fi
	gsbin="$(find "$work/gs-raw" -iname gswin64c.exe -type f | head -n 1)"
	[ -n "$gsbin" ] || { echo "fetch-bundled-engines: gswin64c.exe missing" >&2; exit 1; }
	gsbin_dir="$(dirname "$gsbin")"
	gs_root="$(cd "$gsbin_dir/.." && pwd)"
	mkdir -p "$dest/gs/bin"
	cp "$gsbin_dir"/gswin64c.exe "$gsbin_dir"/gsdll64.dll "$dest/gs/bin/"
	[ -d "$gs_root/lib" ] && cp -R "$gs_root/lib" "$dest/gs/lib"
	[ -d "$gs_root/Resource" ] && cp -R "$gs_root/Resource" "$dest/gs/Resource"
	;;

*)
	echo "fetch-bundled-engines: no bundled engine profile for ${os}/${arch} (skipping)" >&2
	;;
esac
