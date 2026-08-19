package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	UserNotFoundError       = errors.New("user not found")
	InvalidCredentialsError = errors.New("invalid credentials")
	SessionNotFoundError    = errors.New("session not found")
)

type AuthRepo interface {
	Create(ctx context.Context, user *User) error
	Login(ctx context.Context, email string, password string, userAgent string, ipAddress string) (*Session, error)
	Me(ctx context.Context, userID string) (*User, error)
	Logout(ctx context.Context, sessionID string) error
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetBySessionID(ctx context.Context, sessionID string) (*Session, error)
}

type authRepo struct {
	pool *pgxpool.Pool
}

func NewAuthRepo(pool *pgxpool.Pool) AuthRepo {
	return &authRepo{pool: pool}
}

func (r *authRepo) Create(ctx context.Context, user *User) error {
	return r.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, name)
		VALUES ($1, $2, $3)
		RETURNING id, is_verified, created_at, updated_at
	`, user.Email, user.PasswordHash, user.Name).Scan(
		&user.ID, &user.IsVerified, &user.CreatedAt, &user.UpdatedAt,
	)
}

func (r *authRepo) Login(ctx context.Context, email, password, userAgent, ipAddress string) (*Session, error) {
	var user User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash FROM users WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &user.PasswordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, UserNotFoundError
		}
		return nil, err
	}

	if !CheckPasswordHash(password, user.PasswordHash) {
		return nil, InvalidCredentialsError
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var session Session
	err = tx.QueryRow(ctx, `
		INSERT INTO sessions (user_id, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, now() + interval '7 days')
		RETURNING id, user_id, user_agent, ip_address, expires_at, revoked_at, created_at
	`, user.ID, userAgent, ipAddress).Scan(
		&session.ID, &session.UserID, &session.UserAgent,
		&session.IPAddress, &session.ExpiresAt, &session.RevokedAt, &session.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &session, nil
}

func (r *authRepo) Me(ctx context.Context, userID string) (*User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, name, is_verified, created_at, updated_at
		FROM users WHERE id = $1
	`, userID).Scan(&u.ID, &u.Email, &u.Name, &u.IsVerified, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, UserNotFoundError
		}
		return nil, err
	}
	return &u, nil
}

func (r *authRepo) Logout(ctx context.Context, sessionID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL
	`, sessionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return SessionNotFoundError
	}
	return nil
}

func (r *authRepo) GetByEmail(ctx context.Context, email string) (*User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, name, is_verified, created_at, updated_at
		FROM users WHERE email = $1
	`, email).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.IsVerified, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, UserNotFoundError
		}
		return nil, err
	}
	return &u, nil
}

func (r *authRepo) GetBySessionID(ctx context.Context, sessionID string) (*Session, error) {
	var s Session
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, user_agent, ip_address, expires_at, revoked_at, created_at
		FROM sessions
		WHERE id = $1 AND revoked_at IS NULL AND expires_at > now()
	`, sessionID).Scan(
		&s.ID, &s.UserID, &s.UserAgent, &s.IPAddress, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, SessionNotFoundError
		}
		return nil, err
	}
	return &s, nil
}
