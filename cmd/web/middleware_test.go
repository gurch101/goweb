package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gurch101/goweb/internal/assert"
)

func TestSecureHeaders(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	rec := httptest.NewRecorder()

	app.secureHeaders(next).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	assert.Equal(t, rec.Header().Get("X-Frame-Options"), "deny")
	assert.Equal(t, rec.Header().Get("X-XSS-Protection"), "0")
	assert.MatchesRegexp(t, rec.Header().Get("Content-Security-Policy"), `default-src 'self'`)
}

func TestLogRequest(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	app := newTestApplication()
	app.logger = slog.New(slog.NewTextHandler(&logs, nil))
	next := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/things?sort=asc", nil)
	req.RemoteAddr = "203.0.113.10:1234"

	app.logRequest(next).ServeHTTP(httptest.NewRecorder(), req)

	assert.MatchesRegexp(t, logs.String(), `ip=203\.0\.113\.10`)
	assert.MatchesRegexp(t, logs.String(), `method=POST`)
	assert.MatchesRegexp(t, logs.String(), `url="/things\?sort=asc"`)
}

func TestRateLimitRejectsRequestsOverBurst(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	app.rateLimiter = newIPRateLimiter(0.1, 1)
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalls++
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.25:1234"

	first := httptest.NewRecorder()
	app.rateLimit(next).ServeHTTP(first, req)
	second := httptest.NewRecorder()
	app.rateLimit(next).ServeHTTP(second, req)

	assert.Equal(t, first.Code, http.StatusNoContent)
	assert.Equal(t, second.Code, http.StatusTooManyRequests)
	assert.Equal(t, second.Header().Get("Retry-After"), "10")
	assert.Equal(t, nextCalls, 1)
}

func TestRateLimitIsPerIP(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	app.rateLimiter = newIPRateLimiter(0.1, 1)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	first := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	first.RemoteAddr = "203.0.113.1:1234"
	second := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	second.RemoteAddr = "203.0.113.2:1234"

	firstRec := httptest.NewRecorder()
	app.rateLimit(next).ServeHTTP(firstRec, first)
	secondRec := httptest.NewRecorder()
	app.rateLimit(next).ServeHTTP(secondRec, second)

	assert.Equal(t, firstRec.Code, http.StatusNoContent)
	assert.Equal(t, secondRec.Code, http.StatusNoContent)
}

func TestSameOriginRejectsCrossOriginUnsafeRequests(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalls++
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin", nil)
	req.Host = "example.com"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()

	app.sameOrigin(next).ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusForbidden)
	assert.Equal(t, nextCalls, 0)
}

func TestSameOriginAllowsMatchingOrigin(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin", nil)
	req.Host = "example.com"
	req.Header.Set("Origin", "https://example.com")
	rec := httptest.NewRecorder()

	app.sameOrigin(next).ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusNoContent)
}

func TestRecoverPanicConvertsPanicToServerError(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	next := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("boom")
	})
	rec := httptest.NewRecorder()

	app.recoverPanic(next).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	assert.Equal(t, rec.Code, http.StatusInternalServerError)
	assert.Equal(t, rec.Header().Get("Connection"), "close")
	assert.MatchesRegexp(t, rec.Body.String(), `"status":500`)
}

func TestAuthenticateAddsUserToContext(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	var got *authenticatedUser
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = contextGetAuthenticatedUser(r)
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.Header.Set("X-User-ID", "123")
	req.Header.Set("X-User-Email", "pat@example.com")

	app.authenticate(next).ServeHTTP(httptest.NewRecorder(), req)

	assert.NotNil(t, got)
	assert.Equal(t, got.ID, int64(123))
	assert.Equal(t, got.Email, "pat@example.com")
}

func TestContextGetAuthenticatedUserReturnsNilWhenMissing(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	ctx := context.WithValue(req.Context(), contextKey("other"), authenticatedUser{ID: 123})

	assert.Nil(t, contextGetAuthenticatedUser(req.WithContext(ctx)))
}
