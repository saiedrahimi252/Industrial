package tenant

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
)

type companyDBContextKey struct{}

// WithCompanyDB stores the already validated pooled company connection for handlers.
func WithCompanyDB(ctx context.Context, db *sql.DB) context.Context {
	return context.WithValue(ctx, companyDBContextKey{}, db)
}

// CompanyDBFromContext returns the validated pooled company connection, if present.
func CompanyDBFromContext(ctx context.Context) (*sql.DB, bool) {
	db, ok := ctx.Value(companyDBContextKey{}).(*sql.DB)
	return db, ok && db != nil
}

func AppMiddleware(repo Repository, sessions *auth.SessionManager, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		trackRequestDetail := r.Method == http.MethodGet && strings.HasPrefix(path, "/requests/")
		middlewareStarted := time.Now()
		middlewareStage := middlewareStarted
		logDetailStage := func(stage string) {
			if trackRequestDetail {
				log.Printf("request_detail_timing path=%q stage=%s elapsed=%s", path, stage, time.Since(middlewareStage))
				middlewareStage = time.Now()
			}
		}
		if trackRequestDetail {
			defer func() {
				log.Printf("request_detail_timing path=%q stage=middleware_total elapsed=%s", path, time.Since(middlewareStarted))
			}()
		}
		if path == "/login" || path == "/setup" || path == "/select-company" ||
			path == "/master/setup" || path == "/master/login" || path == "/master/logout" ||
			path == "/manifest.webmanifest" || path == "/service-worker.js" ||
			strings.HasPrefix(path, "/pwa/") || strings.HasPrefix(path, "/static/") {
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
		logDetailStage("session_read")
		if err != nil || s.CompanyID == 0 {
			http.Redirect(w, r, "/select-company", http.StatusFound)
			return
		}

		company, err := repo.GetCompany(r.Context(), s.CompanyID)
		logDetailStage("company_lookup_and_access")
		if err != nil || !repo.Allowed(company, time.Now()) {
			sessions.Clear(w)
			http.Redirect(w, r, "/select-company", http.StatusFound)
			return
		}

		companyDB, err := repo.ConfiguredCompanyDB(r.Context(), company.DBName)
		logDetailStage("company_db_resolution")
		if err != nil {
			http.Error(w, "company database unavailable", http.StatusInternalServerError)
			return
		}
		// pooled: do not close company DB
		r = r.WithContext(WithCompanyDB(r.Context(), companyDB))

		if s.UserID > 0 && path != "/section-select" && path != "/logout" {
			if s.AppSection == "" {
				http.Redirect(w, r, "/section-select?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
				return
			}
			if strings.HasPrefix(path, "/production") && s.AppSection != "production" {
				http.Redirect(w, r, "/section-select?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
				return
			}
			if s.AppSection == "production" && !strings.HasPrefix(path, "/production") && path != "/company-logo" && path != "/admin/company-logo" {
				http.Redirect(w, r, "/production/dashboard", http.StatusFound)
				return
			}
		}

		// The authenticated logo is a static file; avoid resolving a SQL connection for each header image.
		if path == "/company-logo" {
			s.CompanyDB = company.DBName
			s.CompanyName = company.Name
			if err := sessions.Set(w, s); err != nil {
				http.Error(w, "session error", http.StatusInternalServerError)
				return
			}
			next.ServeHTTP(w, auth.WithSession(r, &s))
			return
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
		logDetailStage("session_sync_and_authorization")
		next.ServeHTTP(w, auth.WithSession(r, &s))
		logDetailStage("handler_execution")
	})
}
