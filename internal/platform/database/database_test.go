package database_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/database"
)

func TestOpenConfiguresConnectionPool(t *testing.T) {
	t.Parallel()

	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "app.db"))
	assert.Nil(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	stats := db.Stats()
	assert.Equal(t, stats.MaxOpenConnections, 25)
	assert.Nil(t, db.PingContext(context.Background()))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	assert.Nil(t, db.PingContext(ctx))
}
