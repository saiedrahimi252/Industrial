package auth

import (
	"context"
	"net/http"
)

type contextKey string

const sessionContextKey contextKey = "auth.session"

func WithSession(r *http.Request, sess *Session) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), sessionContextKey, sess))
}

func SessionFromContext(ctx context.Context) (*Session, bool) {
	sess, ok := ctx.Value(sessionContextKey).(*Session)
	return sess, ok && sess != nil
}

func RequireLogin(service Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := service.SessionFromRequest(r.Context(), r)
		if err != nil {
			service.Sessions.Clear(w)
			http.Redirect(w, r, "/login?next="+urlQueryEscape(SafeNextURL(r.URL.RequestURI(), "/")), http.StatusFound)
			return
		}
		next.ServeHTTP(w, WithSession(r, sess))
	})
}

func urlQueryEscape(value string) string {
	const hex = "0123456789ABCDEF"
	out := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			out = append(out, c)
			continue
		}
		out = append(out, '%', hex[c>>4], hex[c&15])
	}
	return string(out)
}
