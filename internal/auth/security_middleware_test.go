package auth

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSRFMiddlewareRejectsMissingToken(t *testing.T) {
	s, _ := NewSessionManager(strings.Repeat("x", 32), false)
	token, _ := NewCSRFToken()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	if err := s.Set(rec, Session{UserID: 1, CSRFToken: token}); err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", rec.Header().Get("Set-Cookie"))
	rec = httptest.NewRecorder()
	CSRFMiddleware(s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestCSRFMiddlewareRefreshesSessionForCurrentRequest(t *testing.T) {
	s, _ := NewSessionManager(strings.Repeat("x", 32), false)
	rec := httptest.NewRecorder()
	if err := s.Set(rec, Session{UserID: 1}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/devices/1/profile?components=1", nil)
	req.Header.Set("Cookie", rec.Header().Get("Set-Cookie"))
	rec = httptest.NewRecorder()

	var token string
	CSRFMiddleware(s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, err := s.Get(r)
		if err != nil {
			t.Fatalf("handler could not read refreshed session: %v", err)
		}
		token = current.CSRFToken
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d", rec.Code)
	}
	if token == "" {
		t.Fatal("handler received an empty CSRF token after middleware refresh")
	}
	cookies := rec.Result().Cookies()
	found := false
	for _, cookie := range cookies {
		if cookie.Name == SessionCookieName {
			refreshed, err := s.Verify(cookie.Value)
			if err != nil || refreshed.CSRFToken != token {
				t.Fatalf("response cookie does not contain refreshed token: %v", err)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("middleware did not refresh the session cookie")
	}
}

func TestCSRFMiddlewareAcceptsValidToken(t *testing.T) {
	s, _ := NewSessionManager(strings.Repeat("x", 32), false)
	token, _ := NewCSRFToken()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("csrf_token="+token))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	_ = s.Set(rec, Session{UserID: 1, CSRFToken: token})
	req.Header.Set("Cookie", rec.Header().Get("Set-Cookie"))
	rec = httptest.NewRecorder()
	CSRFMiddleware(s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(rec, req)
	if rec.Code != 204 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestCSRFMiddlewareAcceptsHeaderToken(t *testing.T) {
	s, _ := NewSessionManager(strings.Repeat("x", 32), false)
	token, _ := NewCSRFToken()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("X-CSRF-Token", token)
	rec := httptest.NewRecorder()
	_ = s.Set(rec, Session{UserID: 1, CSRFToken: token})
	req.Header.Set("Cookie", rec.Header().Get("Set-Cookie"))
	rec = httptest.NewRecorder()
	CSRFMiddleware(s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(rec, req)
	if rec.Code != 204 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestCSRFMiddlewareBlocksMasterImpersonationWrites(t *testing.T) {
	s, _ := NewSessionManager(strings.Repeat("x", 32), false)
	token, _ := NewCSRFToken()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("csrf_token="+token))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	_ = s.Set(rec, Session{UserID: 1, Role: "admin", CompanyID: 2, MasterImpersonation: true, CSRFToken: token})
	req.Header.Set("Cookie", rec.Header().Get("Set-Cookie"))
	rec = httptest.NewRecorder()
	CSRFMiddleware(s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestCSRFMismatchLogsFingerprintsWithoutTokens(t *testing.T) {
	sessions, _ := NewSessionManager(strings.Repeat("x", 32), false)
	expected, _ := NewCSRFToken()
	supplied, _ := NewCSRFToken()
	req := httptest.NewRequest(http.MethodPost, "/api/device-components", nil)
	req.Header.Set("X-CSRF-Token", supplied)
	cookieResponse := httptest.NewRecorder()
	if err := sessions.Set(cookieResponse, Session{UserID: 1, CSRFToken: expected}); err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookieResponse.Header().Get("Set-Cookie"))

	var logs bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previousOutput)

	rec := httptest.NewRecorder()
	CSRFMiddleware(sessions, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run for a mismatched CSRF token")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusBadRequest)
	}
	line := logs.String()
	if !strings.Contains(line, "csrf_rejected") ||
		!strings.Contains(line, "path=\"/api/device-components\"") ||
		!strings.Contains(line, "expected_fp="+csrfFingerprint(expected)) ||
		!strings.Contains(line, "supplied_fp="+csrfFingerprint(supplied)) {
		t.Fatalf("diagnostic log is missing expected fields: %q", line)
	}
	if strings.Contains(line, expected) || strings.Contains(line, supplied) {
		t.Fatal("diagnostic log must never contain raw CSRF tokens")
	}
}
