package main

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gurch101/goweb/internal/assert"
)

func TestServerErrorLogsSourceAndStackTrace(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	app := newTestApplication()
	app.logger = slog.New(slog.NewTextHandler(&logs, nil))
	rec := httptest.NewRecorder()

	app.serverError(rec, errors.New("boom"))

	assert.Equal(t, rec.Code, http.StatusInternalServerError)
	assert.Equal(t, rec.Header().Get("Content-Type"), "application/problem+json")
	assert.MatchesRegexp(t, rec.Body.String(), `"status":500`)
	assert.MatchesRegexp(t, logs.String(), `error=boom`)
	assert.MatchesRegexp(t, logs.String(), `file=.*errors_test\.go`)
	assert.MatchesRegexp(t, logs.String(), `line=\d+`)
	assert.MatchesRegexp(t, logs.String(), `trace=.*goroutine`)
}

func TestClientErrorWritesProblemDetails(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	rec := httptest.NewRecorder()

	app.clientError(rec, http.StatusBadRequest)

	assert.Equal(t, rec.Code, http.StatusBadRequest)
	assert.Equal(t, rec.Header().Get("Content-Type"), "application/problem+json")
	assert.MatchesRegexp(t, rec.Body.String(), `"title":"Bad Request"`)
}

func TestNotFoundUses404(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	rec := httptest.NewRecorder()

	app.notFound(rec)

	assert.Equal(t, rec.Code, http.StatusNotFound)
	assert.MatchesRegexp(t, rec.Body.String(), `"status":404`)
}
