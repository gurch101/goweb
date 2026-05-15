package user_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/domain/user"
)

func TestUserModelInsertAndGet(t *testing.T) {
	t.Parallel()

	db := openUserTestDB(t)
	model := user.Model{DB: db}

	id, err := model.Insert(context.Background(), "Pat", "pat@example.com")
	assert.Nil(t, err)

	got, err := model.Get(context.Background(), id)

	assert.Nil(t, err)
	assert.Equal(t, got.ID, id)
	assert.Equal(t, got.Name, "Pat")
	assert.Equal(t, got.Email, "pat@example.com")
	assert.False(t, got.CreatedAt.IsZero())
}

func TestUserModelInsertMapsDuplicateEmail(t *testing.T) {
	t.Parallel()

	db := openUserTestDB(t)
	model := user.Model{DB: db}

	_, err := model.Insert(context.Background(), "Pat", "pat@example.com")
	assert.Nil(t, err)

	_, err = model.Insert(context.Background(), "Other", "pat@example.com")

	assert.ErrorIs(t, err, user.ErrDuplicateEmail)
}

func TestUserModelPasswordAndLookup(t *testing.T) {
	t.Parallel()

	db := openUserTestDB(t)
	model := user.Model{DB: db}

	id, err := model.InsertWithPassword(context.Background(), "Pat", "pat@example.com", "hash")
	assert.Nil(t, err)

	got, err := model.GetByEmail(context.Background(), "PAT@example.com")
	assert.Nil(t, err)
	assert.Equal(t, got.ID, id)
	assert.Equal(t, got.PasswordHash.String, "hash")
	assert.True(t, got.PasswordHash.Valid)

	_, err = model.InsertWithPassword(context.Background(), "Other", "pat@example.com", "hash")
	assert.ErrorIs(t, err, user.ErrDuplicateEmail)
}

func openUserTestDB(t *testing.T) *sql.DB {
	t.Helper()

	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=memory&cache=shared", name))
	assert.Nil(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT,
			current_team_id INTEGER,
			is_staff INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL
		);
	`)
	assert.Nil(t, err)

	return db
}
