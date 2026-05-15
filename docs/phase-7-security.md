# Phase 7: Modern Security Standards

## Sessions

`internal/platform/session.Manager` provides stateful SQLite-backed sessions.

Session records store:

- a SHA-256 hash of the cookie token
- AES-GCM encrypted session data
- expiration time

The raw cookie token is never stored in SQLite.

Use `RenewToken()` after login to prevent session fixation:

```go
token, expiresAt, err := app.sessions.RenewToken(r.Context(), oldToken, session.Data{
    "user_id": userID,
})
if err != nil {
    app.serverError(w, err)
    return
}
app.sessions.PutCookie(w, token, expiresAt)
```

Auth cookies default to `HttpOnly`, `Secure`, and `SameSite=Lax`.

The session encryption key is configured with `-session-key` and must be 16, 24, or 32 bytes.

## Rate Limiting

`app.rateLimit` protects downstream handlers and SQLite from excessive per-IP traffic. It uses a local token bucket implementation with no external dependency.

Configure it with:

```sh
go run ./cmd/web -rate-rps=2 -rate-burst=4
```

When a client exceeds the limit, the middleware returns `429 Too Many Requests` and sets `Retry-After`.
