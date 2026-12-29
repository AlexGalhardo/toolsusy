# STATUS

Contexto para continuar em outra sessão ou com outro agente. **Atualizado em 2026-12-28, à noite.** É um retrato: rode "Como retomar" antes de agir.

## Em uma frase

O **vukem v0.50.0 está publicado**. O foco agora é terminar o **Transylo** (`C:/dev/tools/transylo`, branch `feat/transylo`, PR [#63](https://github.com/AlexGalhardo/transylo/pull/63)) e atualizá-lo para a v0.50.0.

## ATENÇÃO: há trabalho sem commit e sem push

- **12 commits locais** (`95edad6` a `43bc1d6`) ainda **não foram enviados**.
- Há mais ~95 arquivos alterados **sem commit**: 2FA, transcrição, macOS e as ferramentas do navegador no desktop. Não use `git stash`, `reset --hard`, `checkout -- .` nem force push.
- `43bc1d6` levou parte do trabalho do desktop em andamento e **não compila sozinho**: precisa de `internal/devtools/`, que ainda não foi commitado.
- O hook de commit roda `golangci-lint fmt`, `go vet` e `bun run check` na árvore toda. Linhas do corpo do commit: no máximo 100 caracteres.
- Push do Transylo: o dono já autorizou `--no-verify` **só no push e só em branches** (nunca na `main`): `git push --no-verify origin feat/transylo`.

### Commits a fazer, nesta ordem

1. **2FA** (revisado; testes verdes com o patch de segurança já aplicado):
   - `feat(auth)`: `database/migrations/{20261228120000_create_two_factor_tables.go,registry.go}`, `app/models/two_factor.go`, `app/accounts/{twofactor.go,twofactor_test.go,accounts.go,lang/en/two_factor.json}`, `app/mail/two_factor.go`, `resources/views/mail/two_factor_throttled.html`, `app/requests/two_factor.go`, `app/controllers/account/{two_factor_login.go,two_factor_settings.go,account.go,settings.go}`, `app/controllers/sitemap.go`, `app/controllers/apiv1/tokens.go`, `routes/{auth.go,social.go,routes_test.go}`, `tests/{two_factor_test.go,two_factor_keys_test.go,migrations_test.go}`, `docs/two-factor.md`
   - `feat(ui)`: `resources/js/pages/Auth/TwoFactorChallenge.tsx`, `resources/js/pages/Account/{TwoFactor.tsx,twoFactor.test.tsx,Index.tsx}`, `resources/js/components/{CodeField.tsx,BackupCodes.tsx}`
   - **Nunca separe `tokens.go` do 2FA:** sem ele, `POST /api/v1/tokens` emite chave só com a senha e contorna o segundo passo.
2. **Transcrição** (testes verdes; falta ler o diff com calma): `Dockerfile`, `app/licenses/*`, `app/services/{engines,conversions}.go`, `app/tools/{transcribe,tools,download}.go`, `bootstrap/{commands,transcribe,transcribe_test}.go`, `.env.example`, `AGENTS.md`, `scripts/engine-tests.sh`, `app/catalog/*`, `app/controllers/{pages.go,apiv1/transcribe.go}`, `routes/{api_media,apidocs}.go`, `internal/detect/results.go`, `clients/*`, `internal/toolkit/tools.json`, `internal/{cli,mcp}/*_test.go`, `tests/transcribe_test.go`, `resources/js/lib/forms/transcribe.ts`, `resources/js/lib/toolForm*.ts`, `resources/js/pages/Tools/ToolForm.tsx`, `app/abilities/telegram.go`, `internal/bot/*`, e as contagens em `site/content/docs/en/`
3. **macOS** (`docs`/`build`): `desktop/packaging/macos/build-dmg.sh`, `site/content/docs/en/self-hosting/desktop-downloads.mdx`, `site/content/docs/en/troubleshooting/desktop-window.mdx`
4. **Desktop**: `internal/devtools/`, `internal/desktopui/*`, `rpa/`, `app/controllers/lookup.go`, `docs/desktop-mygo.md`, `bootstrap/local_test.go`, `internal/envvar/envvar_test.go`. **O agente foi interrompido no meio:** revise, rode lint, `go test ./internal/devtools/... ./internal/desktopui/...` e `go run ./rpa` antes de commitar.

## PRs abertos

| PR | O que é | O que fazer |
| --- | --- | --- |
| [vukem #276](https://github.com/AlexGalhardo/vukem/pull/276) | Módulos `contrib/*`, `drivers/*`, `examples/*` em v0.50.0, e correção da fila de macOS no CI | Com CI verde, merge por **rebase** (já autorizado). Depois, na `main`: `go run ./internal/tools/release -modules -dry-run` e `-modules -push` (autorizado) |
| [vukem-finances #13](https://github.com/AlexGalhardo/vukem-finances/pull/13) | Corrige o teste instável que deixou a `main` do vukem vermelha | O check `secrets` falhou: **não investigado**. Merge é do dono. Depois, reexportar o scaffold no vukem (`scripts/update-finance-scaffold.sh`) |
| [transylo #63](https://github.com/AlexGalhardo/transylo/pull/63) | Todo o trabalho do Transylo | Continuar. Merge é do dono |
| transylo #52 a #57, #61, #62 | Dependabot, abertos contra a `main` | Ver abaixo |

### Dependabot do Transylo (pedido do dono)

Todos falham em "Docker image builds" pela mesma causa: a versão do LibreOffice fixada no Dockerfile da `main` saiu do Debian. **Já corrigido** em `feat/transylo` (`1dedd0e`). Plano: aplicar os bumps em `feat/transylo`; os PRs fecham sozinhos no merge do #63.

- **#52 a #56, Actions** (trocar SHA e comentário em `.github/workflows/`):
  - `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0`
  - `sigstore/cosign-installer@881c63bd87e38389154debd8331404ce7ca8a3ab # v4.1.4`
  - `github/codeql-action/upload-sarif@915412ff23e8b7659517e607487dbeae018f2934 # v4.39.5`
  - `ossf/scorecard-action@23f22cd43608bae7a1f1fa2603d7314dee9538a5 # v2.6.0`
  - `anthropics/claude-code-action@4411a9e9b0283becf4b924f7bce360fd7756c78c # v1.0.290`
- **#57, Bun 1.4.5:** superado, a branch já usa 1.5.0.
- **#61, JS:** `@base-ui/react` 1.10.0, `@inertiajs/react` e `@inertiajs/vite` 3.12.0, `@radix-ui/react-slot` 1.5.6, `tailwind-merge` 3.7.3, `@commitlint/*` 21.3.0, `@tailwindcss/vite` e `tailwindcss` 4.3.5, `@types/bun` 1.5.0, `@types/react` 19.3.4, `@vitejs/plugin-react` 6.4.0, `markdownlint-cli2` 0.25.0, `typescript` 7.1.2, `vite` 8.4.6. Depois: `bun run typecheck`, `bun run test`, `bun run build`.
- **#62, Go:** `mimetype` 1.4.17, `client_golang` 1.25.0, `wails/v3` 3.2.0, `otel` 1.48.0 (exporter prometheus 0.70.0), `go-pkcs12` 0.8.0, `x/vuln` 1.11.0. Junto com o vukem v0.50.0.

## Próximos passos no Transylo

1. Fazer os commits acima e o push.
2. **Atualizar para o vukem v0.50.0** (core; `drivers/otel`, `postgres` e `s3` depois das tags dos módulos). Já testado contra a branch: web, API, bot e `tests/` passaram; o desktop não foi testado. Migrar `internal/desktopui/session.go` para `auth.RememberStore` (`Issue`, `RedeemWithVersion`, `Revoke`) e as rotas para `vukem.WithOpenAPIHook`.
3. Aplicar os bumps do Dependabot.
4. Tela de 2FA no desktop, usando a API de `app/accounts` descrita em `docs/two-factor.md`. Hoje o desktop recusa, com mensagem clara, contas com 2FA.
5. Desktop: atualização automática, tela dos assistentes (MCP), fontes OFL (Inter e Liberation Mono) em `internal/desktopui/fonts/`, download de modelos de transcrição com progresso.
6. `vtracer` (imagem colorida para SVG), aprovado: binário pronto, versão e SHA-256 fixos, como subprocesso.
7. Site, README e landing page no padrão do [doclip](https://github.com/AlexGalhardo/doclip), com logo e capturas novas. A barra lateral da web ainda mostra o logo "Vukem Tools".
8. Trocar a janela antiga (Wails) pela nativa só com paridade.
9. `/improve deep`, CI do #63 verde e merge.

## Concluído nesta sessão

- **vukem:** PRs #250 e #272 na `main`, tag e release v0.50.0, site em <https://alexgalhardo.github.io/vukem> (domínio antigo removido do Pages).
- **Transylo:** M4A, AIFF, AMR e WMA; GIF para vídeo; SVG para PNG/JPEG; OCR de imagem; 7z e RAR 5; telas para todas as ferramentas de pipeline no desktop; conversor de dados da web; trava de 20 s ao abrir no Windows; pins do Dockerfile; 2FA; transcrição com whisper.cpp 1.9.6. SVG, OCR e transcrição foram testados com os motores reais no Docker.

## Decisões do dono (não perguntar de novo)

1. Merge dos PRs é do dono, salvo o que está autorizado na tabela acima.
2. vukem: não editar a partir do Transylo; problemas vão para `vukem-feedback.md`.
3. Transylo: web e desktop evoluem juntos; o estado antigo está na branch `legacy`.
4. Desktop nativo em Go com MyGo `1.0.0-beta.17`, a única pre-release permitida. Telas de `design/v1` aprovadas.
5. **macOS sem assinatura oficial**, como no Windows: o sistema pede permissão. O instalador do Windows hoje é NSIS.
6. Bibliotecas aprovadas: `go.yaml.in/yaml/v3`, `bodgit/sevenzip`, `nwaples/rardecode/v2`. Outras: perguntar antes.
7. Rust só com confirmação; `vtracer` já confirmado.
8. Sempre versões estáveis fixas. Bun 1.5, Go 1.27.5. CI do Transylo por último.

## Perguntas abertas para o dono

1. **Transcrição em produção:** web e worker precisam do mesmo diretório de modelos, e um volume do Railway liga a um serviço só. Embutir o modelo `base` na imagem (+141 MB), baixar no início de cada serviço, ou juntar web e worker?
2. No desktop, os resultados ficam salvos numa pasta para sempre?
3. A checagem de atualização ao abrir o app fica ligada?
4. Comprimir vídeo ganha ajuste de qualidade?
5. Quem perde o autenticador **e** os códigos de recuperação hoje depende do operador apagar linhas no banco. Criar um comando para isso?

## Limites conhecidos

- RAR 4 é recusado (memória não limitável na biblioteca). 7z com dicionário acima de 64 MiB também.
- Transcrição: corte por tempo pode partir uma palavra; uma transcrição longa ocupa um worker da fila.
- Não verificado: leitura do QR por um app autenticador real, Google OAuth real, API real do Telegram, páginas novas olhadas no navegador (transcrição), abertura do app num Mac.

## Ambiente

- Windows 11, Go 1.27.5, Bun 1.5.0, Docker ativo, gcc, golangci-lint 2.15, `task`, `git-cliff`, qpdf, ffmpeg com x264. Faltam vips, Ghostscript, LibreOffice, Tesseract e whisper-cli (use o Docker).
- O disco C: já encheu uma vez. Para liberar: `go clean -cache`.
- `codegen:client` no Windows precisa de `APP_ENV=development`, `APP_KEY`, `DATABASE_URL`, `OPENAPI_PREFIX=/api/v1` e `MSYS_NO_PATHCONV=1`.
- `internal/toolkit/tools.json`: `TOOLKIT_UPDATE=1 go test ./internal/toolkit/ -run TestTheTableMatchesTheCatalogueAndTheAPI`.

## Como retomar

```bash
cd C:/dev/tools/transylo
git status --short && git log --oneline origin/feat/transylo..HEAD
go build ./... && go vet ./...
go test -count=1 ./app/... ./routes/... ./tests/... ./internal/devtools/... ./internal/desktopui/...
gh pr checks 276 -R AlexGalhardo/vukem
```

Leia também `transylo/AGENTS.md`, `TODO.md` e `features.md`.
