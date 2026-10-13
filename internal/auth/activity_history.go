package auth

import (
	"context"
	"database/sql"
	"html"
	"log"
	"net/http"
	"strings"
	"time"
)

// LoginHistory displays the most recent audit events for company administrators.
func LoginHistory(w http.ResponseWriter, r *http.Request, audit AuditRepository) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	if audit.DB == nil {
		http.Error(w, "database unavailable", 500)
		return
	}
	if err := audit.EnsureSchema(r.Context()); err != nil {
		log.Printf("audit schema: %v", err)
		http.Error(w, "audit unavailable", 500)
		return
	}
	rows, err := audit.DB.QueryContext(r.Context(), "SELECT TOP 300 ISNULL(username,''),action,event_time,ISNULL(ip_address,'') FROM dbo.audit_log ORDER BY id DESC")
	if err != nil {
		log.Printf("audit query: %v", err)
		http.Error(w, "audit query failed", 500)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(`<!doctype html><html lang="fa" dir="rtl"><meta charset="utf-8"><title>تاریخچه فعالیت کاربران</title><style>body{font-family:Tahoma,Arial;background:#f5f7fb;margin:25px;color:#243047}main{max-width:1100px;margin:auto;background:white;border-radius:12px;padding:22px}table{border-collapse:collapse;width:100%}td,th{border-bottom:1px solid #ddd;padding:12px;text-align:right}th{background:#e8f0f8}a{color:#0d6efd}</style><main><a href="/admin/users">بازگشت به مدیریت کاربران</a><h2>تاریخچه ورود، خروج و فعالیت کاربران</h2><table><tr><th>کاربر</th><th>عملیات</th><th>زمان</th><th>IP</th></tr>`))
	for rows.Next() {
		var username, action, eventTime, ip string
		if err := rows.Scan(&username, &action, &eventTime, &ip); err != nil {
			log.Printf("audit scan: %v", err)
			break
		}
		w.Write([]byte("<tr><td>" + html.EscapeString(username) + "</td><td>" + html.EscapeString(action) + "</td><td>" + html.EscapeString(eventTime) + "</td><td>" + html.EscapeString(ip) + "</td></tr>"))
	}
	w.Write([]byte("</table></main></html>"))
}

// ActivityMiddleware records successful changes without modifying existing handlers.
func ActivityMiddleware(sessions *SessionManager, companyDB func(*http.Request, string) (*sql.DB, error), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 || s.CompanyDB == "" || r.Method != http.MethodPost || strings.HasPrefix(r.URL.Path, "/login") || strings.HasPrefix(r.URL.Path, "/logout") || strings.HasPrefix(r.URL.Path, "/master/") {
			next.ServeHTTP(w, r)
			return
		}
		capture := &activityStatusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(capture, r)
		if capture.status >= 400 {
			return
		}
		db, err := companyDB(r, s.CompanyDB)
		if err != nil {
			log.Printf("activity database: %v", err)
			return
		}
		audit := AuditRepository{DB: db}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := audit.EnsureSchema(ctx); err != nil {
			log.Printf("activity schema: %v", err)
			return
		}
		action := r.Method + " " + r.URL.Path
		if err := audit.Record(ctx, s.UserID, s.Username, action, r); err != nil {
			log.Printf("activity record: %v", err)
		}
	})
}

type activityStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *activityStatusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
