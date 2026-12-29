<div align="center">

<h1>
  <a href="https://alexgalhardo.github.io/toolsusy" target="_blank" rel="noopener noreferrer">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="assets/brand/logo-dark-theme.png">
      <source media="(prefers-color-scheme: light)" srcset="assets/brand/logo-light-theme.png">
      <img src="assets/brand/logo-light-theme.png" alt="Toolsusy" width="320">
    </picture>
  </a>
</h1>

<a href="https://github.com/AlexGalhardo/toolsusy/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexGalhardo/toolsusy/ci.yml?branch=main&label=tests" alt="Tests"></a>
<a href="https://github.com/AlexGalhardo/toolsusy/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexGalhardo/toolsusy/release.yml?label=ci%2Fcd" alt="CI/CD"></a>
<a href="https://github.com/AlexGalhardo/toolsusy/releases"><img src="https://img.shields.io/github/v/release/AlexGalhardo/toolsusy?include_prereleases&label=version" alt="Version"></a>
<a href="go.mod"><img src="https://img.shields.io/badge/go-1.27.5-00ADD8?logo=go&logoColor=white" alt="Go 1.27.5"></a>
<a href="LICENSE.md"><img src="https://img.shields.io/github/license/AlexGalhardo/toolsusy" alt="License"></a>
<a href="https://scorecard.dev/viewer/?uri=github.com/AlexGalhardo/toolsusy"><img src="https://img.shields.io/ossf-scorecard/github.com/AlexGalhardo/toolsusy?label=openssf%20scorecard" alt="OpenSSF Scorecard"></a>

### Convert, compress, transcribe and edit your files on your own machine — for you and for your AI agents

Free, open source, and private for **Windows, macOS, Linux, and self-hosted Docker**.

