# Phase 2: Middleware and Security

## Middleware

The route chain includes:

- `secureHeaders`: sets `X-Frame-Options`, `X-XSS-Protection`, and `Content-Security-Policy`.
- `logRequest`: records IP, protocol, method, and URL with `slog`.
- `recoverPanic`: converts panics into server errors and sets `Connection: close`.
- `authenticate`: reads request authentication state and stores typed user data in context.

## Request Context

Context keys use a private `contextKey` type to avoid collisions. Use `contextGetAuthenticatedUser(r)` to retrieve the authenticated user safely:

```go
u := contextGetAuthenticatedUser(r)
if u == nil {
    app.clientError(w, http.StatusUnauthorized)
    return
}
```

The starter implementation uses `X-User-ID` and `X-User-Email` headers as a replaceable authentication boundary.
