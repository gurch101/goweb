package session_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/session"
)

func TestCreateStoresEncryptedSessionData(t *testing.T) {
	t.Parallel()

	db := openSessionTestDB(t)
	manager := testManager(db)

	token, _, err := manager.Create(context.Background(), session.Data{"user_id": "123"})
	assert.Nil(t, err)
	assert.NotEqual(t, token, "")

	got, err := manager.Get(context.Background(), token)
	assert.Nil(t, err)
	assert.Equal(t, got["user_id"], "123")

	var ciphertext []byte
	err = db.QueryRowContext(context.Background(), `SELECT ciphertext FROM sessions`).Scan(&ciphertext)
	assert.Nil(t, err)
	assert.False(t, strings.Contains(string(ciphertext), "123"))
}

func TestRenewTokenReplacesOldSessionID(t *testing.T) {
	t.Parallel()

	db := openSessionTestDB(t)
	manager := testManager(db)
	oldToken, _, err := manager.Create(context.Background(), session.Data{"user_id": "123"})
	assert.Nil(t, err)

	newToken, _, err := manager.RenewToken(context.Background(), oldToken, session.Data{"user_id": "123"})
	assert.Nil(t, err)

	assert.NotEqual(t, newToken, oldToken)
	_, err = manager.Get(context.Background(), oldToken)
	assert.ErrorIs(t, err, session.ErrNotFound)
	got, err := manager.Get(context.Background(), newToken)
	assert.Nil(t, err)
	assert.Equal(t, got["user_id"], "123")
}

func TestPutCookieUsesSecureDefaults(t *testing.T) {
	t.Parallel()

	manager := testManager(nil)
	rec := httptest.NewRecorder()

	manager.PutCookie(rec, "token", time.Now().Add(time.Hour))

	cookies := rec.Result().Cookies()
	assert.Equal(t, len(cookies), 1)
	assert.Equal(t, cookies[0].Name, "goweb_session")
	assert.True(t, cookies[0].HttpOnly)
	assert.True(t, cookies[0].Secure)
	assert.Equal(t, cookies[0].SameSite, http.SameSiteLaxMode)
}

func TestKeyFromStringValidatesAESKeyLength(t *testing.T) {
	t.Parallel()

	_, err := session.KeyFromString("short")
	assert.NotNil(t, err)

	key, err := session.KeyFromString("0123456789abcdef0123456789abcdef")
	assert.Nil(t, err)
	assert.Equal(t, len(key), 32)
}

func testManager(db *sql.DB) session.Manager {
	return session.Manager{
		DB:         db,
		Key:        []byte("0123456789abcdef0123456789abcdef"),
		CookieName: "goweb_session",
		Lifetime:   time.Hour,
		Secure:     true,
	}
}

func openSessionTestDB(t *testing.T) *sql.DB {
	t.Helper()

	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=memory&cache=shared", name))
	assert.Nil(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE sessions (
			token_hash TEXT PRIMARY KEY,
			nonce BLOB NOT NULL,
			ciphertext BLOB NOT NULL,
			expires_at INTEGER NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	assert.Nil(t, err)

	return db
}
