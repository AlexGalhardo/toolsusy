# STATUS

**Documento de handoff completo e autossuficiente para continuar em uma nova sessão com um agente sem contexto prévio.**
**Última atualização:** 2026-12-29, 10:17 (America/Sao_Paulo).

> **Estado dos processos:** Nenhum agente em background ou timer ficou rodando. As working trees de `C:\dev\tools-project\vukem` e `C:\dev\tools-project\transylo` estão **100% limpas** e todos os commits já estão enviados na [PR #66](https://github.com/AlexGalhardo/toolsusy/pull/66) (`release/v0.12.0`).

---

## 1. Objetivo geral (release/v0.12.0 do Toolsusy)

Entregar a [PR #66](https://github.com/AlexGalhardo/toolsusy/pull/66) (`release/v0.12.0` → `main` em `AlexGalhardo/toolsusy`, **não** fazer merge sem autorização) pronta para revisão com CI 100% verde contendo:

1. Release `v0.11.0` do antigo `transylo` publicada no GitHub (**FEITO**).
2. Repositório renomeado para `AlexGalhardo/toolsusy` e CNAME antigo `tools.vukem.dev` removido do GitHub Pages (**FEITO**).
3. Rename oficial completo para **Toolsusy**, nova marca **Suzy** (FigCraft), correção do site (`https://alexgalhardo.github.io/toolsusy/`), remoção de `.claude/` consolidando em `.agents/`, labels OCI no `Dockerfile` e documentação `docs/windows-dev-setup.md` (**FEITO**).
4. Instalador Windows 10/11 usando **Inno Setup 7 (`7.1.1` x64)** — **requisito explícito do dono** substituir o Inno Setup 6 atual pelo **v7** durante o Plan `007` (**PENDENTE**).
5. Auditoria `/improve deep` executada em subagente limpo sem contexto gerando 13 planos em `plans/` (**FEITO**).
6. **Todos os 13 planos de `plans/` implementados, verificados e commitados** (**4/13 FEITOS**: `001`, `005`, `006`, `010`; **9/13 PENDENTES**: `002`, `003`, `004`, `007`, `008`, `009`, `011`, `012`, `013`).
7. Descrição da [PR #66](https://github.com/AlexGalhardo/toolsusy/pull/66) mantida no padrão do `CHANGELOG.md` das releases com todos os micro-commits linkados, PR marcada como Ready for Review e CI 100% verde.

---

## 2. Mapa completo de progresso (Feito vs. Pendente)

| # | Requisito | Estado | Evidência / Detalhe |
| --- | --- | --- | --- |
| 1 | Publicar release `v0.11.0` do `transylo` com todos os artefatos | **FEITO** | Run `52517373524` 100% verde após rerun do job `macOS disk image`. Todos os 9 assets (CLI Windows/Linux/macOS, setup + portable zip, Linux AppImage, macOS DMG, `checksums.txt`) e changelog linkado publicados. |
| 2 | Renomear repo no GitHub (`transylo` → `toolsusy`) + limpar CNAME Pages | **FEITO** | Repo renomeado para `AlexGalhardo/toolsusy`; remote local `origin` atualizado; GitHub Pages com `cname: null`, `html_url: https://alexgalhardo.github.io/toolsusy/`, `https_enforced: true`; `release/v0.12.0` rebased sobre `origin/main` (`52337cc`). |
| 3 | Labels OCI no `Dockerfile` + fix links docs no `README.md` | **FEITO** | Commit `4fae2ac`: adicionadas labels `org.opencontainers.image.*` e corrigidos links `/docs/getting-started/...` → `/docs/introduction/` e `/docs/quick-start/`. |
| 4 | Ferramentas Windows dev/engine via `winget` + doc em `docs/` | **FEITO** | Instalados e validados no `PATH`: `gcc 16.2.0` (WinLibs), `golangci-lint 2.16.0`, `git-cliff 2.14.2`, **Inno Setup 7.1.1 x64 (`ISCC.exe`)**, `Gyan.FFmpeg 9.1 Full` (com `libx264`), `QPDF 12.4.4`, `libvips 8.19.0`. Documentado em `docs/windows-dev-setup.md`. |
| 5 | Auditoria `/improve deep` em subagente separado sem contexto | **FEITO** | Commit `e751290`: gerados `plans/README.md` e `plans/001-*.md` até `plans/013-*.md`. |
| 6 | Abrir PR `release/v0.12.0` no padrão changelog com micro-commits linkados | **FEITO (Draft)** | [PR #66](https://github.com/AlexGalhardo/toolsusy/pull/66) aberta como rascunho; atualizar corpo e tirar de rascunho ao finalizar os planos restantes. |
| 7 | **Plan 001** (P1 security — engines sandbox & PDF wiring) | **FEITO** | Commit `82c0b53`: 24 tools PDF ligados a `tools.Engines`, `-protocol_whitelist file` & thread caps, `vips`/`ocrmypdf` limites, temp files fechados no Windows, symlinks rejeitados em `extractZip`. |
| 8 | **Plan 005** (P1 bug — web Vite leak, schema, ToolForm, ConversionQueue) | **FEITO** | Commit `a2adb28`: testes movidos de `resources/js/pages/` para `resources/js/__tests__/pages/` (0 test/`react-dom/server` no bundle), fixes `$ref`/prototype/JWT/`ToolForm`/`pdf-split` `ranges`/`.input`/`ConversionQueue`/`app.tsx`/`VideoDownload`. |
| 9 | **Plan 006** (P1 dx — `site/` security, landing, lint/tests & CI gate) | **FEITO** | Commit `001a067`: `cross-spawn@7.1.1` + `domutils@4.1.2` (0 vulns), removido fetch client-side `api.github.com` e links 404, removidos arquivos legados `vukem-video`, `lint`/`typecheck`/`test:site` (33/33)/`check:built` (0 problemas) verdes e ligados no `site.yml`. |
| 10 | **Plan 010** (P2 tech-debt — web `useToolRuns`, a11y, deps & tests) | **FEITO** | Commit `9b4a1f2`: upload/SSE consolidados em `useToolRuns`, fixes `SpriteSplit`/`SpriteBuild`/`VideoDownload`, removidos `@base-ui/react` e `@radix-ui/react-slot`, tokens/a11y alinhados ao `DESIGN.md`, 152/152 testes JS verdes. |
| 11 | **Plan 002** (P1 bug — `engine.Runner` pipe, `RLIMIT_CPU`, jobs & SSE) | **PENDENTE** | Próximo na fila (depende de `001`, já concluído). |
| 12 | **Plan 003** (P1 security — PDF passwords, auth, API keys & local MCP) | **PENDENTE** | Depende de `002`. |
| 13 | **Plan 004** (P1 security — desktop startup scrub, whisper, 2FA/Save/UI) | **PENDENTE** | Próximo na fila (depende de `001`, já concluído). |
| 14 | **Plan 007** (P1 dx — Docker, CI, release & **Inno Setup 7.1.1 x64**) | **PENDENTE** | Próximo na fila (depende de `001`). **ATENÇÃO:** migrar para **Inno Setup 7.1.1 x64** (não v6!) em `installer.iss`, `scripts/build-windows.sh` e `.github/workflows/release.yml`, e testar compilação local com `ISCC.exe` v7! |
| 15 | **Plan 008** (P2 perf — backend edge bugs, DB indexes & test gaps) | **PENDENTE** | Depende de `001` (executar após `002`/`003` ou em paralelo com cuidado para não colidir com `002`/`003`). |
| 16 | **Plan 009** (P2 perf — desktop UI-thread probes & remover Wails morto) | **PENDENTE** | Depende de `004`. |
| 17 | **Plan 011** (P2 docs — `site/` WebP, search index & docs drift) | **PENDENTE** | Próximo na fila (depende de `006`, já concluído). |
| 18 | **Plan 012** (P3 tech-debt — decompor `desktopui` & extrair `dataconvert`) | **PENDENTE** | Depende de `004` e `009`. |
| 19 | **Plan 013** (P3 direction — spike Desktop↔MCP loopback & local devtools) | **PENDENTE** | Depende de `012`. |
| 20 | Verificação final completa + remover `STATUS.md` do repo (opcional) + PR Ready + CI verde | **PENDENTE** | Após todos os 13 planos concluídos. |

---

## 3. Estado exato do Git neste momento

### `C:\dev\tools-project\vukem`

- Branch: `main` (`3bbe230d`), sincronizada com `origin/main`. Working tree limpa. Não editar `vukem`.

### `C:\dev\tools-project\transylo`

- Remote: `origin https://github.com/AlexGalhardo/toolsusy.git`
- Branch `main`: `52337cc` (sincronizada com `origin/main`).
- Branch atual: `release/v0.12.0` (sincronizada com `origin/release/v0.12.0`, PR [#66](https://github.com/AlexGalhardo/toolsusy/pull/66)).
- Commits já na branch antes deste handoff:
  - `9b4a1f2` `refactor(ui): consolidate web upload/SSE lifecycle, fix Sprite/Download races, and align a11y tokens` *(Plan 010)*
  - `001a067` `fix(docs): repair site security advisories, landing downloads, tests, and CI gate` *(Plan 006)*
  - `82c0b53` `fix(pdf): wire PDF tools to tools.Engines, enforce sandbox flags, and reject zip symlinks` *(Plan 001)*
  - `a2adb28` `fix(ui): exclude page tests from Vite bundle and fix schema, ToolForm, and ConversionQueue bugs` *(Plan 005)*
  - `e751290` `docs(docs): add deep codebase audit remediation plans`
  - `4fae2ac` `build(infra): add OCI labels to Dockerfile and fix README docs links`
  - `24fe1f0` `chore(repo): consolidate rules, references and skills into .agents`
  - `4a3be0c` `build(infra): switch Windows 10/11 installer to Inno Setup 6`
  - `4a23ff9` `feat(ui): redesign Toolsusy logo, icons and favicon in FigCraft`
  - `9decc93` `docs(docs): refresh the last updated dates of the renamed pages`
  - `bec1a25` `docs(docs): rename site and docs to Toolsusy and serve from alexgalhardo.github.io/toolsusy`
  - `8c8e2b8` `feat(ui): rename product to Toolsusy across app, desktop UI, API and clients`
  - `50fd395` `build(infra)!: rename binaries, installers, images and workflows to toolsusy`
  - `c1af77c` `feat(infra): preserve existing transylo and vukem-tools data and env vars`
  - `26bb02e` `refactor(repo)!: rename the go module to github.com/AlexGalhardo/toolsusy`
  - Mais o commit de handoff com `docs/windows-dev-setup.md` e `STATUS.md`.

---

## 4. Plano exato de retomada (passo a passo)

> **Lição operacional importante:** ao executar subagentes em paralelo em diretórios disjuntos, instrua cada subagente a **não** rodar `git add`/`git commit` e **não** editar `plans/README.md`. O coordenador faz os commits sequencialmente depois que a onda termina (pois `.husky/pre-commit` roda `golangci-lint fmt ./...`, `go vet ./...` e `bun run check` no repo inteiro).

### Passo 1 — Onda 2 (4 planos independentes em paralelo)

Ler o escopo de cada plano para confirmar zero sobreposição antes de disparar:

1. **Plan 002** (`plans/002-fix-runner-pipe-job-claiming-and-sse-stream.md`) — `internal/engine/`, `internal/jobs/`, `app/controllers/apiv1/conversions*`, `app/controllers/health*`, `app/services/engines.go`.
2. **Plan 004** (`plans/004-fix-desktop-security-and-state-bugs.md`) — `internal/desktopui/`, `cmd/desktop/`.
3. **Plan 007** (`plans/007-fix-docker-workdir-version-and-harden-ci-release.md`) — `Dockerfile`, `.dockerignore`, `compose.yaml`, `.env.example`, `.golangci.yml`, `.github/workflows/{ci,release}.yml`, `scripts/`, `desktop/packaging/windows/installer.iss`.
   - **Override obrigatório do dono para o Plan 007:** usar **Inno Setup 7 (`7.1.1` x64)** em vez da v6!
   - URL oficial verificada: `https://github.com/jrsoftware/issrc/releases/download/is-7_1_1/innosetup-7.1.1-x64.exe`
   - SHA-256 verificado: `8a5a6711c3766a6e5fb74f280ba0e3551e719ce94538d901fdbd1f8f9920b3f0`
   - Atualizar `desktop/packaging/windows/installer.iss` (comentário + compatibilidade Inno Setup 7, `WizardStyle=modern dynamic` se desejado), `scripts/build-windows.sh` (buscar `ISCC.exe` em `%LOCALAPPDATA%\Programs\Inno Setup 7` e `C:\Program Files\Inno Setup 7`), e `.github/workflows/release.yml` (baixar `innosetup-7.1.1-x64.exe`, validar SHA-256 e instalar silenciosamente com `/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /SP- /CURRENTUSER` em vez de `choco install innosetup`).
   - Testar a compilação real do instalador localmente com `ISCC.exe` v7 (já instalado neste PC!).
4. **Plan 011** (`plans/011-optimize-site-assets-search-and-fix-docs-drift.md`) — `site/`, `README.md`, `CONTRIBUTING.md`, `docs/`.

Ao concluir a Onda 2: atualizar `plans/README.md`, fazer 1 commit limpo por plano, `git push`, e atualizar a descrição da [PR #66](https://github.com/AlexGalhardo/toolsusy/pull/66) com os novos micro-commits linkados.

### Passo 2 — Onda 3 (após Onda 2 commitada)

1. **Plan 003** (`plans/003-harden-auth-apikeys-pdf-passwords-and-mcp.md`) — depende de `002`.
2. **Plan 008** (`plans/008-fix-backend-edge-bugs-db-indexes-and-tests.md`) — verificar se algum arquivo conflita com `003` antes de paralelizar (se houver sobreposição em `app/controllers/apiv1/` ou `routes/`, executar `008` após `003`).
3. **Plan 009** (`plans/009-offload-desktop-ui-probes-and-remove-wails-dead-code.md`) — depende de `004` (disjunto de `003`/`008`).

Ao concluir a Onda 3: atualizar `plans/README.md`, 1 commit limpo por plano, `git push`, atualizar corpo da PR #66.

### Passo 3 — Onda 4 e Onda 5 (Desktop final)

1. **Plan 012** (`plans/012-decompose-desktopui-state-and-extract-dataconvert.md`) — depende de `004` e `009`. Commitar e atualizar `plans/README.md`.
2. **Plan 013** (`plans/013-spike-desktop-mcp-loopback-and-local-devtools.md`) — depende de `012`. Commitar e atualizar `plans/README.md`.

### Passo 4 — Verificação final, limpeza, PR Ready e CI verde

1. Se alguma rota `/api/v1` ou `app/catalog` mudou (ex.: Plan `003` adicionando `tokens:manage` ou Plan `013`), regenerar `internal/toolkit/tools.json`, `clients/` (`codegen:client`) e `site/content/generated/{api,mcp}/` (`cd site && bun run reference && bun run last-updated`).
2. Rodar bateria completa local (agora com todas as ferramentas instaladas neste PC!):
   - `go build ./... ./cmd/desktop ./cmd/toolsusy ./cmd/app ./rpa`
   - `go vet ./...`
   - `golangci-lint run ./...`
   - `go test -race -count=1 ./...` (com `gcc 16.2.0` e `Gyan.FFmpeg` com `libx264` já no `PATH`!)
   - Cross-build desktop `CGO_ENABLED=0` para `linux/amd64`, `darwin/arm64` e `windows/amd64` com `-tags mygo_nowebview,mygo_noinspector`
   - Compilação local do instalador Windows com `scripts/build-windows.sh` e Inno Setup 7 (`ISCC.exe`)
   - `bun run check && bun run build && bun audit --audit-level=high`
   - `cd site && bun run lint && bun run typecheck && bun audit --audit-level=high && bun run check:mdx && bun run reference:check && bun run test:scripts && bun run test:site && bun run check:last-updated && bun run build && bun run check:built`
3. Remover `transylo/STATUS.md` antes de finalizar a PR (mantendo `C:\dev\tools-project\STATUS.md` atualizado fora do repo) — ou confirmar com o dono se prefere removê-lo do branch antes do merge.
4. Dar `git push`, atualizar a descrição da [PR #66](https://github.com/AlexGalhardo/toolsusy/pull/66) no formato do `CHANGELOG.md` com todos os micro-commits linkados, marcar a PR como pronta (`gh pr ready 66 -R AlexGalhardo/toolsusy`) e monitorar todos os workflows de CI até ficarem 100% verdes (corrigindo qualquer falha que aparecer no Linux/Windows/macOS).

---

## 5. Ambiente local (Windows 10) — ferramentas instaladas nesta sessão

Todas as ferramentas abaixo foram instaladas via `winget`, configuradas no `PATH` do usuário e documentadas em `docs/windows-dev-setup.md`:

- **Base:** Go `1.27.5`, Bun `1.5.0`, Node `26`, Python `3.14.10`, `gh` autenticado, FigCraft CLI (`C:\Program Files\ArtCraft\FigCraft\figcraft-cli.exe`).
- **Instaladas hoje (já no `PATH` de novas sessões):**
  - `gcc` `16.2.0` (`BrechtSanders.WinLibs.POSIX.UCRT`) — `go test -race` e `.husky/pre-push` agora funcionam localmente!
  - `golangci-lint` `2.16.0` (`GolangCI.golangci-lint`) — `.husky/pre-commit` e lint local funcionam!
  - `git-cliff` `2.14.2` (`orhun.git-cliff`) — geração de changelogs.
  - `ISCC.exe` **Inno Setup 7.1.1 x64** (`JRSoftware.InnoSetup.7`, em `%LOCALAPPDATA%\Programs\Inno Setup 7`) — compilação local do instalador Windows.
  - `ffmpeg` `9.1` Full Build (`Gyan.FFmpeg`, priorizado antes do `Stuarty-FFmpeg` no `PATH`) — possui `libx264`!
  - `qpdf` `12.4.4` (`QPDF.QPDF`, em `C:\Program Files\qpdf\bin`).
  - `vips` `8.19.0` (`libvips.libvips`).
- **Limitação esperada no Windows:** `.agents/skills/security-audit/validate-findings.test.cjs` exige flags POSIX `O_NOFOLLOW | O_NONBLOCK` (passa no CI `ubuntu-24.04`).
- **Shell:** Windows PowerShell 5.1 (não usar `&&`/`||`, usar `;` e checar `$LASTEXITCODE`; evitar `gh api --jq` com aspas duplas, preferir `| ConvertFrom-Json`).

---

## 6. Regras e compromissos do dono (não quebrar)

1. **Nunca usar `--no-verify` na `main`** — autorizado somente em `git push` de branches se necessário (com `gcc` instalado, o pre-push já pode rodar normalmente).
2. **Nunca editar seções já publicadas do `CHANGELOG.md` à mão** e nunca mover uma tag já publicada em release.
3. **Nunca usar `git stash`, `git reset --hard`, `git checkout -- .` ou force push.**
4. **Manter o web app intacto** junto com o desktop app MyGo.
5. **Não adicionar novas dependências Go sem perguntar** antes.
6. **Não usar `//nolint` nem pular testes** para silenciar falhas — corrigir a causa raiz.
7. **Não editar o repositório `vukem/`** a partir daqui.
8. **Usar Inno Setup 7 (`7.1.1` x64)** — não v6 — na `release/v0.12.0`.
9. **Manter a descrição da PR #66 no padrão do `CHANGELOG.md` das releases com todos os micro-commits linkados.**
10. **Responder ao dono em português (pt-BR)**; código, comentários, docs, UI web e commits permanecem em inglês (desktop UI tem i18n `en` / `pt-BR` / `es`).
11. **Docker Hub / GHCR:** guia manual do dono em `C:\dev\tools-project\packages-docker-hub.md`.

---

## 7. Prompt pronto para iniciar a próxima sessão

```text
/goal Leia C:\dev\tools-project\STATUS.md e continue exatamente do Passo 1 (Onda 2: Planos 002, 004, 007 com Inno Setup 7.1.1 x64, e 011) até implementar todos os 9 planos restantes de plans/, rodar a verificação final completa, atualizar a PR #66 no padrão changelog com todos os micro-commits linkados, marcar a PR como pronta e confirmar o CI 100% verde (sem fazer merge).
```
