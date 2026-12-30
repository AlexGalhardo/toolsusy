# Production image: Vite assets, a static Go binary, the conversion engines,
# a non-root runtime.
#
# The runtime is Debian rather than Alpine, which the vukem scaffold uses, for
# three reasons that are all about the engines:
#
#   * yt-dlp ships one official Linux binary, built against glibc. On musl it
#     does not start at all.
#   * Debian's ffmpeg is the GPL build, with the encoders this project needs.
#     Alpine's is built without several of them.
#   * prlimit comes from util-linux, which is how every engine gets its memory,
#     CPU and file-size limits (internal/engine/sandbox_linux.go explains why
#     Go cannot apply them itself).
#
# That costs image size. docs/deployment.md records the figure and why it is
# accepted.
#
# https://alexgalhardo.github.io/vukem/docs/deployment/docker-and-railway

FROM oven/bun:1.5.0-alpine@sha256:7e147893b5d516a55e86dddb9e2613c9ff255533f43d88ae870f5fc86e897645 AS assets
WORKDIR /src
COPY package.json bun.lock* ./
COPY scripts/require-bun.mjs scripts/
RUN bun install --frozen-lockfile
COPY . .
RUN bun run build

FROM golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
# Retried, because proxy.golang.org drops an HTTP/2 stream often enough to fail
# a build on its own — "stream error: stream ID 247; INTERNAL_ERROR; received
# from peer" took down the image build for the merge of #23. A module download
# is pure network and go.sum pins what comes back, so trying again risks
# nothing and the third failure is still the build's.
RUN set -e; \
	for attempt in 1 2 3; do \
		if go mod download; then exit 0; fi; \
		echo "go mod download failed (attempt $attempt of 3)"; \
		sleep 5; \
	done; \
	exit 1
COPY . .
COPY --from=assets /src/resources/public/build resources/public/build
# Same tags as vukem build: .buildtags lists them (one per line or
# comma-separated, "#" comments); --minimal apps put vukem_nosqlite there.
RUN tags="$(sed 's/#.*//' .buildtags 2>/dev/null | tr -s ', \t\r\n' ',' | sed 's/^,//; s/,$//')" \
	&& go build -trimpath -ldflags="-s -w" -tags "$tags" -o /out/app ./cmd/app

# vtracer (colour raster image to SVG) is fetched as a prebuilt static musl
# binary in its own stage, pinned by version and SHA-256.
FROM debian:trixie-slim@sha256:a29215f6a35e51e22adffa17f89e9d2ef06214e64a2bad10d765c46aea49f11f AS vtracer
ARG VTRACER_VERSION=1.1.0
ARG VTRACER_SHA256=e1551c28b94a617b865b9cacb2c155e8ef6015c5298b1754cf8762feff13d6d5
RUN apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates curl \
	&& curl -fsSLo /tmp/vtracer.tar.gz \
		"https://github.com/visioncortex/vtracer/releases/download/${VTRACER_VERSION}/vtracer-x86_64-unknown-linux-musl.tar.gz" \
	&& echo "${VTRACER_SHA256}  /tmp/vtracer.tar.gz" | sha256sum -c - \
	&& tar -xzf /tmp/vtracer.tar.gz -C /tmp \
	&& chmod 0755 /tmp/vtracer

FROM debian:trixie-slim@sha256:a29215f6a35e51e22adffa17f89e9d2ef06214e64a2bad10d765c46aea49f11f

# Every engine is pinned to the exact Debian version, never a distro default
# and never "latest" (.agents/rules/engines.md). A pin can leave the mirror
# when Debian supersedes it; docs/deployment.md says how to refresh one and how
# to build against snapshot.debian.org meanwhile.
#
#   libvips-tools  raster images, the primary image engine
#   ghostscript    PDF, AGPL-3.0-or-later
#   poppler-utils  PDF text and page extraction
#   qpdf           PDF structure: split, merge, rotate, encrypt, forms
#   libreoffice    Word, Excel and PowerPoint to PDF, MPL-2.0 with LGPL parts
#   ocrmypdf       scans to searchable PDF, MPL-2.0, driving Tesseract (Apache-2.0)
#   clamav         uploaded-file scanning
#   util-linux     prlimit, which applies every engine's resource limits
ARG LIBVIPS_VERSION=8.16.1-1+deb13u2
ARG GHOSTSCRIPT_VERSION=10.05.1~dfsg-1+deb13u3
ARG POPPLER_VERSION=25.03.0-5+deb13u4
ARG QPDF_VERSION=12.2.0-1
ARG LIBREOFFICE_VERSION=4:26.8.3.1-0+deb13u1
ARG FONTS_LIBERATION_VERSION=1:2.1.5-3
ARG FONTS_DEJAVU_VERSION=2.37-8
ARG OCRMYPDF_VERSION=16.7.0+dfsg1-3
ARG TESSERACT_VERSION=5.5.0-1+b1
ARG TESSERACT_LANG_VERSION=1:4.1.0-2
ARG CLAMAV_VERSION=1.4.6+dfsg-1~deb13u1
ARG UTIL_LINUX_VERSION=2.41.5-0+deb13u1
# A security update Debian published after the pinned base image was built, so
# the image ships it rather than waiting for the next base digest. Installing
# it by name keeps every other package at the digest's version: a blanket
# apt-get upgrade would unpin the whole image.
ARG LIBLZMA_VERSION=5.8.1-1+deb13u2

