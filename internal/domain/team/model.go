package team

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"

	PlanFree       = "free"
	PlanPro        = "pro"
	PlanEnterprise = "enterprise"

	StatusActive   = "active"
	StatusCanceled = "canceled"
)

var (
	ErrDuplicateSlug = errors.New("team: duplicate slug")
	ErrNotMember     = errors.New("team: user is not a team member")
)

type Team struct {
	ID               int64
	Name             string
	Slug             string
	StripeCustomerID sql.NullString
	Plan             string
	Status           string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type Member struct {
	TeamID    int64
	UserID    int64
	Role      string
	CreatedAt time.Time
}

type Model struct {
	DB interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}
}

func (m Model) Create(ctx context.Context, name, slug string) (int64, error) {
	result, err := m.DB.ExecContext(ctx, `INSERT INTO teams (name, slug) VALUES (?, ?)`, name, slug)
	if err != nil {
		if isUniqueConstraint(err) {
			return 0, ErrDuplicateSlug
		}
		return 0, err
	}

	return result.LastInsertId()
}

func (m Model) AddMember(ctx context.Context, teamID, userID int64, role string) error {
	_, err := m.DB.ExecContext(ctx, `INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`, teamID, userID, role)
	return err
}

func (m Model) SetCurrentTeam(ctx context.Context, userID, teamID int64) error {
	_, err := m.DB.ExecContext(ctx, `UPDATE users SET current_team_id = ? WHERE id = ?`, teamID, userID)
	return err
}

func (m Model) Get(ctx context.Context, id int64) (Team, error) {
	stmt := `SELECT id, name, slug, stripe_customer_id, plan, status, created_at, updated_at FROM teams WHERE id = ?`

	var t Team
	err := m.DB.QueryRowContext(ctx, stmt, id).Scan(&t.ID, &t.Name, &t.Slug, &t.StripeCustomerID, &t.Plan, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return Team{}, err
	}

	return t, nil
}

func (m Model) GetForUser(ctx context.Context, teamID, userID int64) (Team, error) {
	stmt := `
		SELECT t.id, t.name, t.slug, t.stripe_customer_id, t.plan, t.status, t.created_at, t.updated_at
		FROM teams t
		INNER JOIN team_members tm ON tm.team_id = t.id
		WHERE t.id = ? AND tm.user_id = ?`

	var t Team
	err := m.DB.QueryRowContext(ctx, stmt, teamID, userID).Scan(&t.ID, &t.Name, &t.Slug, &t.StripeCustomerID, &t.Plan, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Team{}, ErrNotMember
	}
	if err != nil {
		return Team{}, err
	}

	return t, nil
}

func (m Model) RoleForUser(ctx context.Context, teamID, userID int64) (string, error) {
	var role string
	err := m.DB.QueryRowContext(ctx, `SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`, teamID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotMember
	}
	if err != nil {
		return "", err
	}
	return role, nil
}

func (m Model) UpdateSubscriptionByCustomer(ctx context.Context, stripeCustomerID, plan, status string) error {
	_, err := m.DB.ExecContext(ctx, `
		UPDATE teams
		SET plan = ?, status = ?, updated_at = datetime('now')
		WHERE stripe_customer_id = ?`, plan, status, stripeCustomerID)
	return err
}

func (m Model) SetStripeCustomer(ctx context.Context, teamID int64, stripeCustomerID string) error {
	_, err := m.DB.ExecContext(ctx, `UPDATE teams SET stripe_customer_id = ?, updated_at = datetime('now') WHERE id = ?`, stripeCustomerID, teamID)
	return err
}

func (t Team) DTO() Response {
	return Response{
		ID:               t.ID,
		Name:             t.Name,
		Slug:             t.Slug,
		StripeCustomerID: t.StripeCustomerID.String,
		Plan:             t.Plan,
		Status:           t.Status,
	}
}

func isUniqueConstraint(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique") && strings.Contains(message, "constraint")
}
