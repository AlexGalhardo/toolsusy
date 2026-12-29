#!/usr/bin/env bash
# Runs the engine-dependent Go tests inside the production image, with
# REQUIRE_ENGINES=1 so a missing engine fails the run instead of skipping.
#
#   scripts/engine-tests.sh [image]     # default: toolsusy:local
#
# The image has no Go toolchain, so each package's test binary is compiled
# here for Linux and run in the image from that package's directory.
set -euo pipefail

image="${1:-toolsusy:local}"
packages=(audio compressor downloader editor engine image pdf transcribe video vtracer toolkit cli mcp)
# Inside the repository rather than mktemp: Docker Desktop on Windows cannot
# mount a Git Bash /tmp path.
out="$PWD/.engine-tests"
mkdir -p "$out"
trap 'rm -rf "$out"' EXIT

for pkg in "${packages[@]}"; do
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o "$out/$pkg.test" "./internal/$pkg"
done
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o "$out/tests.test" ./tests
chmod -R a+rX "$out"

MSYS_NO_PATHCONV=1 docker run --rm \
	--cap-add SYS_ADMIN \
	-e REQUIRE_ENGINES=1 \
	-e HOME=/app/work \
	-e TMPDIR=/app/work \
	-v "$PWD":/repo:ro -v "$out":/t:ro \
	--entrypoint sh "$image" -c '
		status=0
		for pkg in '"${packages[*]}"'; do
			echo "== $pkg"
			(cd "/repo/internal/$pkg" && "/t/$pkg.test" -test.count=1) || status=1
		done
		echo "== tests"
		(cd /repo/tests && /t/tests.test -test.count=1 -test.run "TestTheBotsKeyHasNoAbilityItDoesNotUse|TestCompressing|TestTheCompression") || status=1
		exit $status'
