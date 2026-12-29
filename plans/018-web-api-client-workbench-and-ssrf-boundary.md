# Plan 018: Web API Client Workbench and SSRF-Hardened Server Relay

## Status

- **Priority**: P2
- **Effort**: L
- **Risk**: HIGH (SSRF surface on hosted server)
- **Depends on**: Plans 014, 016
- **Category**: ui

## Goal

Bring the minimalist API Client Workbench (REST, GraphQL, JSON-RPC, WebSocket, SSE — plus gRPC via server relay when enabled) to the React/Inertia web app (`resources/js/`), while keeping hosted Toolsusy instances strictly protected against SSRF.

## Security Architecture (Mandatory — Fail Closed)

1. **Direct browser mode (default for CORS-friendly endpoints & localhost):** Execute `fetch` / `EventSource` / `WebSocket` directly from the visitor's browser when targeting `localhost` or CORS-enabled APIs — zero server egress risk.
2. **Authenticated server relay (`POST /api/v1/apiclient/send`, `POST /api/v1/apiclient/graphql/introspect`, gated behind new ability `apiclient:send` + `APICLIENT_RELAY=off` by default in hosted deployments):**
   - Custom `net.Dialer.Control` validating the resolved IP at connect time (defeats DNS rebinding!) to **unconditionally block**:
     - Loopback (`127.0.0.0/8`, `::1`)
     - Private RFC1918 (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`)
     - Link-local & cloud metadata (`169.254.0.0/16`, `fe80::/10`)
     - Carrier-grade NAT (`100.64.0.0/10`), multicast, unspecified, IPv6 ULA (`fc00::/7`)
     - Non-`http`/`https` schemes and `TLSInsecure` overrides.
   - Re-validate every HTTP redirect target with the same dialer check (max 5 redirects).
   - Strict per-user rate limit, 30s timeout, and 10 MiB response body cap.
   - Never persist raw relay credentials or response bodies to server logs.
3. **Collections / Environments CRUD (`/api/v1/apiclient/collections`, `/environments`, `/history`):** Authenticated per-user endpoints using Plan 016's encrypted store.

## Frontend Scope (`resources/js/`)

- Add `API Client` section to catalog & navigation (`app/catalog/`, `resources/js/pages/Tools/ApiClient.tsx` + modular components under `resources/js/components/apiclient/`).
- Follow `DESIGN.md` tokens, WCAG AA contrast (`contrast.test.ts`), keyboard shortcuts (`Ctrl/Cmd+Enter` to send), and Bun unit tests (`resources/js/lib/apiclient/*.test.ts`).

## Verification

- SSRF regression tests in `tests/apiclient_relay_test.go` proving `127.0.0.1`, `localhost`, `169.254.169.254`, `[::1]`, private IPs, and redirect-to-loopback are all blocked with `403`/`422`.
- `go test -race -count=1 ./app/... ./routes/... ./tests/...`
- `bun run check && bun run build`
