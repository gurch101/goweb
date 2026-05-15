package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gurch101/goweb/internal/assert"
)

func TestEventsStreamSetsHeadersAndFlushesHeartbeat(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	go app.events.Run()
	t.Cleanup(app.events.Close)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/events", nil)
	rec := newFlushRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.eventsStream(rec, req)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	waitFlush(t, rec)

	assert.Equal(t, rec.Code(), http.StatusOK)
	assert.Equal(t, rec.Header().Get("Content-Type"), "text/event-stream")
	assert.Equal(t, rec.Header().Get("Cache-Control"), "no-cache")
	assert.Equal(t, rec.Header().Get("Connection"), "keep-alive")
	assert.Equal(t, rec.Body(), ":keepalive\n\n")
}

func TestEventsStreamReceivesBroadcast(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	go app.events.Run()
	t.Cleanup(app.events.Close)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/events", nil)
	rec := newFlushRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.eventsStream(rec, req)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	waitFlush(t, rec)
	app.Broadcast("order_updated", map[string]any{"id": 123, "status": "shipped"})
	waitFlush(t, rec)

	assert.Equal(t, rec.Body(), ":keepalive\n\nevent: order_updated\ndata: {\"id\":123,\"status\":\"shipped\"}\n\n")
}

func TestBroadcastToTargetsUsers(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	go app.events.Run()
	t.Cleanup(app.events.Close)

	alice, ok := app.events.Subscribe(context.Background(), "alice")
	assert.True(t, ok)
	bob, ok := app.events.Subscribe(context.Background(), "bob")
	assert.True(t, ok)

	app.BroadcastTo([]string{"alice"}, "billing_updated", map[string]string{"status": "paid"})

	assert.Equal(t, string(receiveSSE(t, alice.Messages)), "event: billing_updated\ndata: {\"status\":\"paid\"}\n\n")
	assertNoSSE(t, bob.Messages)
}

func receiveSSE(t *testing.T, ch <-chan []byte) []byte {
	t.Helper()

	select {
	case got := <-ch:
		return got
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SSE message")
	}

	return nil
}

func assertNoSSE(t *testing.T, ch <-chan []byte) {
	t.Helper()

	select {
	case got := <-ch:
		t.Fatalf("got unexpected SSE message %q", string(got))
	case <-time.After(20 * time.Millisecond):
	}
}

type flushRecorder struct {
	header  http.Header
	body    bytes.Buffer
	code    int
	flushes chan struct{}
	mu      sync.Mutex
}

func newFlushRecorder() *flushRecorder {
	return &flushRecorder{
		header:  make(http.Header),
		code:    http.StatusOK,
		flushes: make(chan struct{}, 16),
	}
}

func (r *flushRecorder) Header() http.Header {
	return r.header
}

func (r *flushRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.body.Write(p)
}

func (r *flushRecorder) WriteHeader(statusCode int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.code = statusCode
}

func (r *flushRecorder) Flush() {
	r.flushes <- struct{}{}
}

func (r *flushRecorder) Code() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.code
}

func (r *flushRecorder) Body() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.body.String()
}

func waitFlush(t *testing.T, rec *flushRecorder) {
	t.Helper()

	select {
	case <-rec.flushes:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for flush")
	}
}
