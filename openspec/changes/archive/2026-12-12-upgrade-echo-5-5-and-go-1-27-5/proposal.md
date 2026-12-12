# Proposal

## Why

Echo v5.5.0 (2026-12-11) fixes a stack overflow when `Flush` is called from a `Response.Before` callback (present since v5.4.7, the version reqfire ships), a race in `StartTLS`, `SetRequest` keeping stale query values, and several router and middleware bugs. Go 1.27.5 is the current patch release of the toolchain reqfire already targets.

## What Changes

- Bump `github.com/labstack/echo/v5` from v5.4.7 to v5.5.0 in `go.mod`/`go.sum`.
- Bump the `go` directive in `go.mod` from 1.27.4 to 1.27.5 (the Docker builders already use `golang:1.27-bookworm`, which tracks the latest 1.27 patch; CI reads `go-version-file: go.mod`).
- No API change in reqfire. None of Echo v5.5.0's listed behavior changes applies: reqfire does not call `StartTLS`, `JSONP`, `Context.Stream`, the CSRF middleware or `Router.Remove`, does not bind into embedded pointers, and already uses `echo.UnwrapResponse` instead of asserting `*echo.Response`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This is a dependency and toolchain upgrade with no spec-level behavior change, so the change sets `skip_specs: true`.

## Impact

- `go.mod`, `go.sum`.
- Every HTTP route of `reqfire serve` and the desktop window runs on the new Echo; the SSE streams (`internal/server/routes.go`, `internal/server/client_routes.go`) flush through `http.ResponseController`, which the `Flush` fix touches.
- Release: shipped as patch release v0.5.2.
