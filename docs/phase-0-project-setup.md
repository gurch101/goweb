# Phase 0: Project Setup

## Structure

The project is organized around an executable entrypoint plus internal packages:

- `cmd/web`: application wiring, HTTP handlers, routes, middleware, and server startup.
- `internal/domain`: domain-oriented modules, such as `user`.
- `internal/platform`: reusable infrastructure such as database, templates, and validation.
- `internal/assert`: small standard-library-only test assertions.
- `ui/html`: embedded HTML templates.
- `migrations`: embedded SQL migrations and the migration filesystem package.

This keeps handler methods on the `application` struct in `cmd/web`, while domain and platform packages remain reusable and dependency-directed.

## Tooling

`make help` lists common commands. The main verification command is:

```sh
make check
```

It runs `go mod tidy`, `go mod verify`, `go fmt`, `govulncheck`, `golangci-lint`, `go-arch-lint`, per-package internal coverage checks, and `go test ./...`.

Tooling is invoked from the Makefile and is not imported by the application binary.

## Assertions

Tests use the local `internal/assert` package. Example:

```go
assert.Equal(t, got, want)
assert.ErrorIs(t, err, sql.ErrNoRows)
```

The package intentionally depends only on the Go standard library.
