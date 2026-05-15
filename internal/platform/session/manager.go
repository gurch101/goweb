package session

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

var ErrNotFound = errors.New("session: not found")

type Data map[string]string

type Manager struct {
	DB         *sql.DB
	Key        []byte
	CookieName string
	Lifetime   time.Duration
	Secure     bool
}

func (m Manager) Create(ctx context.Context, data Data) (string, time.Time, error) {
	token, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}

	expiresAt := time.Now().Add(m.lifetime())
	if err := m.insert(ctx, token, data, expiresAt); err != nil {
		return "", time.Time{}, err
	}

	return token, expiresAt, nil
}

func (m Manager) RenewToken(ctx context.Context, oldToken string, data Data) (string, time.Time, error) {
	token, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}

	expiresAt := time.Now().Add(m.lifetime())
	nonce, ciphertext, err := m.encrypt(data)
	if err != nil {
		return "", time.Time{}, err
	}

	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if oldToken != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash(oldToken)); err != nil {
			return "", time.Time{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, nonce, ciphertext, expires_at) VALUES (?, ?, ?, ?)`, tokenHash(token), nonce, ciphertext, expiresAt.Unix()); err != nil {
		return "", time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", time.Time{}, err
	}

	return token, expiresAt, nil
}

func (m Manager) Get(ctx context.Context, token string) (Data, error) {
	var nonce, ciphertext []byte
	var expiresAt int64
	err := m.DB.QueryRowContext(ctx, `SELECT nonce, ciphertext, expires_at FROM sessions WHERE token_hash = ?`, tokenHash(token)).Scan(&nonce, &ciphertext, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if time.Now().Unix() >= expiresAt {
		_ = m.Delete(ctx, token)
		return nil, ErrNotFound
	}

	return m.decrypt(nonce, ciphertext)
}

func (m Manager) Delete(ctx context.Context, token string) error {
	_, err := m.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash(token))
	return err
}

func (m Manager) PutCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     m.cookieName(),
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   m.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (m Manager) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     m.cookieName(),
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (m Manager) insert(ctx context.Context, token string, data Data, expiresAt time.Time) error {
	nonce, ciphertext, err := m.encrypt(data)
	if err != nil {
		return err
	}

	_, err = m.DB.ExecContext(ctx, `INSERT INTO sessions (token_hash, nonce, ciphertext, expires_at) VALUES (?, ?, ?, ?)`, tokenHash(token), nonce, ciphertext, expiresAt.Unix())
	return err
}

func (m Manager) encrypt(data Data) ([]byte, []byte, error) {
	block, err := aes.NewCipher(m.Key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}

	plaintext, err := json.Marshal(data)
	if err != nil {
		return nil, nil, err
	}

	return nonce, gcm.Seal(nil, nonce, plaintext, nil), nil
}

func (m Manager) decrypt(nonce, ciphertext []byte) (Data, error) {
	block, err := aes.NewCipher(m.Key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}

	var data Data
	if err := json.Unmarshal(plaintext, &data); err != nil {
		return nil, err
	}

	return data, nil
}

func (m Manager) cookieName() string {
	if m.CookieName == "" {
		return "goweb_session"
	}

	return m.CookieName
}

func (m Manager) lifetime() time.Duration {
	if m.Lifetime <= 0 {
		return 12 * time.Hour
	}

	return m.Lifetime
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func KeyFromString(value string) ([]byte, error) {
	key := []byte(value)
	switch len(key) {
	case 16, 24, 32:
		return key, nil
	default:
		return nil, fmt.Errorf("session key must be 16, 24, or 32 bytes, got %d", len(key))
	}
}
