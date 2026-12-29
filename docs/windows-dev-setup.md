# Windows 10/11 Development Environment Setup

This guide documents the optional and recommended local developer tools installed via `winget` on Windows 10/11 so new workstations or fresh sessions can reproduce full local verification (race tests, linting, Inno Setup 7 installer builds, changelog generation, and media/PDF engine tests).

## Core prerequisites

- **Go** (version pinned in `go.mod`)
- **Bun 1.5** (`bun --version`)
- **Node.js** (used by `site/` scripts)
- **Git** and **GitHub CLI (`gh`)**

## Recommended developer and engine tools (`winget`)

| Tool | Winget ID | Purpose in Toolsusy |
| --- | --- | --- |
| **WinLibs GCC (MinGW-w64 UCRT)** | `BrechtSanders.WinLibs.POSIX.UCRT` | Provides `gcc` so `go test -race ./...` and the `.husky/pre-push` hook run locally on Windows. |
| **golangci-lint** | `GolangCI.golangci-lint` | Formats and lints Go packages locally (`.husky/pre-commit` and CI `app` job). |
| **git-cliff** | `orhun.git-cliff` | Generates release changelog entries from Conventional Commits using `cliff.toml`. |
| **Inno Setup 7 (64-bit)** | `JRSoftware.InnoSetup.7` | Provides `ISCC.exe` to compile `desktop/packaging/windows/installer.iss` via `scripts/build-windows.sh`. |
| **FFmpeg (Gyan Full Build)** | `Gyan.FFmpeg` | GPL build with `libx264` enabled so all `internal/editor` and `internal/video` tests pass locally (LGPL builds lack `libx264`). |
| **QPDF** | `QPDF.QPDF` | Structural PDF engine used by PDF unit/integration tests and the native desktop app. |
| **libvips** | `libvips.libvips` | Raster image engine (`vips`, `vipsheader`) used by image conversion/compression tests and the native desktop app. |

## Install all tools with PowerShell

Run in PowerShell on Windows 10/11:

```powershell
$packages = @(
  @{ id = 'GolangCI.golangci-lint'; extra = @() },
  @{ id = 'orhun.git-cliff'; extra = @() },
  @{ id = 'JRSoftware.InnoSetup.7'; extra = @('--scope', 'user') },
  @{ id = 'BrechtSanders.WinLibs.POSIX.UCRT'; extra = @() },
  @{ id = 'Gyan.FFmpeg'; extra = @() },
  @{ id = 'QPDF.QPDF'; extra = @() },
  @{ id = 'libvips.libvips'; extra = @() }
)

foreach ($pkg in $packages) {
  & winget install --exact --id $pkg.id --source winget `
    --accept-package-agreements --accept-source-agreements --silent @($pkg.extra)
}
```

> Note: `BrechtSanders.WinLibs.POSIX.UCRT` extracts tens of thousands of header files and may take 10–20 minutes on Windows with Defender real-time scanning enabled.

## PATH notes

After installing, open a new terminal so the updated User `PATH` takes effect.

1. **Inno Setup 7 (`ISCC.exe`)**: Per-user installs land in `%LOCALAPPDATA%\Programs\Inno Setup 7` (system installs in `C:\Program Files\Inno Setup 7`). Add that directory to your User `PATH` if `ISCC` is not found automatically.
2. **QPDF (`qpdf.exe`)**: Installs to `C:\Program Files\qpdf\bin`. Add it to your User `PATH` if `qpdf` is not found automatically.
3. **FFmpeg precedence**: If another LGPL `ffmpeg` build (without `libx264`) already appears earlier in your `PATH`, move the `Gyan.FFmpeg` `bin` directory ahead of it in User `PATH` so `ffmpeg` resolves to the GPL full build.

## Verification

Run in a fresh PowerShell session:

```powershell
gcc --version
golangci-lint --version
git-cliff --version
ISCC /? | Select-Object -First 2
qpdf --version
vips --version
ffmpeg -hide_banner -encoders 2>&1 | Select-String "libx264"
```

All commands should resolve cleanly and `ffmpeg` should list `libx264`.
