package team_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/domain/team"
)

func TestTeamModelLifecycle(t *testing.T) {
	t.Parallel()

	db := openTeamTestDB(t)
	model := team.Model{DB: db}

	teamID, err := model.Create(context.Background(), "Acme", "acme")
	assert.Nil(t, err)
	userID := insertTeamUser(t, db)

	got, err := model.Get(context.Background(), teamID)
	assert.Nil(t, err)
	assert.Equal(t, got.ID, teamID)
	assert.Equal(t, got.Plan, team.PlanFree)
	assert.Equal(t, got.Status, team.StatusActive)

	err = model.AddMember(context.Background(), teamID, userID, team.RoleOwner)
	assert.Nil(t, err)

	role, err := model.RoleForUser(context.Background(), teamID, userID)
	assert.Nil(t, err)
	assert.Equal(t, role, team.RoleOwner)

	got, err = model.GetForUser(context.Background(), teamID, userID)
	assert.Nil(t, err)
	assert.Equal(t, got.Slug, "acme")

	err = model.SetCurrentTeam(context.Background(), userID, teamID)
	assert.Nil(t, err)

	err = model.SetStripeCustomer(context.Background(), teamID, "cus_123")
	assert.Nil(t, err)
	err = model.UpdateSubscriptionByCustomer(context.Background(), "cus_123", team.PlanPro, team.StatusCanceled)
	assert.Nil(t, err)

	got, err = model.Get(context.Background(), teamID)
	assert.Nil(t, err)
	assert.Equal(t, got.StripeCustomerID.String, "cus_123")
	assert.Equal(t, got.Plan, team.PlanPro)
	assert.Equal(t, got.Status, team.StatusCanceled)

	resp := got.DTO()
	assert.Equal(t, resp.ID, teamID)
	assert.Equal(t, resp.StripeCustomerID, "cus_123")
}

func TestTeamModelErrors(t *testing.T) {
	t.Parallel()

	db := openTeamTestDB(t)
	model := team.Model{DB: db}

	teamID, err := model.Create(context.Background(), "Acme", "acme")
	assert.Nil(t, err)
	_, err = model.Create(context.Background(), "Other", "acme")
	assert.ErrorIs(t, err, team.ErrDuplicateSlug)

	_, err = model.GetForUser(context.Background(), teamID, 999)
	assert.ErrorIs(t, err, team.ErrNotMember)
	_, err = model.RoleForUser(context.Background(), teamID, 999)
	assert.ErrorIs(t, err, team.ErrNotMember)
}

func openTeamTestDB(t *testing.T) *sql.DB {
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
			current_team_id INTEGER
		);
		CREATE TABLE teams (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			stripe_customer_id TEXT,
			plan TEXT NOT NULL DEFAULT 'free',
			status TEXT NOT NULL DEFAULT 'active',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE team_members (
			team_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			role TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (team_id, user_id)
		);
	`)
	assert.Nil(t, err)
	return db
}

func insertTeamUser(t *testing.T, db *sql.DB) int64 {
	t.Helper()

	result, err := db.ExecContext(context.Background(), `INSERT INTO users DEFAULT VALUES`)
	assert.Nil(t, err)
	id, err := result.LastInsertId()
	assert.Nil(t, err)
	return id
}
