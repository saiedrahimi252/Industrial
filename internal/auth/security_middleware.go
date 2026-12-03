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
					t, e := NewCSRFToken()
					if e != nil {
						return e
					}
					s.CSRFToken = t
					if err := sessions.Set(w, s); err != nil {
						return err
					}
					// Make the refreshed session visible to handlers in this same request.
					// Otherwise pages rendered immediately after token initialization
					// still receive the old empty CSRF token from the incoming cookie.
					value, err := sessions.Sign(s)
					if err != nil {
						return err
					}
					cookies := r.Cookies()
					r.Header.Del("Cookie")
					for _, cookie := range cookies {
						if cookie.Name != sessions.Cookie {
							r.AddCookie(cookie)
						}
					}
					r.AddCookie(&http.Cookie{Name: sessions.Cookie, Value: value, Path: "/"})
					return nil
				}(); tokenErr != nil {
					http.Error(w, "session error", http.StatusInternalServerError)
					return
				}
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
				if s.MasterImpersonation {
					http.Error(w, "master impersonation is read-only", http.StatusForbidden)
					return
				}
				// Prefer the explicit header for JavaScript requests. FormValue parses the
				// request body and may consume multipart form data before the handler.
				// Traditional HTML forms continue to use the csrf_token field.
				supplied := r.Header.Get("X-CSRF-Token")
				if supplied == "" {
					supplied = r.FormValue("csrf_token")
				}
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
		h.Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=()")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}
