package database_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/database"
)

func TestDiscoverMigrationsSortsNumerically(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"10_tenth.up.sql":  {Data: []byte(`SELECT 10;`)},
		"2_second.up.sql":  {Data: []byte(`SELECT 2;`)},
		"1_initial.up.sql": {Data: []byte(`SELECT 1;`)},
	}

	got, err := database.DiscoverMigrations(fsys)

	assert.Nil(t, err)
	assert.Equal(t, got[0].Version, int64(1))
	assert.Equal(t, got[1].Version, int64(2))
	assert.Equal(t, got[2].Version, int64(10))
}

func TestMigrateUpAppliesPendingMigrationsAtomically(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	var logs bytes.Buffer
	migrator := database.Migrator{
		DB: db,
		FS: fstest.MapFS{
			"1_initial.up.sql": {Data: []byte(`CREATE TABLE things (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`)},
			"2_insert.up.sql":  {Data: []byte(`INSERT INTO things (name) VALUES ('one');`)},
		},
		Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	}

	err := migrator.MigrateUp(context.Background(), false)

	assert.Nil(t, err)
	assert.Equal(t, countRows(t, db, "things"), 1)
	assert.Equal(t, countRows(t, db, "schema_migrations"), 2)
	assert.MatchesRegexp(t, logs.String(), `migration starting`)
}

func TestMigrateUpRollsBackFailedMigrationVersion(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	migrator := database.Migrator{
		DB: db,
		FS: fstest.MapFS{
			"1_bad.up.sql": {Data: []byte(`CREATE TABLE things (id INTEGER PRIMARY KEY); INSERT INTO missing_table VALUES (1);`)},
		},
	}

	err := migrator.MigrateUp(context.Background(), false)

	assert.NotNil(t, err)
	assert.Equal(t, countRows(t, db, "schema_migrations"), 0)
	assert.False(t, tableExists(t, db, "things"))
}

func TestDryRunDoesNotApplyMigrations(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	migrator := database.Migrator{
		DB: db,
		FS: fstest.MapFS{
			"1_initial.up.sql": {Data: []byte(`CREATE TABLE things (id INTEGER PRIMARY KEY);`)},
		},
	}

	err := migrator.MigrateUp(context.Background(), true)

	assert.Nil(t, err)
	assert.Equal(t, countRows(t, db, "schema_migrations"), 0)
	assert.False(t, tableExists(t, db, "things"))
}

func TestValidateSchemaRejectsPendingMigrations(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	migrator := database.Migrator{
		DB: db,
		FS: fstest.MapFS{
			"1_initial.up.sql": {Data: []byte(`CREATE TABLE things (id INTEGER PRIMARY KEY);`)},
		},
	}

	err := migrator.ValidateSchema(context.Background())

	assert.NotNil(t, err)
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=memory&cache=shared", name))
	assert.Nil(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	return db
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()

	var count int
	err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&count)
	assert.Nil(t, err)

	return count
}

func tableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()

	var name string
	err := db.QueryRowContext(context.Background(), `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false
	}
	assert.Nil(t, err)

	return name == table
}
