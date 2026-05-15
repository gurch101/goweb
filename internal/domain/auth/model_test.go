package auth_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/domain/auth"
)

func TestInviteLifecycle(t *testing.T) {
	t.Parallel()

	db := openAuthTestDB(t)
	model := auth.Model{DB: db}
	teamID, userID := insertAuthTeamAndUser(t, db)

	token, err := model.CreateInvite(context.Background(), teamID, "pat@example.com", "admin", time.Hour)
	assert.Nil(t, err)
	assert.NotEqual(t, token, "")

	invite, err := model.GetValidInvite(context.Background(), token)
	assert.Nil(t, err)
	assert.Equal(t, invite.TeamID, teamID)
	assert.Equal(t, invite.Email, "pat@example.com")
	assert.Equal(t, invite.Role, "admin")

	err = model.AcceptInvite(context.Background(), invite.ID, teamID, userID, invite.Role)
	assert.Nil(t, err)

	_, err = model.GetValidInvite(context.Background(), token)
	assert.ErrorIs(t, err, auth.ErrTokenNotFound)
	assert.Equal(t, teamMemberRole(t, db, teamID, userID), "admin")
}

func TestPasswordResetLifecycle(t *testing.T) {
	t.Parallel()

	db := openAuthTestDB(t)
	model := auth.Model{DB: db}
	_, userID := insertAuthTeamAndUser(t, db)

	token, err := model.CreatePasswordReset(context.Background(), userID, time.Hour)
	assert.Nil(t, err)
	assert.NotEqual(t, token, "")

	err = model.ResetPassword(context.Background(), token, "new-hash")
	assert.Nil(t, err)
	assert.Equal(t, passwordHash(t, db, userID), "new-hash")

	err = model.ResetPassword(context.Background(), token, "again")
	assert.ErrorIs(t, err, auth.ErrTokenNotFound)
}

func TestAuthMissingTokens(t *testing.T) {
	t.Parallel()

	db := openAuthTestDB(t)
	model := auth.Model{DB: db}

	_, err := model.GetValidInvite(context.Background(), "missing")
	assert.ErrorIs(t, err, auth.ErrTokenNotFound)
	err = model.ResetPassword(context.Background(), "missing", "hash")
	assert.ErrorIs(t, err, auth.ErrTokenNotFound)
}

func TestTokenHashIsStable(t *testing.T) {
	t.Parallel()

	token, err := auth.NewToken()
	assert.Nil(t, err)
	assert.NotEqual(t, token, "")
	assert.Equal(t, auth.TokenHash("token"), auth.TokenHash("token"))
	assert.NotEqual(t, auth.TokenHash("token"), auth.TokenHash("other"))
}

func openAuthTestDB(t *testing.T) *sql.DB {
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
			password_hash TEXT,
			current_team_id INTEGER
		);
		CREATE TABLE teams (
			id INTEGER PRIMARY KEY AUTOINCREMENT
		);
		CREATE TABLE team_members (
			team_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			role TEXT NOT NULL,
			PRIMARY KEY (team_id, user_id)
		);
		CREATE TABLE team_invites (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			team_id INTEGER NOT NULL,
			email TEXT NOT NULL,
			role TEXT NOT NULL,
			token_hash TEXT NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			accepted_at TIMESTAMP
		);
		CREATE TABLE password_resets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			token_hash TEXT NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			used_at TIMESTAMP
		);
	`)
	assert.Nil(t, err)
	return db
}

func insertAuthTeamAndUser(t *testing.T, db *sql.DB) (int64, int64) {
	t.Helper()

	result, err := db.ExecContext(context.Background(), `INSERT INTO teams DEFAULT VALUES`)
	assert.Nil(t, err)
	teamID, err := result.LastInsertId()
	assert.Nil(t, err)

	result, err = db.ExecContext(context.Background(), `INSERT INTO users DEFAULT VALUES`)
	assert.Nil(t, err)
	userID, err := result.LastInsertId()
	assert.Nil(t, err)
	return teamID, userID
}

func teamMemberRole(t *testing.T, db *sql.DB, teamID, userID int64) string {
	t.Helper()

	var role string
	err := db.QueryRowContext(context.Background(), `SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`, teamID, userID).Scan(&role)
	assert.Nil(t, err)
	return role
}

func passwordHash(t *testing.T, db *sql.DB, userID int64) string {
	t.Helper()

	var hash string
	err := db.QueryRowContext(context.Background(), `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash)
	assert.Nil(t, err)
	return hash
}
