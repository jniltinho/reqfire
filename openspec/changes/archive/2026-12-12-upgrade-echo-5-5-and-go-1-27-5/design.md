# Design

## Context

See proposal.md - Why. reqfire builds `CGO_ENABLED=0` inside Docker (`golang:1.27-bookworm`) and the release workflow sets up Go from `go.mod`. The server code was checked against every item under "Behavior changes" in Echo's v5.5.0 changelog.

## Goals / Non-Goals

**Goals:**
- Run on Echo v5.5.0 and declare Go 1.27.5, with build, vet and the full test suite green.

**Non-Goals:**
- Adopting new Echo APIs (v5.5.0 adds none) or bumping other dependencies.
- Changing Docker base image tags: `golang:1.27-bookworm` already resolves to 1.27.5.

## Decisions

- **Bump the `go` directive, not a `toolchain` line.** The directive is what CI (`go-version-file`) and local builds already read; a separate `toolchain` line would add a second place to keep in sync.
- **No code changes.** Audit result of the v5.5.0 behavior changes against `internal/` and `cmd/`:
  - StartTLS / TLSConfig: not used; `cmd/serve.go` and `internal/server/desktop_network.go` start plain HTTP through `StartConfig.Start`.
  - JSONP, `Context.Stream`: not used; `cmd/clientapi.go`'s `Stream` is reqfire's own client.
  - CSRF middleware, `Router.Remove`, `AutoHandleHEAD`: not used.
  - Response type assertion: `internal/server/server.go` already calls `echo.UnwrapResponse`.
  - SSE flushing via `http.ResponseController.Flush`: covered by the existing server tests.

## Risks / Trade-offs

- [An undocumented behavior change in Echo breaks a route] → run the whole `go test ./...` suite (server, client routes, SSE) before committing; rollback is reverting the two-line `go.mod` change.
