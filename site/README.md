# Toolsusy site

The public site of Toolsusy: a landing page at `/` and the documentation under `/docs/`. It is static HTML built with Astro (`output: "static"`, directory `dist/`) and published to GitHub Pages by `.github/workflows/site.yml`. No server, no external script, font or analytics.

The shell is copied from the vukem documentation site (`vukem/site/`, the template of vukem.dev/docs) as SDD-010 section 1 describes. It was copied from vukem commit `c9a3fcca` (the last commit that touched `site/` in the vukem clone at `c4949ed0`, the head of its pull request 222).

## Run it

You need Bun 1.5 and Node. Bun is the only package manager: `scripts/require-bun.mjs` refuses the others. Node runs Astro and the scripts.

```sh
bun install
bun run dev        # http://localhost:4321/
bun run build      # static export to dist/
bun run preview
```

The site is served under the base path of its address. `SITE_URL` (default `https://alexgalhardo.github.io/toolsusy`, the project site on GitHub Pages, so the base is `/toolsusy`) sets both the address and the base path; a custom domain has no path, so its base is `/`. Every internal link goes through `withBase` in `lib/site.ts` or the `Link` component.

## Checks

| Command | What it checks |
| --- | --- |
| `bun run lint` | ESLint |
| `bun run typecheck` | TypeScript (`tsc --noEmit`) |
| `bun run check:mdx` | every page compiles, its components exist, its `/docs/` links resolve |
| `bun run reference` / `bun run reference:check` | regenerates or verifies the API and MCP reference pages from `generated/openapi.json` and `internal/toolkit/tools.json` |
| `bun run build` then `bun run check:built` | only static files; no resource from another origin; every root-relative link carries the base path |
| `bun run test:scripts`, `bun run test:site` | the script tests |
| `bun run check:last-updated` | every docs page has a "Last updated" date at least as new as its last commit |

## Add a docs page

1. Create `content/docs/en/<dir>/<slug>.mdx` with `title` and `description` front matter.
2. List the slug in `content/navigation.ts`.
3. Run `bun run check:mdx`.
4. After the commit, run `bun run last-updated` (needs the full git history) and commit `content/last-updated.json`. Never edit it by hand.

## Status

The site is in English only: there is no language switcher and no translation check. The old `/pt-br/...` addresses redirect to the English pages (`redirects` in `astro.config.mjs`). Hand-written pages live under `content/docs/en/`, while the API and MCP reference pages under `content/generated/` are generated from `generated/openapi.json` and `internal/toolkit/tools.json` via `bun run reference` (and verified in CI with `bun run reference:check`). `site/package.json` pins `typescript` at `6.0.3` because `typescript-eslint@8.72.1` does not yet support TypeScript 7.x.
