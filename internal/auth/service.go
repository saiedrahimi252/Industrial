package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInactiveUser       = errors.New("inactive user")
	ErrSessionVersion     = errors.New("session version mismatch")
)

type Service struct {
	Repo     Repository
	Sessions *SessionManager
}

func (s Service) Authenticate(ctx context.Context, username, password string) (*User, []string, map[string]string, error) {
	u, err := s.Repo.FindUser(ctx, strings.TrimSpace(username))
	if err != nil {
		return nil, nil, nil, ErrInvalidCredentials
	}
	if u == nil || !VerifyWerkzeugPasswordHash(password, u.PasswordHash) {
		return nil, nil, nil, ErrInvalidCredentials
	}
	if !u.IsActive {
		return nil, nil, nil, ErrInactiveUser
	}
	if err := s.Repo.MigrateLegacyPermissions(ctx); err != nil {
		return nil, nil, nil, err
	}
	perms, err := s.Repo.Permissions(ctx, u.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	modes, err := s.Repo.PermissionModes(ctx, u.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	return u, perms, modes, nil
}

func (s Service) SessionFromRequest(ctx context.Context, r *http.Request) (*Session, error) {
	if s.Sessions == nil {
		return nil, ErrInvalidCredentials
	}
	sess, err := s.Sessions.Get(r)
	if err != nil {
		return nil, err
	}
	if sess.UserID <= 0 {
		return nil, ErrInvalidCredentials
	}
	version, err := s.Repo.CurrentSessionVersion(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	if version != sess.SessionVersion {
		return nil, ErrSessionVersion
	}
	return &sess, nil
}

func IsNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
