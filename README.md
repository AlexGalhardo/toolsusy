<div align="center">

<h1>
  <a href="https://alexgalhardo.github.io/transylo" target="_blank" rel="noopener noreferrer">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="assets/brand/logo-dark-theme.png">
      <img src="assets/brand/logo-light-theme.png" alt="Transylo" width="320">
    </picture>
  </a>
</h1>

<a href="https://github.com/AlexGalhardo/transylo/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexGalhardo/transylo/ci.yml?branch=main&label=tests" alt="Tests"></a>
<a href="https://github.com/AlexGalhardo/transylo/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexGalhardo/transylo/release.yml?label=ci%2Fcd" alt="CI/CD"></a>
<a href="https://github.com/AlexGalhardo/transylo/releases"><img src="https://img.shields.io/github/v/release/AlexGalhardo/transylo?include_prereleases&label=version" alt="Version"></a>
<a href="go.mod"><img src="https://img.shields.io/badge/go-1.27.5-00ADD8?logo=go&logoColor=white" alt="Go 1.27.5"></a>
<a href="LICENSE.md"><img src="https://img.shields.io/github/license/AlexGalhardo/transylo" alt="License"></a>
<a href="https://scorecard.dev/viewer/?uri=github.com/AlexGalhardo/transylo"><img src="https://img.shields.io/ossf-scorecard/github.com/AlexGalhardo/transylo?label=openssf%20scorecard" alt="OpenSSF Scorecard"></a>

### Convert, compress, transcribe and edit your files on your own machine — for you and for your AI agents

Free, open source, and private for **Windows, macOS, Linux, and self-hosted Docker**.

**[Website](https://alexgalhardo.github.io/transylo)**<br/>
**[Download Latest Release](https://github.com/AlexGalhardo/transylo/releases/latest)**<br/>
**[Changelog](CHANGELOG.md)**<br/>
**[Documentation](https://alexgalhardo.github.io/transylo/docs/getting-started/introduction/)**

<br/>

</div>

## 56 file and developer tools in one private workspace

Stop uploading private documents, recordings and images to random converter websites. Drop any file on Home and Transylo shows the exact tools that read it — all running locally on your computer with Go and the [Vukem](https://alexgalhardo.github.io/vukem) framework.

<p align="center">
  <img src="site/public/screens/desktop-home.png" alt="Transylo native desktop home screen showing 56 local tools, quick search, drag-and-drop card, and favourites" width="100%">
</p>

## 24 PDF tools without leaving your machine

Merge, split, extract, remove, organise, rotate and crop pages. Compress, repair, protect, unlock, OCR, fill forms and sign PDFs, or convert Word, PowerPoint, Excel and images into PDF.

<p align="center">
  <img src="site/public/screens/desktop-pdf.png" alt="Transylo Merge PDFs workbench combining documents locally with qpdf" width="100%">
</p>

## Images, sprites, vectorization, audio, video and local transcription

- **Images:** convert and compress PNG, JPEG, WebP, AVIF, GIF, TIFF, BMP and SVG, trace pixel art to SVG, vectorize colour photos and logos to SVG with `vtracer`, OCR images with Tesseract, and split or build sprite sheets.
- **Video & audio:** convert, compress, trim and crop, turn clips into GIFs, extract audio (including M4A, AIFF, AMR and WMA), download from YouTube, Instagram, X and TikTok, and transcribe speech locally with `whisper.cpp` to TXT, SRT and VTT.
- **Archives:** create ZIP, TAR, TAR.GZ and GZ archives, and extract ZIP, TAR, 7z and RAR 5 safely.

<p align="center">
  <img src="site/public/screens/desktop-images.png" alt="Transylo Pixel art to SVG workbench showing finished conversion results and CPU core budget" width="100%">
</p>

## Offline developer, Brazil and LLM utilities

Format, validate and convert JSON, YAML, CSV and XML, check JSON Schema, diff text and JSON, compute hashes and HMACs, decode JWTs, generate passwords and UUIDs/ULIDs, validate CPF/CNPJ, count tokens and estimate LLM costs — without sending a byte anywhere.

<p align="center">
  <img src="site/public/screens/desktop-data.png" alt="Transylo Format, validate and convert data workbench for JSON, YAML, CSV and XML" width="100%">
</p>

## Queue, history, two-factor auth and local controls

Control how many CPU cores parallel batches may use, track every finished or failed run in local SQLite history, protect your account with TOTP two-factor authentication and recovery codes, and check for new releases straight from Settings.

<p align="center">
  <img src="site/public/screens/desktop-settings.png" alt="Transylo Settings screen showing theme, language, CPU core budget, updates, and two-factor authentication" width="100%">
</p>

## Works with your AI assistant

Every pipeline tool is also available through the [CLI](https://alexgalhardo.github.io/transylo/docs/agents/cli/), the [REST API](https://alexgalhardo.github.io/transylo/docs/api/overview/) (`/docs`), a Telegram bot, and a built-in [MCP server](https://alexgalhardo.github.io/transylo/docs/mcp/overview/) scoped by API key abilities.

```bash
claude mcp add transylo -e TRANSYLO_API_KEY=your-key -- transylo mcp
```

## Self-hosting & licences

Run the desktop app directly or deploy the self-hosted web app with Docker Compose (`compose.yaml`):

- [Introduction](https://alexgalhardo.github.io/transylo/docs/getting-started/introduction/) & [Quick start](https://alexgalhardo.github.io/transylo/docs/getting-started/quick-start/)
- [Desktop guide](https://alexgalhardo.github.io/transylo/docs/guide/desktop/) & [Docker self-hosting](https://alexgalhardo.github.io/transylo/docs/self-hosting/docker/)
- [Configuration reference](https://alexgalhardo.github.io/transylo/docs/reference/configuration/) & [Licences](https://alexgalhardo.github.io/transylo/docs/self-hosting/licences/)

> **Not for commercial use.** Several conversion engines (FFmpeg, Ghostscript, Poppler, ClamAV) are licensed under the GPL or AGPL. Every engine and its exact licence is listed on `/licenses` and in the [licences guide](https://alexgalhardo.github.io/transylo/docs/self-hosting/licences/).

## Contributing & License

To build from source you need Go (see `go.mod`) and [Bun](https://bun.com) 1.5.

- [Contributing guide](CONTRIBUTING.md)
- [Code of conduct](CODE_OF_CONDUCT.md)
- [Security policy](SECURITY.md)
- [MIT License](LICENSE.md)
