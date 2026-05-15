package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

var ErrTokenNotFound = errors.New("auth: token not found")

type Invite struct {
	ID        int64
	TeamID    int64
	Email     string
	Role      string
	ExpiresAt time.Time
}

type Model struct {
	DB interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
		QueryRowContext(context.Context, string, ...any) *sql.Row
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	}
}

func (m Model) CreateInvite(ctx context.Context, teamID int64, email, role string, ttl time.Duration) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}

	_, err = m.DB.ExecContext(ctx, `
		INSERT INTO team_invites (team_id, email, role, token_hash, expires_at)
		VALUES (?, ?, ?, ?, ?)`, teamID, email, role, TokenHash(token), time.Now().Add(ttl).UTC())
	if err != nil {
		return "", err
	}

	return token, nil
}

func (m Model) GetValidInvite(ctx context.Context, token string) (Invite, error) {
	var inv Invite
	err := m.DB.QueryRowContext(ctx, `
		SELECT id, team_id, email, role, expires_at
		FROM team_invites
		WHERE token_hash = ? AND accepted_at IS NULL AND expires_at > datetime('now')`, TokenHash(token)).
		Scan(&inv.ID, &inv.TeamID, &inv.Email, &inv.Role, &inv.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrTokenNotFound
	}
	if err != nil {
		return Invite{}, err
	}

	return inv, nil
}

func (m Model) AcceptInvite(ctx context.Context, inviteID, teamID, userID int64, role string) error {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`, teamID, userID, role); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE team_invites SET accepted_at = datetime('now') WHERE id = ?`, inviteID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET current_team_id = ? WHERE id = ?`, teamID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func (m Model) CreatePasswordReset(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}

	_, err = m.DB.ExecContext(ctx, `
		INSERT INTO password_resets (user_id, token_hash, expires_at)
		VALUES (?, ?, ?)`, userID, TokenHash(token), time.Now().Add(ttl).UTC())
	if err != nil {
		return "", err
	}

	return token, nil
}

func (m Model) ResetPassword(ctx context.Context, token, passwordHash string) error {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var resetID, userID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id, user_id
		FROM password_resets
		WHERE token_hash = ? AND used_at IS NULL AND expires_at > datetime('now')`, TokenHash(token)).
		Scan(&resetID, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTokenNotFound
	}
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE password_resets SET used_at = datetime('now') WHERE id = ?`, resetID); err != nil {
		return err
	}

	return tx.Commit()
}

func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
