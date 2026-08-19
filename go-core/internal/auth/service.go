package auth

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
)

type AuthService interface {
	Register(ctx context.Context, req CreateUserRequest) (*User, error)
	Login(ctx context.Context, req LoginRequest, userAgent, ipAddress string) (*User, *Session, error)
	Me(ctx context.Context, userID string) (*User, error)
	Logout(ctx context.Context, sessionID string) error
	ValidateSession(ctx context.Context, sessionID string) (*Session, error)
}

type authservice struct {
	repo AuthRepo
	log  *slog.Logger
}

func NewService(repo AuthRepo, log *slog.Logger) AuthService {
	return &authservice{repo: repo, log: log}
}

func (s *authservice) Register(ctx context.Context, req CreateUserRequest) (*User, error) {
	existing, err := s.repo.GetByEmail(ctx, req.Email)
	if err != nil && !errors.Is(err, UserNotFoundError) {
		s.log.Error("register: failed checking existing email", "email", req.Email, "error", err)
		return nil, err
	}
	if existing != nil {
		s.log.Warn("register: email already registered", "email", req.Email)
		return nil, errors.New("email already registered")
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		s.log.Error("register: failed hashing password", "error", err)
		return nil, err
	}

	user := &User{
		Email:        req.Email,
		PasswordHash: hash,
		Name:         req.Name,
	}

	if err := s.repo.Create(ctx, user); err != nil {
		s.log.Error("register: failed creating user", "email", req.Email, "error", err)
		return nil, err
	}

	s.log.Info("register: user created", "user_id", user.ID, "email", user.Email)
	return user, nil
}

func (s *authservice) Login(ctx context.Context, req LoginRequest, userAgent, ipAddress string) (*User, *Session, error) {
	session, err := s.repo.Login(ctx, req.Email, req.Password, userAgent, ipAddress)
	if err != nil {
		s.log.Warn("login: failed", "email", req.Email, "ip", ipAddress, "error", err)
		return nil, nil, err
	}

	user, err := s.repo.Me(ctx, session.UserID.String())
	if err != nil {
		s.log.Error("login: failed fetching user after session create", "user_id", session.UserID, "error", err)
		return nil, nil, err
	}

	s.log.Info("login: success", "user_id", user.ID, "session_id", session.ID, "ip", ipAddress)
	return user, session, nil
}

func (s *authservice) Me(ctx context.Context, userID string) (*User, error) {
	if _, err := uuid.Parse(userID); err != nil {
		s.log.Warn("me: invalid user id", "user_id", userID)
		return nil, errors.New("invalid user id")
	}
	user, err := s.repo.Me(ctx, userID)
	if err != nil {
		s.log.Error("me: failed fetching user", "user_id", userID, "error", err)
		return nil, err
	}
	return user, nil
}

func (s *authservice) Logout(ctx context.Context, sessionID string) error {
	if _, err := uuid.Parse(sessionID); err != nil {
		s.log.Warn("logout: invalid session id", "session_id", sessionID)
		return errors.New("invalid session id")
	}
	if err := s.repo.Logout(ctx, sessionID); err != nil {
		s.log.Error("logout: failed", "session_id", sessionID, "error", err)
		return err
	}
	s.log.Info("logout: success", "session_id", sessionID)
	return nil
}

func (s *authservice) ValidateSession(ctx context.Context, sessionID string) (*Session, error) {
	if _, err := uuid.Parse(sessionID); err != nil {
		return nil, errors.New("invalid session id")
	}
	session, err := s.repo.GetBySessionID(ctx, sessionID)
	if err != nil {
		if !errors.Is(err, SessionNotFoundError) {
			s.log.Error("validate session: failed", "session_id", sessionID, "error", err)
		}
		return nil, err
	}
	return session, nil
}
