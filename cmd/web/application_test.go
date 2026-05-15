package main

import (
	"bytes"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/background"
	"github.com/gurch101/goweb/internal/platform/sse"
	"github.com/gurch101/goweb/internal/platform/web/templates"
)

func TestRenderWritesTemplateResponse(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	app.templateCache = templates.Cache{
		"page.tmpl": template.Must(template.New("page").Parse(`{{define "base"}}hello {{.AuthenticatedUser.Email}}{{end}}`)),
	}
	rec := httptest.NewRecorder()

	app.render(rec, http.StatusAccepted, "page.tmpl", templateData{
		AuthenticatedUser: &authenticatedUser{Email: "pat@example.com"},
	})

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "hello pat@example.com")
	assert.Equal(t, rec.Header().Get("Content-Type"), "text/html; charset=utf-8")
}

func TestRenderMissingTemplateUsesServerError(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	app := newTestApplication()
	app.logger = slog.New(slog.NewTextHandler(&logs, nil))
	rec := httptest.NewRecorder()

	app.render(rec, http.StatusOK, "missing.tmpl", templateData{})

	assert.Equal(t, rec.Code, http.StatusInternalServerError)
	assert.Equal(t, rec.Header().Get("Content-Type"), "application/problem+json")
	assert.MatchesRegexp(t, logs.String(), `file=.*application\.go`)
	assert.MatchesRegexp(t, logs.String(), `line=\d+`)
}

func newTestApplication() *application {
	return &application{
		logger:        slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
		background:    background.NewBackground(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))),
		events:        sse.NewBroker(),
		sseHeartbeat:  10 * time.Millisecond,
		rateLimiter:   newIPRateLimiter(0, 0),
		templateCache: templates.Cache{},
	}
}
