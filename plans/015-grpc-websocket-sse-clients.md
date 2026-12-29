# Plan 015: Add minimalist gRPC, WebSocket, and SSE live-stream clients

## Status

- **Priority**: P1
- **Effort**: L
- **Risk**: MED
- **Depends on**: Plan 014
- **Category**: feature

## Owner Dependency Gate (STOP BEFORE CODING)

Per `AGENTS.md` ("Do not add new Go dependencies without asking"):
- **SSE** requires **zero** new Go dependencies (`net/http` + `bufio.Scanner`).
- **WebSocket** can use `nhooyr.io/websocket` / `github.com/coder/websocket` (or stdlib-only minimal RFC 6455 client — check if `vukem` already pulls a WebSocket package in `go.mod` first!).
- **gRPC + dynamic protobuf / reflection** requires `google.golang.org/grpc`, `google.golang.org/protobuf` (already in `go.mod`!), and `github.com/jhump/protoreflect` or `github.com/bufbuild/protocompile` for `.proto` parsing & dynamic `protojson` encoding.
Confirm approved dependencies with the maintainer before modifying `go.mod`.

## Scope

- `internal/apiclientlab/sse.go` — Live Server-Sent Events client parsing `id:`, `event:`, `data:`, `retry:` fields, custom headers/auth, clean cancellation, event counters, and bounded ring buffer (e.g. 2,000 events max in memory).
- `internal/apiclientlab/ws.go` — Minimalist WebSocket client (connect with custom headers/subprotocols, send text/JSON messages, ping/pong, close codes, timestamped inbound/outbound message stream with bounded ring buffer).
- `internal/apiclientlab/grpc.go` — Minimalist gRPC client:
  - Discover services & methods via **gRPC Server Reflection** (`grpc.reflection.v1` / `v1alpha`) OR user-selected `.proto` files + import paths.
  - Generate skeleton JSON request payload from the method's protobuf `MessageDescriptor`.
  - Execute **Unary** and **Server-Streaming** RPCs with custom gRPC metadata headers, deadline/timeout, and TLS / plaintext toggle.
  - Return structured status code (`OK`, `INVALID_ARGUMENT`, `UNAUTHENTICATED`, etc.), response headers, trailers, JSON-rendered messages, and elapsed time.
- `internal/apiclientlab/{sse,ws,grpc}_test.go` — Real loopback test servers (SSE stream, WebSocket echo server, gRPC server with reflection enabled) passing `go test -race -count=1`.

## Verification

- `go test -race -count=1 ./internal/apiclientlab/...`
- `golangci-lint run ./internal/apiclientlab/...`
- Verify `cmd/desktop` cross-compiles cleanly with `CGO_ENABLED=0` for `linux/amd64`, `darwin/arm64`, and `windows/amd64`.
