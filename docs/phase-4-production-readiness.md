# Phase 4: Production Readiness

## Database

`openDB` delegates to `database.Open`, which configures the SQLite pool:

- max open connections: 25
- max idle connections: 25
- connection max lifetime: 15 minutes

The app imports `modernc.org/sqlite` as the SQLite driver.

## Models

The domain model pattern starts with `internal/domain/user.Model`. The model receives `*sql.DB` explicitly and is injected into `application`.

Example:

```go
id, err := app.users.Insert(r.Context(), name, email)
```

## Configuration and Logging

Runtime configuration uses flags:

- `-addr`
- `-dsn`
- `-env`
- `-migrate`
- `-migrate-dry-run`

Logging uses `log/slog`: text output in development and JSON output in production.
