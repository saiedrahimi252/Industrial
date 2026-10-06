package auth

import (
	"net/http"
)

func CSRFMiddleware(sessions *SessionManager, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err == nil {
			if s.CSRFToken == "" {
				if tokenErr := func() error {
					t, e := NewCSRFToken(); if e != nil { return e }
					s.CSRFToken = t
					return sessions.Set(w, s)
				}(); tokenErr != nil {
					http.Error(w, "session error", http.StatusInternalServerError)
					return
				}
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
				if s.Role == "master" && s.CompanyID != 0 && s.UserID != 0 {
					http.Error(w, "master impersonation is read-only", http.StatusForbidden)
					return
				}
				supplied := r.FormValue("csrf_token")
				if !ValidCSRFToken(s.CSRFToken, supplied) {
					http.Error(w, "invalid csrf token", http.StatusBadRequest)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}
