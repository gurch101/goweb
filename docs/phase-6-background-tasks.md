# Phase 6: Background Tasks

## Managed Runner

Background orchestration lives in `internal/platform/background`. Create one runner at startup and inject it into the app:

```go
background := background.NewBackground(logger)
```

Handlers and domain services should schedule long-running work through the background runner instead of starting unmanaged goroutines:

```go
app.Background(func() {
    // send email, process image, call external system
})
```

The runner recovers panics and logs them, so a failed task does not crash the server.

## Graceful Shutdown

`serve()` waits for `app.background.Wait()` after HTTP shutdown completes. This lets in-flight background tasks finish before the process exits.
