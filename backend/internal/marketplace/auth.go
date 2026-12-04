package marketplace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const sessionLifetime = 7 * 24 * time.Hour

func (s *Store) RegisterUser(ctx context.Context, email, password, displayName string) (User, error) {
	email = normalizeEmail(email)
	displayName = strings.TrimSpace(displayName)
	if !validEmail(email) || len(password) < 8 || len(password) > 72 || displayName == "" || len(displayName) > 80 {
		return User{}, ErrInvalidRegistration
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, fmt.Errorf("hash account password: %w", err)
	}
	var user User
	err = s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name, account_type)
		VALUES ($1, $2, $3, 'customer')
		RETURNING id, email, display_name`, email, string(hash), displayName).
		Scan(&user.ID, &user.Email, &user.DisplayName)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return User{}, ErrEmailExists
		}
		return User{}, fmt.Errorf("create customer account: %w", err)
	}
	return user, nil
}

func (s *Store) AuthenticateUser(ctx context.Context, email, password string) (User, error) {
	var user User
	var passwordHash string
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, display_name, password_hash
		FROM users
		WHERE lower(email) = $1 AND account_type = 'customer'`, normalizeEmail(email)).
		Scan(&user.ID, &user.Email, &user.DisplayName, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil) {
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, fmt.Errorf("find customer account: %w", err)
	}
	return user, nil
}

func (s *Store) CreateSession(ctx context.Context, user User) (AuthSession, error) {
	var tokenBytes [32]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return AuthSession{}, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes[:])
	tokenHash := sha256.Sum256([]byte(token))
	expiresAt := time.Now().UTC().Add(sessionLifetime)
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO auth_sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)`, tokenHash[:], user.ID, expiresAt); err != nil {
		return AuthSession{}, fmt.Errorf("create account session: %w", err)
	}
	return AuthSession{Token: token, User: user, ExpiresAt: expiresAt}, nil
}

func (s *Store) GetSessionUser(ctx context.Context, token string) (User, error) {
	tokenHash := sha256.Sum256([]byte(token))
	var user User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.display_name
		FROM auth_sessions AS sesh
		JOIN users AS u ON u.id = sesh.user_id
		WHERE sesh.token_hash = $1 AND sesh.revoked_at IS NULL
		  AND sesh.expires_at > CURRENT_TIMESTAMP AND u.account_type = 'customer'`, tokenHash[:]).
		Scan(&user.ID, &user.Email, &user.DisplayName)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUnauthorized
	}
	if err != nil {
		return User{}, fmt.Errorf("load account session: %w", err)
	}
	return user, nil
}

func (s *Store) RevokeSession(ctx context.Context, token string) error {
	tokenHash := sha256.Sum256([]byte(token))
	if _, err := s.pool.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = CURRENT_TIMESTAMP
		WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash[:]); err != nil {
		return fmt.Errorf("revoke account session: %w", err)
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	if len(email) > 254 {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email && strings.Contains(email, "@")
}