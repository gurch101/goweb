package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

var ErrDuplicateEmail = errors.New("user: duplicate email")

type User struct {
	ID            int64
	Name          string
	Email         string
	PasswordHash  sql.NullString
	CurrentTeamID sql.NullInt64
	IsStaff       bool
	CreatedAt     time.Time
}

type Model struct {
	DB interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}
}

func (m Model) Insert(ctx context.Context, name, email string) (int64, error) {
	stmt := `INSERT INTO users (name, email, created_at) VALUES (?, ?, datetime('now'))`

	result, err := m.DB.ExecContext(ctx, stmt, name, email)
	if err != nil {
		if isUniqueConstraint(err) {
			return 0, ErrDuplicateEmail
		}
		return 0, err
	}

	return result.LastInsertId()
}

func (m Model) InsertWithPassword(ctx context.Context, name, email, passwordHash string) (int64, error) {
	stmt := `INSERT INTO users (name, email, password_hash, created_at) VALUES (?, ?, ?, datetime('now'))`

	result, err := m.DB.ExecContext(ctx, stmt, name, email, passwordHash)
	if err != nil {
		if isUniqueConstraint(err) {
			return 0, ErrDuplicateEmail
		}
		return 0, err
	}

	return result.LastInsertId()
}

func (m Model) Get(ctx context.Context, id int64) (User, error) {
	stmt := `SELECT id, name, email, password_hash, current_team_id, is_staff, created_at FROM users WHERE id = ?`

	var u User
	err := m.DB.QueryRowContext(ctx, stmt, id).Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.CurrentTeamID, &u.IsStaff, &u.CreatedAt)
	if err != nil {
		return User{}, err
	}

	return u, nil
}

func (m Model) GetByEmail(ctx context.Context, email string) (User, error) {
	stmt := `SELECT id, name, email, password_hash, current_team_id, is_staff, created_at FROM users WHERE lower(email) = lower(?)`

	var u User
	err := m.DB.QueryRowContext(ctx, stmt, email).Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.CurrentTeamID, &u.IsStaff, &u.CreatedAt)
	if err != nil {
		return User{}, err
	}

	return u, nil
}

func isUniqueConstraint(err error) bool {
	message := strings.ToLower(err.Error())
	return errors.Is(err, sql.ErrNoRows) || (strings.Contains(message, "unique") && strings.Contains(message, "constraint"))
}