**[Website](https://alexgalhardo.github.io/toolsusy)**<br/>
**[Download Latest Release](https://github.com/AlexGalhardo/toolsusy/releases/latest)**<br/>
**[Changelog](CHANGELOG.md)**<br/>
**[Documentation](https://alexgalhardo.github.io/toolsusy/docs/introduction/)**

<br/>

</div>

## Home — all 57 local file, API and developer tools

Stop uploading private documents, recordings and images to random converter websites. Drop any file on Home and Toolsusy shows the exact tools that read it — all running locally on your computer with Go and the [Vukem](https://alexgalhardo.github.io/vukem) framework.

<p align="center">
  <img src="site/public/screens/desktop-home.webp" alt="Toolsusy native desktop Home screen listing all 57 local tools, quick search, drag-and-drop card, and favourites" width="100%">
</p>

## Images — convert, compress, OCR, vectorize and sprite sheets

Convert and compress PNG, JPEG, WebP, AVIF, GIF, TIFF, BMP and SVG, trace pixel art to SVG, vectorize colour photos and logos to SVG with `vtracer 1.1.0`, OCR images with Tesseract, and split or build sprite sheets.

<p align="center">
  <img src="site/public/screens/desktop-images.webp" alt="Toolsusy Images category listing conversion, compression, pixel art to SVG, vtracer colour vectorization and sprite sheet tools" width="100%">
</p>

## Video & audio — convert, compress, cut, crop and GIF

Convert video between MP4, WebM, MKV and GIF, convert audio across MP3, WAV, FLAC, Ogg, AAC, M4A, AIFF, AMR and WMA, trim and crop clips, or compress heavy recordings locally with FFmpeg.

<p align="center">
  <img src="site/public/screens/desktop-media.webp" alt="Toolsusy Video and audio category showing conversion, GIF, audio, transcription, downloader, clip and compress tools" width="100%">
</p>

## PDF tools — 24 local PDF operations

Merge, split, extract, remove, organise, rotate and crop pages. Compress, repair, protect, unlock, OCR, fill forms and sign PDFs, or convert Word, PowerPoint, Excel and images into PDF.

<p align="center">
  <img src="site/public/screens/desktop-pdf.webp" alt="Toolsusy PDF tools category listing all 24 local PDF tools" width="100%">
</p>

## Archives — pack and extract safely

Create ZIP, TAR, TAR.GZ and GZ archives, and safely extract ZIP, TAR, 7z (up to 64 MiB dictionary) and RAR 5 with path-traversal and decompression-bomb limits.

<p align="center">
  <img src="site/public/screens/desktop-archives.webp" alt="Toolsusy Archives category showing Create an archive and Extract an archive tools" width="100%">
</p>

## Download media — YouTube, Instagram, X and TikTok

Paste a link, pick video or audio quality, and save straight to your local output folder using `yt-dlp`.

<p align="center">
  <img src="site/public/screens/desktop-download.webp" alt="Toolsusy Download media screen for YouTube, Instagram, X and TikTok" width="100%">
</p>

## Developer, Brazil & LLM tools — 18 instant offline utilities

Format, validate and convert JSON, YAML, CSV and XML, check JSON Schema, diff text and JSON, compute hashes and HMACs, decode JWTs, generate passwords and UUIDs/ULIDs, validate CPF/CNPJ, count tokens and estimate LLM costs — without sending a byte anywhere.

<p align="center">
  <img src="site/public/screens/desktop-dev.webp" alt="Toolsusy Developer tools category listing all offline developer, Brazil and LLM utilities" width="100%">
</p>

## API Client — pure-Go REST, GraphQL, JSON-RPC, gRPC, WebSocket & SSE

Test APIs locally without cloud accounts or Electron bloat: 3-pane workbench with collections, encrypted `{{var}}` environments, GraphQL `__schema` introspection, dynamic gRPC reflection / `.proto`, live WebSocket & SSE streams, cURL / Postman v2.1 / OpenAPI 3.x import, and CI collection runs via `toolsusy collection run`.

<p align="center">
  <img src="site/public/screens/desktop-apiclient.webp" alt="Toolsusy API Client workbench supporting REST, GraphQL, JSON-RPC, gRPC, WebSocket and SSE" width="100%">
</p>

## Transcription — 1-click whisper.cpp install & local speech-to-text

Install the official `whisper.cpp` binary automatically in one click with SHA-256 verification, download speech models (`tiny` through `large-v3-turbo`) with live progress, and transcribe audio or video recordings offline to TXT, SRT and VTT subtitles.

<p align="center">
  <img src="site/public/screens/desktop-transcribe.webp" alt="Toolsusy Transcription screen with 1-click whisper.cpp install, downloadable speech models and TXT, SRT and VTT options" width="100%">
</p>

## Queue & history — rich local SQLite run log

Track every finished or failed conversion and API call locally with exact timestamps, actor attribution (`Human`, `Agent`, `RPA`, `CLI`), duration, size delta, validated `http(s)` Copy/Open Link buttons, and one-click output folder access.

<p align="center">
  <img src="site/public/screens/desktop-history.webp" alt="Toolsusy Queue and history screen with exact timestamps, actor badges, duration and size delta" width="100%">
</p>

## Learn — plain-language format & privacy guides

Understand video, audio, image and PDF formats without jargon, directly inside the desktop app in English, Portuguese and Spanish.

<p align="center">
  <img src="site/public/screens/desktop-learn.webp" alt="Toolsusy Learn screen with built-in format and privacy guides" width="100%">
</p>

## Agents — one-click API keys & MCP setup

Every pipeline tool is also available through the [CLI](https://alexgalhardo.github.io/toolsusy/docs/agents/cli/), the [REST API](https://alexgalhardo.github.io/toolsusy/docs/api/overview/) (`/docs`), a Telegram bot, and a built-in [MCP server](https://alexgalhardo.github.io/toolsusy/docs/mcp/overview/) (`toolsusy mcp`) that talks to a running Toolsusy HTTP server (`TOOLSUSY_URL`, default `http://localhost:3000`). Generate an API key (granting all tool abilities, revocable from Settings/Account) and copy ready-to-paste snippets for Claude Desktop, Claude Code, Cursor and Gemini CLI straight from the **Agents** screen.

<p align="center">
  <img src="site/public/screens/desktop-assistants.webp" alt="Toolsusy Agents screen minting API keys and MCP configs" width="100%">
</p>

```bash
claude mcp add toolsusy -e TOOLSUSY_API_KEY=your-key -- toolsusy mcp
```

## Changelog — in-app release notes

Inspect every new tool, engine upgrade and bug fix directly inside the desktop app.

<p align="center">
  <img src="site/public/screens/desktop-changelog.webp" alt="Toolsusy Changelog screen showing recent releases inside the desktop app" width="100%">
</p>

## Licenses — open-source credits

Every open-source conversion engine, Go library, UI framework and OFL typeface used by Toolsusy is listed with its exact SPDX licence and project website inside the app.

<p align="center">
  <img src="site/public/screens/desktop-licenses.webp" alt="Toolsusy Licenses screen listing open-source engines, libraries and fonts with credits" width="100%">
</p>

## Settings — theme, zoom, language, CPU cores, updates, error reports & 2FA

Switch Light or Dark mode, adjust native interface zoom (`80%`, `100%`, `120%`), toggle fullscreen anytime with `F11`, pick English, Portuguese or Spanish, bound CPU cores for parallel batches, inspect or copy privacy-sanitized local error reports (and optionally file GitHub `auto-report` issues), check GitHub Releases for updates, and protect your account with TOTP two-factor authentication and recovery codes.

<p align="center">
  <img src="site/public/screens/desktop-settings.webp" alt="Toolsusy Settings screen showing theme, interface zoom (80%/100%/120%), language, CPU core budget, error reports, updates, and two-factor authentication" width="100%">
</p>

## Self-hosting & licences

Run the desktop app directly or deploy the self-hosted web app with Docker Compose (`compose.yaml`):

- [Introduction](https://alexgalhardo.github.io/toolsusy/docs/introduction/) & [Quick start](https://alexgalhardo.github.io/toolsusy/docs/quick-start/)
- [Desktop guide](https://alexgalhardo.github.io/toolsusy/docs/guide/desktop/) & [Docker self-hosting](https://alexgalhardo.github.io/toolsusy/docs/self-hosting/docker/)
- [Configuration reference](https://alexgalhardo.github.io/toolsusy/docs/reference/configuration/) & [Licences](https://alexgalhardo.github.io/toolsusy/docs/self-hosting/licences/)

> **Not for commercial use.** Several conversion engines (FFmpeg, Ghostscript, Poppler, ClamAV) are licensed under the GPL or AGPL. Every engine and its exact licence is listed on `/licenses` and in the [licences guide](https://alexgalhardo.github.io/toolsusy/docs/self-hosting/licences/).

## Contributing & License

To build from source you need Go (see `go.mod`) and [Bun](https://bun.com) 1.5.

- [Contributing guide](CONTRIBUTING.md)
- [Code of conduct](CODE_OF_CONDUCT.md)
- [Security policy](SECURITY.md)
- [MIT License](LICENSE.md)
