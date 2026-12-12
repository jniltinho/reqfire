# Tasks

## 1. Upgrade

- [x] 1.1 Run `go get github.com/labstack/echo/v5@v5.5.0` and `go mod tidy`; verify `go.mod` lists `github.com/labstack/echo/v5 v5.5.0`
- [x] 1.2 Set the `go` directive in `go.mod` to `1.27.5`; verify `go mod tidy` leaves no diff and `go version` of the build is 1.27.5
- [x] 1.3 Verify `go build ./...`, `CGO_ENABLED=0 go build -tags "desktop production purego" ./...` (the shipped desktop backend, as in the Makefile) and `go vet ./...` succeed
- [x] 1.4 Verify `go test ./...` passes

## Workflow follow-up

- Commit, push to `main`, and tag/release v0.5.2 (the user asked for it).
- Archive the change after the release.
