package auth

import (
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
