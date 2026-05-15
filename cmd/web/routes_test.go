package main

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/web/templates"
)

func TestRoutesServeHome(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	app.templateCache = templates.Cache{
		"home.tmpl": template.Must(template.New("home").Parse(`{{define "base"}}home{{end}}`)),
	}
	rec := httptest.NewRecorder()

	app.routes().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Body.String(), "home")
}

func TestRoutesNotFound(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	rec := httptest.NewRecorder()

	app.routes().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/missing", nil))

	assert.Equal(t, rec.Code, http.StatusNotFound)
}
