# Plan 016: Collections, Environments (`{{var}}` + encrypted secrets), History, and Import/Export

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: Plan 014
- **Category**: feature

## Goal

Persist API requests in organized **Collections**, reusable **Environments** (with encrypted secret variables), and searchable **Request History**, plus clean import/export for Postman Collection v2.1, OpenAPI 3.x specs, and cURL.

## Scope

- `database/migrations/<timestamp>_create_apiclient_tables.go` & `database/migrations/registry.go`:
  - `api_collections` (`id`, `user_id`, `name`, `description`, `sort_order`, timestamps)
  - `api_requests` (`id`, `user_id`, `collection_id`, `folder_path`, `name`, `protocol`, `method`, `url`, `config_json` sealed when carrying auth secrets, `sort_order`, timestamps)
  - `api_environments` (`id`, `user_id`, `name`, `is_active`, `vars_json` with `secret: true` values sealed via `crypt.Encrypter`, timestamps)
  - `api_history` (`id`, `user_id`, `protocol`, `method`, `url`, `status_code`, `duration_ms`, `bytes_out`, `request_snapshot_json` with auth headers & secret vars scrubbed/redacted, `created_at`) — capped/pruned per user (e.g. latest 200 runs).
- `internal/apiclientstore/` — Repository layer supporting both SQLite (desktop/local) and PostgreSQL (hosted web), reusing `app.Crypt` (`crypt.Encrypter`) for sealing secrets at rest.
- `internal/apiclientlab/importers.go`:
  - **Import:** Postman Collection v2.1 JSON, OpenAPI 3.0/3.1 JSON/YAML (auto-creating folders by tag + example request bodies), and single cURL command.
  - **Export:** Clean Toolsusy Collection JSON (optionally omitting secret values, default safe-export = secrets blanked) and Postman Collection v2.1 JSON.
- Unit & integration tests covering SQLite + Postgres migrations, secret encryption/redaction in DB rows, and Postman/OpenAPI/cURL import round-trips.

## Verification

- `go test -race -count=1 ./internal/apiclientstore/... ./internal/apiclientlab/... ./tests/...`
- Verify no plaintext secret variable or Bearer token appears in `api_environments` or `api_history` SQLite rows.
