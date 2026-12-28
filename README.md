<div align="center">

<h1>
  <a href="https://alexgalhardo.github.io/transylo" target="_blank" rel="noopener noreferrer">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="assets/brand/logo-dark-theme.png">
      <img src="assets/brand/logo-light-theme.png" alt="Transylo" width="420">
    </picture>
  </a>
</h1>

<a href="https://github.com/AlexGalhardo/transylo/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexGalhardo/transylo/ci.yml?branch=main&label=tests" alt="Tests"></a>
<a href="https://github.com/AlexGalhardo/transylo/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexGalhardo/transylo/release.yml?label=ci%2Fcd" alt="CI/CD"></a>
<a href="https://github.com/AlexGalhardo/transylo/releases"><img src="https://img.shields.io/github/v/release/AlexGalhardo/transylo?include_prereleases&label=version" alt="Version"></a>
<a href="go.mod"><img src="https://img.shields.io/badge/go-1.27.5-00ADD8?logo=go&logoColor=white" alt="Go 1.27.5"></a>
<a href="LICENSE.md"><img src="https://img.shields.io/github/license/AlexGalhardo/transylo" alt="License"></a>
<a href="https://scorecard.dev/viewer/?uri=github.com/AlexGalhardo/transylo"><img src="https://img.shields.io/ossf-scorecard/github.com/AlexGalhardo/transylo?label=openssf%20scorecard" alt="OpenSSF Scorecard"></a>

### Convert, compress and edit your files on your own machine, for you and for your AI agents

<br/>

</div>

<br/>

## Introduction

**Why upload your files to a different website for every conversion, when one tool you run yourself can do it all? This is why Transylo exists.**

Transylo is an open source (MIT), self-hosted file toolbox: a desktop app and a web app, developed together and built with Go and the [Vukem](https://alexgalhardo.github.io/vukem) framework. It is a self-hosted alternative to the hosted file converters, and it is built around the problems that get in the way of working with files:

- **Your files are scattered across converter websites, and each one wants your upload.** One account on a server you run covers the whole [catalogue](https://alexgalhardo.github.io/transylo/docs/concepts/catalogue/):
  - Images: convert, compress, pixel art to SVG, and images to one PDF.
  - Video and audio: convert, compress, cut and crop, video to GIF, and download from YouTube, Instagram, X and TikTok.
  - PDF: merge, split, rotate, crop, compress, protect, unlock, OCR, fill forms and sign, with Word, PowerPoint and Excel to PDF. See the [PDF crop guide](https://alexgalhardo.github.io/transylo/docs/guide/pdf-crop/).
  - Archives and sprite sheets, and more than a dozen developer tools that run in your browser and never upload anything: JSON, YAML, CSV and XML, diff, hashes, JWT, UUID, Base64 and token estimates.
- **Your AI agent cannot use the tools you use.** Agents are first-class users: everything you do in the UI they can do through three surfaces:
  - [Agents overview](https://alexgalhardo.github.io/transylo/docs/agents/overview/).
  - The [CLI](https://alexgalhardo.github.io/transylo/docs/agents/cli/), the [HTTP API](https://alexgalhardo.github.io/transylo/docs/api/overview/) and the [MCP server](https://alexgalhardo.github.io/transylo/docs/mcp/overview/).
- **Your files and keys live in someone else's cloud.** Transylo runs on your machine or on your own server:
  - [Installation](https://alexgalhardo.github.io/transylo/docs/getting-started/installation/) as a [desktop app](https://alexgalhardo.github.io/transylo/docs/guide/desktop/) or with [Docker](https://alexgalhardo.github.io/transylo/docs/self-hosting/docker/).
  - A result lives five minutes and is then deleted, and uploads are scanned for malware.
  - [Configuration](https://alexgalhardo.github.io/transylo/docs/reference/configuration/) is plain environment variables.
- **You want it in the chat you already use.** A Telegram bot serves the tools from a chat, and you sign in on the site, never in the chat.

> **Not for commercial use.** Several conversion engines are licensed under the GPL or the AGPL. Every engine, with its exact licence, is on the `/licenses` page and in the [licences guide](https://alexgalhardo.github.io/transylo/docs/self-hosting/licences/).

New here? Start with the [introduction](https://alexgalhardo.github.io/transylo/docs/getting-started/introduction/) and the [quick start](https://alexgalhardo.github.io/transylo/docs/getting-started/quick-start/).

## Stability

Versions follow SemVer. Transylo is in `0.x`: a minor release may break. See the [changelog](CHANGELOG.md) and the [releases](https://github.com/AlexGalhardo/transylo/releases).

## Contributing

To build from source you need Go (see `go.mod`) and [Bun](https://bun.com) 1.5. Read the [contribution guide](CONTRIBUTING.md) to get started and [`AGENTS.md`](AGENTS.md) for how the team of agents works on this repository.

## Code of conduct

To keep the community welcoming to everyone, please review and follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Security vulnerabilities

If you discover a security vulnerability, please follow the [security policy](SECURITY.md) instead of opening a public issue.

## License

Transylo is open-source software licensed under the [MIT license](LICENSE.md).
