# Phase 8: Real-Time SSE Hub

## Broker

`internal/platform/sse.Broker` centralizes SSE client state. It owns:

- `newClients`
- `closingClients`
- `messages`
- a private map of active client channels

The broker runs through the managed background worker:

```go
app.Background(app.events.Run)
```

On shutdown, the app closes the broker before waiting for background tasks, which closes client channels and releases the active client map.

## Streaming Handler

`GET /events` opens an SSE stream and sets:

- `Content-Type: text/event-stream`
- `Cache-Control: no-cache`
- `Connection: keep-alive`

The handler uses `http.NewResponseController(w).Flush()` after each event. It sends `:keepalive` comments every 20 seconds by default.

## Publishing Events

Use the application dispatcher for global events:

```go
app.Broadcast("order_updated", map[string]any{
    "id": 123,
    "status": "shipped",
})
```

For targeted messages:

```go
app.BroadcastTo([]string{"user_123", "user_456"}, "billing_updated", data)
```

The payload is JSON encoded and formatted according to the SSE spec:

```text
event: order_updated
data: {"id":123,"status":"shipped"}

```
