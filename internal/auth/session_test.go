package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionRoundTrip(t *testing.T) {
	m, err := NewSessionManager("01234567890123456789012345678901", true)
	if err != nil {
		t.Fatal(err)
	}
	token, err := m.Sign(Session{UserID: 7, Username: "u", Role: "user", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if s.UserID != 7 || s.Username != "u" || s.Role != "user" {
		t.Fatalf("unexpected session: %+v", s)
	}
}

func TestSessionTamperAndExpiryRejected(t *testing.T) {
	m, _ := NewSessionManager("01234567890123456789012345678901", false)
	token, _ := m.Sign(Session{UserID: 1, ExpiresAt: time.Now().Add(time.Hour)})
	if _, err := m.Verify(token + "x"); err == nil {
		t.Fatal("tampered session accepted")
	}
	expired, _ := m.Sign(Session{UserID: 1, ExpiresAt: time.Now().Add(-time.Minute)})
	if _, err := m.Verify(expired); err == nil {
		t.Fatal("expired session accepted")
	}
}

func TestSessionCookieFlags(t *testing.T) {
	m, _ := NewSessionManager("01234567890123456789012345678901", true)
	rr := httptest.NewRecorder()
	err := m.Set(rr, Session{UserID: 2, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	res := rr.Result()
	cookies := res.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies=%d", len(cookies))
	}
	c := cookies[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("unexpected cookie: %+v", c)
	}
}

func TestCSRFToken(t *testing.T) {
	a, err := NewCSRFToken()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewCSRFToken()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || len(a) < 40 {
		t.Fatal("weak or repeated CSRF token")
	}
	if !ValidCSRFToken(a, a) {
		t.Fatal("valid token rejected")
	}
	if ValidCSRFToken(a, b) || ValidCSRFToken(a, "") {
		t.Fatal("invalid token accepted")
	}
}

func TestIndependentDeviceSessionsRemainValid(t *testing.T) {
	m, err := NewSessionManager("01234567890123456789012345678901", true)
	if err != nil {
		t.Fatal(err)
	}
	version := int64(7)
	first, err := m.Sign(Session{UserID: 42, SessionVersion: version, CSRFToken: "desktop-token", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.Sign(Session{UserID: 42, SessionVersion: version, CSRFToken: "mobile-token", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{first, second} {
		got, err := m.Verify(token)
		if err != nil {
			t.Fatalf("valid device session rejected: %v", err)
		}
		if got.UserID != 42 || got.SessionVersion != version {
			t.Fatalf("unexpected session: %+v", got)
		}
	}
	if first == second {
		t.Fatal("device sessions should have independent CSRF tokens")
	}
}
