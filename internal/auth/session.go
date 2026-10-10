package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	SessionCookieName = "session"
	SessionMaxAge     = 12 * time.Hour
)

var errInvalidSession = errors.New("invalid session")

// Session is the authenticated session state carried by the signed cookie.
type Session struct {
	UserID              int64             `json:"user_id"`
	Username            string            `json:"username,omitempty"`
	FullName            string            `json:"full_name,omitempty"`
	Role                string            `json:"role,omitempty"`
	ProductionAccess    bool              `json:"production_access,omitempty"`
	Permissions         []string          `json:"permissions,omitempty"`
	PermissionModes     map[string]string `json:"permission_modes,omitempty"`
	SessionVersion      int64             `json:"session_version,omitempty"`
	CompanyID           int64             `json:"company_id,omitempty"`
	CompanyDB           string            `json:"company_db,omitempty"`
	CompanyName         string            `json:"company_name,omitempty"`
	AppSection          string            `json:"app_section,omitempty"`
	MasterImpersonation bool              `json:"master_impersonation,omitempty"`
	MasterUserID        int64             `json:"master_user_id,omitempty"`
	MasterUsername      string            `json:"master_username,omitempty"`
	MasterFullName      string            `json:"master_full_name,omitempty"`
	CSRFToken           string            `json:"csrf_token,omitempty"`
	ExpiresAt           time.Time         `json:"expires_at"`
}

// SessionManager signs and verifies the session cookie with HMAC-SHA256.
type SessionManager struct {
	Secret   []byte
	Cookie   string
	MaxAge   time.Duration
	Secure   bool
	SameSite http.SameSite
}

func NewSessionManager(secret string, secure bool) (*SessionManager, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 32 {
		return nil, errors.New("session secret must be at least 32 bytes")
	}
	return &SessionManager{
		Secret: []byte(secret), Cookie: SessionCookieName, MaxAge: SessionMaxAge,
		Secure: secure, SameSite: http.SameSiteLaxMode,
	}, nil
}

func (m *SessionManager) Sign(s Session) (string, error) {
	if len(m.Secret) == 0 {
		return "", errors.New("session secret is empty")
	}
	if s.ExpiresAt.IsZero() {
		s.ExpiresAt = time.Now().Add(m.MaxAge)
	}
	payload, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, m.Secret)
	_, _ = mac.Write([]byte(body))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return body + "." + sig, nil
}

func (m *SessionManager) Verify(value string) (Session, error) {
	var s Session
	parts := strings.Split(value, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return s, errInvalidSession
	}
	mac := hmac.New(sha256.New, m.Secret)
	_, _ = mac.Write([]byte(parts[0]))
	expected := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(got, expected) {
		return s, errInvalidSession
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(payload, &s) != nil {
		return s, errInvalidSession
	}
	if s.ExpiresAt.IsZero() || !time.Now().Before(s.ExpiresAt) {
		return Session{}, errInvalidSession
	}
	return s, nil
}

func (m *SessionManager) Set(w http.ResponseWriter, s Session) error {
	value, err := m.Sign(s)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: m.Cookie, Value: value, Path: "/", MaxAge: int(m.MaxAge.Seconds()),
		HttpOnly: true, Secure: m.Secure, SameSite: m.SameSite,
	})
	return nil
}

func (m *SessionManager) Get(r *http.Request) (Session, error) {
	c, err := r.Cookie(m.Cookie)
	if err != nil {
		return Session{}, errInvalidSession
	}
	return m.Verify(c.Value)
}

func (m *SessionManager) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: m.Cookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: m.Secure, SameSite: m.SameSite,
	})
}

func NewCSRFToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func ValidCSRFToken(expected, supplied string) bool {
	if expected == "" || supplied == "" {
		return false
	}
	return hmac.Equal([]byte(expected), []byte(supplied))
}

func IsAuthenticated(r *http.Request, manager *SessionManager) bool {
	_, err := manager.Get(r)
	return err == nil
}
