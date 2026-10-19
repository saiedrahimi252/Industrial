package auth

import (
	"context"
	"database/sql"
	"errors"
	"log"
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

// SessionVersionMiddleware rejects cookies that do not own the account's active login slot.
func SessionVersionMiddleware(sessions *SessionManager, resolveDB func(context.Context, string) (*sql.DB, error), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := sessions.Get(r)
		if err != nil || sess.UserID <= 0 || strings.TrimSpace(sess.CompanyDB) == "" {
			next.ServeHTTP(w, r)
			return
		}
		db, err := resolveDB(r.Context(), sess.CompanyDB)
		if err != nil {
			log.Printf("session version check: resolve database failed: user_id=%d company_db=%q method=%s path=%s err=%v", sess.UserID, sess.CompanyDB, r.Method, r.URL.Path, err)
			http.Error(w, "بررسی نشست کاربر انجام نشد؛ دوباره تلاش کنید.", http.StatusServiceUnavailable)
			return
		}
		version, err := (Repository{DB: db}).CurrentSessionVersion(r.Context(), sess.UserID)
		if err != nil {
			log.Printf("session version check: query failed: user_id=%d company_db=%q method=%s path=%s err=%v", sess.UserID, sess.CompanyDB, r.Method, r.URL.Path, err)
			http.Error(w, "بررسی نشست کاربر انجام نشد؛ دوباره تلاش کنید.", http.StatusServiceUnavailable)
			return
		}
		if version == 0 || version != sess.SessionVersion {
			sessions.Clear(w)
			http.Redirect(w, r, "/login?session_expired=1", http.StatusFound)
			return
		}
		if err := (Repository{DB: db}).TouchSessionVersion(r.Context(), sess.UserID, sess.SessionVersion); err != nil {
			http.Error(w, "تمدید نشست کاربر انجام نشد؛ دوباره وارد شوید.", http.StatusServiceUnavailable)
			return
		}
		next.ServeHTTP(w, r)
	})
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
