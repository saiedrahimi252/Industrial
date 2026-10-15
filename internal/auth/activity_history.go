package auth

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/jalali"
)

// LoginHistory displays the most recent audit events for company administrators.
func LoginHistory(w http.ResponseWriter, r *http.Request, audit AuditRepository) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if audit.DB == nil {
		http.Error(w, "database unavailable", http.StatusInternalServerError)
		return
	}
	if err := audit.EnsureSchema(r.Context()); err != nil {
		log.Printf("audit schema: %v", err)
		http.Error(w, "audit unavailable", http.StatusInternalServerError)
		return
	}

	rows, err := audit.DB.QueryContext(r.Context(), "SELECT TOP 300 ISNULL(username,''), action, CONVERT(varchar(19), event_time, 120), ISNULL(ip_address,'') FROM dbo.audit_log ORDER BY id DESC")
	if err != nil {
		log.Printf("audit query: %v", err)
		http.Error(w, "audit query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type auditEntry struct {
		username  string
		action    string
		eventTime string
		ip        string
	}
	entries := make([]auditEntry, 0, 100)
	for rows.Next() {
		var entry auditEntry
		if err := rows.Scan(&entry.username, &entry.action, &entry.eventTime, &entry.ip); err != nil {
			log.Printf("audit scan: %v", err)
			http.Error(w, "audit data could not be read", http.StatusInternalServerError)
			return
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		log.Printf("audit rows: %v", err)
		http.Error(w, "audit data could not be read", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(`<!doctype html>
<html lang="fa" dir="rtl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>تاریخچه فعالیت کاربران</title>
<style>
:root{color-scheme:light;--ink:#172033;--muted:#65718a;--line:#e5eaf2;--blue:#2459a9;--blue-soft:#edf4ff}
*{box-sizing:border-box}
body{margin:0;background:#f3f6fb;color:var(--ink);font-family:Tahoma,Arial,sans-serif;font-size:14px;line-height:1.8}
.page{max-width:1240px;margin:32px auto;padding:0 18px}
.topbar{display:flex;align-items:center;justify-content:space-between;gap:16px;flex-wrap:wrap;margin-bottom:20px}
.heading h1{font-size:23px;line-height:1.5;margin:0 0 5px;font-weight:700}
.heading p{margin:0;color:var(--muted);font-size:13px}
.back{display:inline-flex;align-items:center;gap:8px;padding:9px 14px;border:1px solid #d8e2f0;border-radius:10px;background:#fff;color:var(--blue);text-decoration:none;font-weight:700}
.back:hover{background:var(--blue-soft)}
.panel{background:#fff;border:1px solid var(--line);border-radius:16px;box-shadow:0 8px 28px rgba(25,48,85,.06);overflow:hidden}
.panel-head{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:16px 20px;border-bottom:1px solid var(--line)}
.panel-head strong{font-size:15px}
.count{display:inline-block;border-radius:20px;background:var(--blue-soft);color:var(--blue);padding:3px 10px;font-size:12px;font-weight:700}
.table-wrap{width:100%;overflow-x:auto}
table{border-collapse:collapse;width:100%;min-width:680px}
th,td{padding:13px 18px;text-align:right;border-bottom:1px solid var(--line);white-space:nowrap}
th{background:#f8faff;color:#53617a;font-size:12px;font-weight:700}
tbody tr:hover{background:#fafcff}
tbody tr:last-child td{border-bottom:0}
.username{font-weight:700}
.action{display:inline-block;max-width:380px;overflow-wrap:anywhere;white-space:normal;background:#f1f5f9;border:1px solid #e5eaf0;border-radius:7px;padding:2px 8px;color:#334155;font-size:12px;direction:ltr;text-align:left}
.datetime{font-variant-numeric:tabular-nums;direction:ltr;display:inline-block;color:#34445d}
.ip{font-family:Consolas,monospace;direction:ltr;display:inline-block;color:#53617a}
.empty{text-align:center;padding:36px 16px;color:var(--muted)}
.footer{padding:12px 20px;color:var(--muted);font-size:12px;background:#fbfcfe;border-top:1px solid var(--line)}
@media(max-width:640px){.page{margin:18px auto;padding:0 10px}.heading h1{font-size:19px}.panel-head{padding:13px 14px}th,td{padding:11px 13px}}
</style>
</head>
<body>
<div class="page">
<header class="topbar">
<div class="heading"><h1>تاریخچه ورود و فعالیت کاربران</h1><p>سوابق ثبت‌شده ورود، خروج و عملیات کاربران</p></div>
<a class="back" href="/admin/users">← بازگشت به مدیریت کاربران</a>
</header>
<section class="panel">
<div class="panel-head"><strong>آخرین رویدادها</strong><span class="count">` + fmt.Sprintf("%d رویداد", len(entries)) + `</span></div>
<div class="table-wrap">
<table>
<thead><tr><th>کاربر</th><th>عملیات</th><th>تاریخ و ساعت شمسی</th><th>آدرس IP</th></tr></thead>
<tbody>`))
	if len(entries) == 0 {
		w.Write([]byte(`<tr><td colspan="4" class="empty">هنوز رویدادی ثبت نشده است.</td></tr>`))
	}
	for _, entry := range entries {
		eventTime := formatAuditJalaliTime(entry.eventTime)
		row := "<tr><td class=\"username\">" + html.EscapeString(entry.username) +
			"</td><td><span class=\"action\">" + html.EscapeString(entry.action) +
			"</span></td><td><span class=\"datetime\">" + html.EscapeString(eventTime) +
			"</span></td><td><span class=\"ip\">" + html.EscapeString(entry.ip) + "</span></td></tr>"
		w.Write([]byte(row))
	}
	w.Write([]byte(`</tbody></table></div><div class="footer">حداکثر ۳۰۰ رویداد اخیر نمایش داده می‌شود.</div></section></div></body></html>`))
}

func formatAuditJalaliTime(value string) string {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(value), time.Local)
	if err != nil {
		return value
	}
	year, month, day := jalali.GregorianToJalali(t.Year(), int(t.Month()), t.Day())
	return fmt.Sprintf("%04d/%02d/%02d - %02d:%02d", year, month, day, t.Hour(), t.Minute())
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