RUN apt-get update \
	&& apt-get install -y --no-install-recommends \
		ca-certificates \
		tzdata \
		"libvips-tools=${LIBVIPS_VERSION}" \
		"ghostscript=${GHOSTSCRIPT_VERSION}" \
		"poppler-utils=${POPPLER_VERSION}" \
		"qpdf=${QPDF_VERSION}" \
		"libreoffice-writer=${LIBREOFFICE_VERSION}" \
		"libreoffice-calc=${LIBREOFFICE_VERSION}" \
		"libreoffice-impress=${LIBREOFFICE_VERSION}" \
		"fonts-liberation=${FONTS_LIBERATION_VERSION}" \
		"fonts-dejavu-core=${FONTS_DEJAVU_VERSION}" \
		"ocrmypdf=${OCRMYPDF_VERSION}" \
		"tesseract-ocr=${TESSERACT_VERSION}" \
		"tesseract-ocr-eng=${TESSERACT_LANG_VERSION}" \
		"tesseract-ocr-por=${TESSERACT_LANG_VERSION}" \
		"clamav=${CLAMAV_VERSION}" \
		"util-linux=${UTIL_LINUX_VERSION}" \
		"liblzma5=${LIBLZMA_VERSION}" \
	&& rm -rf /var/lib/apt/lists/* \
	&& useradd --system --no-create-home --uid 10001 app \
	&& mkdir -p /app/storage /app/work \
	&& chown app:app /app/storage /app/work

COPY --from=vtracer /tmp/vtracer /usr/local/bin/vtracer

WORKDIR /app
COPY --from=build /out/app /app/app
USER app

# Release builds pass APP_VERSION from the tag so /health and traces report
# which build answered; local builds leave it empty.
ARG APP_VERSION=""

# The platform's PORT overrides this one; HOST=0.0.0.0 makes the server
# reachable from outside the container. Pass secrets at runtime, never here.
#
# WORK_DIR (and ENGINE_WORKDIR for compatibility) is on the image's own
# filesystem rather than /tmp: a conversion writes large intermediate files,
# and /tmp is a tmpfs on several platforms, which would put them in RAM.
ENV APP_ENV=production \
	APP_VERSION=${APP_VERSION} \
	HOST=0.0.0.0 \
	PORT=3000 \
	LOG_FORMAT=json \
	WORK_DIR=/app/work \
	ENGINE_WORKDIR=/app/work
EXPOSE 3000

# /health touches nothing, so a failing probe means the process is not serving.
# The image has no curl, but it has bash: the probe opens a TCP connection to
# the port the server listens on and reads the status line. start-period
# covers the engine version probes at boot.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
	CMD ["bash", "-c", "exec 3<>/dev/tcp/127.0.0.1/${PORT:-3000} && printf 'GET /health HTTP/1.0\\r\\n\\r\\n' >&3 && head -n1 <&3 | grep -q ' 200 '"]

LABEL org.opencontainers.image.source="https://github.com/AlexGalhardo/toolsusy" \
      org.opencontainers.image.url="https://alexgalhardo.github.io/toolsusy/" \
      org.opencontainers.image.title="Toolsusy" \
      org.opencontainers.image.description="Open-source file conversion toolbox for humans and AI agents"

# The app logs every engine's resolved path and version at startup and refuses
# to start when a required one is missing, so a broken image fails the deploy
# rather than the first conversion that needs it.
ENTRYPOINT ["/app/app"]
