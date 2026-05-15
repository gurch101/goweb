package main

import (
	"testing"
	"time"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/database"
)

func TestNewServerConfiguresTimeouts(t *testing.T) {
	t.Parallel()

	app := newTestApplication()
	srv := newServer(app, config{addr: ":0", env: "test"})

	assert.Equal(t, srv.Addr, ":0")
	assert.Equal(t, srv.ReadTimeout, 5*time.Second)
	assert.Equal(t, srv.WriteTimeout, 10*time.Second)
	assert.Equal(t, srv.IdleTimeout, time.Minute)
	assert.NotNil(t, srv.Handler)
	assert.NotNil(t, srv.ErrorLog)
}

func TestRunMigrationCommandRejectsUnknownCommand(t *testing.T) {
	t.Parallel()

	err := runMigrationCommand(t.Context(), database.Migrator{}, config{migrate: "down"})
	assert.NotNil(t, err)
}
