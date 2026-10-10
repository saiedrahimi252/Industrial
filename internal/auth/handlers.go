package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/web"
)

type HTTPHandler struct {
	Service  Service
	Audit    AuditRepository
	Throttle *LoginLimiter
	UserLimit *int
}

type LoginLimiter struct {
	inner *struct{}
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{}
}

func (l *LoginLimiter) TooMany(key string) bool {
	return TooManyLoginAttempts(key)
}

func (l *LoginLimiter) Record(key string) {
	RecordLoginAttempt(key)
}

func (l *LoginLimiter) Clear(key string) {
	ClearLoginAttempts(key)
}

func (h HTTPHandler) Login(w http.ResponseWriter, r *http.Request, companyID int64, companyDB, companyName string) {
	if r.Method == http.MethodGet {
		csrf := ""
		if s, err := h.Service.Sessions.Get(r); err == nil { csrf = s.CSRFToken }
		web.Render(w, "login.html", map[string]any{"CompanyName": companyName, "CSRF": csrf})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	key := r.RemoteAddr
	if h.Throttle != nil && h.Throttle.TooMany(key) {
		http.Error(w, "too many login attempts", http.StatusTooManyRequests)
		return
	}

	user, perms, modes, err := h.Service.Authenticate(r.Context(), username, password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			if h.Throttle != nil {
				h.Throttle.Record(key)
			}
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}
		if errors.Is(err, ErrInactiveUser) {
			http.Error(w, "inactive user", http.StatusForbidden)
			return
		}
		http.Error(w, "authentication failed", http.StatusInternalServerError)
		return
	}

	if h.Throttle != nil {
		h.Throttle.Clear(key)
	}
	csrf, err := NewCSRFToken()
	if err != nil {
		http.Error(w, "unable to create session", http.StatusInternalServerError)
		return
	}
	s := Session{
		UserID: user.ID, Username: user.Username, FullName: user.FullName,
		Role: user.Role, ProductionAccess: user.ProductionAccess,
		Permissions: perms, PermissionModes: modes, SessionVersion: user.SessionVersion,
		CompanyID: companyID, CompanyDB: companyDB, CompanyName: companyName,
		CSRFToken: csrf,
	}
	if err := h.Service.Sessions.Set(w, s); err != nil {
		http.Error(w, "unable to create session", http.StatusInternalServerError)
		return
	}
	if h.Audit.DB != nil {
		_ = h.Audit.Record(context.Background(), user.ID, user.Username, "login", r)
	}
	next := SafeNextURL(r.URL.Query().Get("next"), "/")
	http.Redirect(w, r, "/section-select?next="+urlQueryEscape(next), http.StatusFound)
}

func (h HTTPHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if h.Service.Sessions != nil {
		if s, err := h.Service.Sessions.Get(r); err == nil && h.Audit.DB != nil {
			_ = h.Audit.Record(context.Background(), s.UserID, s.Username, "logout", r)
		}
		h.Service.Sessions.Clear(w)
	}
	http.Redirect(w, r, "/select-company", http.StatusFound)
}
