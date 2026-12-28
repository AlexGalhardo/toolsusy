# Transylo design

Desktop UI proposal for Transylo, made with the FigCraft MCP, **waiting for the owner's review**. No
UI code was written.

Every file name, size, time, percentage, version, key, code, transcript and release note in the
mockups is a sample. Nothing was measured, and no real person or third-party logo appears. The tools,
their titles and their options come from `app/catalog` and `app/tools`.

## Start here

1. [v1/00-identity/identity.png](./v1/00-identity/identity.png): pick the colour and the logo.
2. [v1/overview.png](./v1/overview.png): every screen on one sheet.
3. [Open questions](#open-questions).

## What is where

| Path | Content |
| --- | --- |
| `tools/figcraft_mcp.py` | FigCraft MCP client, headless, can only read and write inside `design/` |
| `tools/lucide.json`, `tools/LICENSE-lucide.txt` | The icon paths used, from Lucide 1.61.0 (ISC) |
| `tools/snapshot_catalog.py` | Refreshes `v1/catalog.json` from `app/catalog` (read only) |
| `v1/*.py`, `v1/catalog.json` | The scripts that build everything below |
| `v1/00-identity/` | Three proposals: board, `.figcraft` and SVG logos (tile dark, tile light, one colour) |
| `v1/00-design-system/` | Dark and light sheets, their `.figcraft`, and `contrast.md` |
| `v1/desktop-1920x1080/dark/` | Every screen |
| `v1/desktop-1920x1080/light/` | Sign in, create account, home, image convert (2), JSON, settings, update |
| `v1/desktop-1920x1080/*.figcraft` | Editable source, one file per theme |
| `v1/monitors/` | Home, image convert, history and settings on ten sizes, with contact sheets |
| `v1/overview.png` | Contact sheet of all 1920×1080 screens |

The `.figcraft` frames are flat layers at fixed positions: you can edit them, but they do not reflow
inside FigCraft. Responsive behaviour lives in the scripts.

### Screens

| Numbers | Screens |
| --- | --- |
| 01 to 05 | Sign in, create account (first run), 2FA code, backup code (error state), backup codes |
| 06, 07 | Home (tool index) and search |
| 10 to 14 | Image convert: empty, files, running, finished, error |
| 20 to 24 | Video compress: the same five states |
| 30 to 34 | PDF merge: the same five states |
| 40 to 44 | Download media, JSON tool (valid and error), transcription (setup and result) |
| 50 to 54 | Queue and history, Learn, Assistants (MCP), Changelog, Settings |
| 55 to 58 | Update available, downloading, ready to restart, full screen |

## Rebuild

Needs Windows, FigCraft installed (built with `figcraft-cli` 0.20.0;
`FIGCRAFT_CLI` overrides the path) and Python 3.14. No Python packages: text is measured and contact
sheets are composed by FigCraft, and both fonts ship with it.

```bash
python v1/build.py                  # everything, about 35 seconds
python v1/build.py check            # layout check of every screen, theme and size, writes nothing
python v1/build.py screens home     # only the screens matching a name, PNG only
python v1/build.py monitors 5       # one monitor size
python tools/snapshot_catalog.py    # after the catalogue changes
```

`build.py` also has `identity`, `system`, `light`, `screens` and `overview`. Run these from `design/`.

To swap the signature colour, change `ACCENT` in `v1/ds.py` (or set `TRANSYLO_ACCENT` to `cobalt`,
`lagoon` or `orchid`) and rebuild.

## Identity

| Proposal | Dark / light | Verdict |
| --- | --- | --- |
| **A. Cobalt + Route** | `#86abff` / `#2450c4` | Recommended and used in every screen |
| B. Lagoon + Morph | `#4fc9cf` / `#096a73` | Close to the web app today and to the success green |
| C. Orchid + Turn | `#de9bd6` / `#8d2f80` | Most distinctive, reads as a media app, leans to red |

Why A: blue reads as action and stays clear of the three state colours (finished green, warning
amber, failed red); the mark is a T whose bar is an arrow, readable at 16 px, and says what the
product does.

## Design decisions

- **A workbench, not a gallery.** Tool screens always have the same three zones: files on the left,
  options on the right, a run bar at the bottom.
- **Home is an index.** A dense list with formats in line, as the web app decided, plus search,
  category filters, favourites, recent files and a drop target.
- **Two signature elements.** The route (`PNG → WEBP`) and the core meter (one block per CPU core).
- **Offline is visible.** Anything that needs the internet carries a globe or says so in words.
- **State is never colour alone.** Each state has an icon and words.
- **Type.** Inter for words, Liberation Mono for figures and formats, both OFL. Nothing below 12
  physical pixels.
- **Icons.** Lucide only, 1.75 stroke.
- **Theme.** Toggle at the foot of the sidebar with the version, and a System option in Settings.
- **Full screen.** The sidebar folds to an icon rail that keeps the toggle and the version.

### Density by size

The layout unit is scaled per monitor, then the window picks a tier by its width in units.

| Screen | Scale | Tier | Sidebar | Options panel | Home |
| --- | --: | --- | --: | --: | --- |
| 1280×720 | 0.80 | compact | 224 | 340 | 3 columns, favourites as a row |
| 1366×768 | 0.82 | compact | 224 | 340 | 3 columns, favourites as a row |
| 1440×900 | 0.88 | compact | 224 | 340 | 3 columns, favourites as a row |
| 1536×864 | 0.85 | standard | 248 | 380 | 3 columns and right rail |
| 1600×900 | 0.90 | standard | 248 | 380 | 3 columns and right rail |
| 1920×1080 | 1.00 | standard | 248 | 380 | 3 columns and right rail |
| 2560×1440 | 1.20 | standard | 248 | 380 | 4 columns and right rail |
| 2560×1600 | 1.20 | standard | 248 | 380 | 4 columns and right rail |
| 3440×1440 | 1.20 | large | 264 | 440 | 4 columns and right rail, 4 settings columns |
| 3840×2160 | 1.75 | standard | 248 | 380 | 4 columns and right rail |

The sizes are the ten of the reference project's design README. On the smaller ones, lists scroll and
the screen says how much is left.

## Checks

- **Layout** (`build.py check`): text outside the window, text on text, text crossing the edge of a
  box, layers or icons drawn over text, using FigCraft's own text widths. 87 frames, 0 problems. One
  title is shortened with an ellipsis, on purpose, at 1536×864 ("Convert JSON, YAML, CSV and XML").
- **Contrast** (WCAG 2.2 AA): 37 pairs for each of 3 colours in 2 themes, none below the minimum.
  Numbers in [contrast.md](./v1/00-design-system/contrast.md).

## Open questions

1. **Identity:** A (recommended), B or C?
2. **Language:** Settings offers Portuguese, English and Spanish, as asked, but `AGENTS.md` says
   English only, with no translation layer. Which one holds? Longer Portuguese and Spanish strings
   are not mocked up.
3. **Results:** the mockups save results to a folder and keep them. The web app deletes them after
   five minutes. Confirm the desktop behaviour, and what happens when a name already exists.
4. **CPU cores:** the default shown is 6 of 8 (all but two). Images run one file per core, videos
   three files with two cores each. Is that the policy?
5. **Transcription:** download local models on demand (the mockup lists a whisper.cpp size), and
   which API providers? It is marked "Soon" in the sidebar until it ships.
6. **Video compress** has no options today. Keep it so, or add a quality preset?
7. **2FA recovery:** may the local password reset file also remove two-factor authentication?
8. **Update check at start** is on in the mockup. For an offline-first app, should it start off?
9. **Names:** `transylo mcp` and `TRANSYLO_API_KEY` assume the rename in progress.

## Not verified

- MyGo 1.0.0-beta.17 was not tried. Its documentation lists the widgets used here, but not custom
  fonts, dashed borders, file drop onto a zone, drag to reorder or a full screen call.
- No user testing, no keyboard flow or screen reader design beyond the focus ring.
- Windows smaller than 1280×720 are not designed.
- Light theme and the monitor sizes cover a sample of screens, not all of them. Hover, focus,
  disabled, error and loading are shown on the design system sheets.
