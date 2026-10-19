package tenant

import (
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
)

func AppMiddleware(repo Repository, sessions *auth.SessionManager, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/login" || path == "/setup" || path == "/select-company" ||
			path == "/master/setup" || path == "/master/login" || path == "/master/logout" ||
			strings.HasPrefix(path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(path, "/master/") {
			s, err := sessions.Get(r)
			if err != nil || (s.Role != "master" && !(path == "/master/return" && s.MasterImpersonation)) {
				http.Redirect(w, r, "/master/login", http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		s, err := sessions.Get(r)
		if err != nil || s.CompanyID == 0 {
			http.Redirect(w, r, "/select-company", http.StatusFound)
			return
		}

		company, err := repo.GetCompany(r.Context(), s.CompanyID)
		if err != nil || !repo.Allowed(company, time.Now()) {
			sessions.Clear(w)
			http.Redirect(w, r, "/select-company", http.StatusFound)
			return
		}

		db, err := repo.ConfiguredCompanyDB(r.Context(), company.DBName)
		if err != nil {
			http.Error(w, "company database unavailable", http.StatusInternalServerError)
			return
		}
		// pooled: do not close company DB

		if s.UserID > 0 {
			authRepo := auth.Repository{DB: db}
			version, err := authRepo.CurrentSessionVersion(r.Context(), s.UserID)
			if err != nil {
				log.Printf("tenant middleware: session version query failed: user_id=%d company_id=%d company_db=%q method=%s path=%s err=%v",
					s.UserID, s.CompanyID, company.DBName, r.Method, r.URL.Path, err)
				http.Error(w, "بررسی نشست کاربر انجام نشد؛ دوباره تلاش کنید.", http.StatusServiceUnavailable)
				return
			}
			if version != s.SessionVersion {
				sessions.Clear(w)
				http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
				return
			}
		}

		if s.UserID > 0 && path != "/section-select" && path != "/logout" {
			if s.AppSection == "" {
				http.Redirect(w, r, "/section-select?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
				return
			}
			if strings.HasPrefix(path, "/production") && s.AppSection != "production" {
				http.Redirect(w, r, "/section-select?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
				return
			}
			if s.AppSection == "production" && !strings.HasPrefix(path, "/production") {
				http.Redirect(w, r, "/production/dashboard", http.StatusFound)
				return
			}
		}

		// Keep the session's company database aligned with the authoritative master record.
		// Handlers open the company DB using s.CompanyDB, so a stale value can show an empty user list.
		s.CompanyDB = company.DBName
		s.CompanyName = company.Name
		if err := sessions.Set(w, s); err != nil {
			http.Error(w, "session error", http.StatusInternalServerError)
			return
		}

		// Pass the validated company session to handlers that use SessionFromContext.
		next.ServeHTTP(w, auth.WithSession(r, &s))
	})
}
