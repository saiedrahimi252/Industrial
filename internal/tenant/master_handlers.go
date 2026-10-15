package tenant

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/web"
)

func (h HTTPHandler) MasterEnterCompany(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", 302)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("company_id"), 10, 64)
	c, err := h.Repo.GetCompany(r.Context(), id)
	if err != nil || !h.Repo.Allowed(c, time.Now()) {
		http.Error(w, "company unavailable", 400)
		return
	}
	companyDB, err := h.Repo.ConfiguredCompanyDB(r.Context(), c.DBName)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	defer companyDB.Close()
	var uid int64
	var username, fullName, role string
	var active int
	err = companyDB.QueryRowContext(r.Context(), "SELECT TOP 1 id,username,ISNULL(full_name,''),role,is_active FROM users WHERE role='admin' AND is_active=1 ORDER BY id").Scan(&uid, &username, &fullName, &role, &active)
	if err != nil {
		http.Error(w, "active company admin not found", 400)
		return
	}
	csrf, _ := auth.NewCSRFToken()
	masterUserID := s.UserID
	masterUsername := s.Username
	masterFullName := s.FullName
	s.MasterUserID = masterUserID
	s.MasterUsername = masterUsername
	s.MasterFullName = masterFullName
	s.CompanyID = c.ID
	s.CompanyDB = c.DBName
	s.CompanyName = c.Name
	s.UserID = uid
	s.Username = username
	s.FullName = fullName
	s.Role = role
	s.CSRFToken = csrf
	s.AppSection = "repair"
	s.MasterImpersonation = true
	// Master impersonation is explicitly read-only and must remain identifiable in session state.
	s.Permissions = nil
	s.PermissionModes = map[string]string{}
	s.ExpiresAt = time.Now().Add(auth.SessionMaxAge)
	_ = h.Repo.RecordMasterAccess(r.Context(), masterUserID, c.ID, c.Name, r.RemoteAddr)
	if err := h.Sessions.Set(w, s); err != nil {
		http.Error(w, "session error", 500)
		return
	}
	http.Redirect(w, r, "/", 302)
}

func (h HTTPHandler) MasterReturn(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || !s.MasterImpersonation || s.MasterUserID <= 0 {
		http.Redirect(w, r, "/select-company", 302)
		return
	}
	csrf, _ := auth.NewCSRFToken()
	if err := h.Sessions.Set(w, auth.Session{UserID: s.MasterUserID, Username: s.MasterUsername, FullName: s.MasterFullName, Role: "master", CSRFToken: csrf, MasterImpersonation: false, MasterUserID: 0, MasterUsername: "", MasterFullName: ""}); err != nil {
		http.Error(w, "session error", 500)
		return
	}
	http.Redirect(w, r, "/master/companies", 302)
}

func (h HTTPHandler) MasterCompanyUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", http.StatusSeeOther)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("company_id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "شناسه شرکت نامعتبر است.", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	plan := strings.TrimSpace(r.FormValue("plan_code"))
	active := r.FormValue("is_active") == "1"
	expiry := strings.TrimSpace(r.FormValue("expires_at"))
	var ep *string
	if expiry != "" {
		ep = &expiry
	}
	if err := h.Repo.UpdateCompany(r.Context(), id, name, plan, active, ep); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/master/companies", http.StatusSeeOther)
}

type MasterUserRow struct {
	CompanyID   int64
	CompanyName string
	DBName      string
	UserID      int64
	Username    string
	FullName    string
	Role        string
	IsActive    bool
	Status      string
}

func (h HTTPHandler) MasterUsers(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", http.StatusSeeOther)
		return
	}
	companies, err := h.Repo.ListCompanies(r.Context())
	if err != nil {
		http.Error(w, "unable to load companies", http.StatusInternalServerError)
		return
	}
	companyFilter, _ := strconv.ParseInt(r.FormValue("company_id"), 10, 64)
	query := strings.ToLower(strings.TrimSpace(r.FormValue("q")))
	if r.Method == http.MethodPost {
		companyID, err := strconv.ParseInt(r.FormValue("company_id"), 10, 64)
		if err != nil || companyID <= 0 {
			http.Error(w, "شناسه شرکت نامعتبر است.", http.StatusBadRequest)
			return
		}
		userID, err := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		if err != nil || userID <= 0 {
			http.Error(w, "شناسه کاربر نامعتبر است.", http.StatusBadRequest)
			return
		}
		var selected *Company
		for i := range companies {
			if companies[i].ID == companyID {
				selected = &companies[i]
				break
			}
		}
		if selected == nil {
			http.Error(w, "شرکت پیدا نشد.", http.StatusNotFound)
			return
		}
		db, err := h.Repo.ConfiguredCompanyDB(r.Context(), selected.DBName)
		if err != nil {
			http.Error(w, "اتصال به دیتابیس شرکت برقرار نشد.", http.StatusServiceUnavailable)
			return
		}
		if err := (auth.Repository{DB: db}).EnsureSchema(r.Context()); err != nil {
			http.Error(w, "آماده‌سازی امنیت کاربران ناموفق بود.", http.StatusInternalServerError)
			return
		}
		switch r.FormValue("action") {
		case "toggle":
			var active bool
			var role string
			if err := db.QueryRowContext(r.Context(), "SELECT ISNULL(is_active,1),role FROM users WHERE id=@p1", userID).Scan(&active, &role); err != nil {
				http.Error(w, "کاربر پیدا نشد.", http.StatusNotFound)
				return
			}
			if active && role == "admin" {
				var otherAdmins int
				if err := db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE role='admin' AND ISNULL(is_active,1)=1 AND id<>@p1", userID).Scan(&otherAdmins); err != nil {
					http.Error(w, "بررسی مدیران شرکت ناموفق بود.", http.StatusInternalServerError)
					return
				}
				if otherAdmins == 0 {
					http.Error(w, "نمی‌توان تنها مدیر فعال شرکت را غیرفعال کرد.", http.StatusBadRequest)
					return
				}
			}
			if _, err := db.ExecContext(r.Context(), "UPDATE users SET is_active=@p1,session_version=ISNULL(session_version,0)+1 WHERE id=@p2", !active, userID); err != nil {
				http.Error(w, "تغییر وضعیت کاربر ناموفق بود.", http.StatusInternalServerError)
				return
			}
		case "reset":
			password := r.FormValue("password")
			if len(password) < 8 {
				http.Error(w, "رمز جدید باید حداقل ۸ کاراکتر باشد.", http.StatusBadRequest)
				return
			}
			hash, err := auth.HashPassword(password)
			if err != nil {
				http.Error(w, "ساخت هش رمز ناموفق بود.", http.StatusInternalServerError)
				return
			}
			result, err := db.ExecContext(r.Context(), "UPDATE users SET password_hash=@p1,session_version=ISNULL(session_version,0)+1 WHERE id=@p2", hash, userID)
			if err != nil {
				http.Error(w, "بازنشانی رمز ناموفق بود.", http.StatusInternalServerError)
				return
			}
			affected, err := result.RowsAffected()
			if err != nil || affected == 0 {
				http.Error(w, "کاربر پیدا نشد.", http.StatusNotFound)
				return
			}
		default:
			http.Error(w, "عملیات نامعتبر است.", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "/master/users?company_id="+strconv.FormatInt(companyID, 10), http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rows := make([]MasterUserRow, 0)
	companyErrors := 0
	for _, company := range companies {
		if companyFilter > 0 && company.ID != companyFilter {
			continue
		}
		db, dbErr := h.Repo.ConfiguredCompanyDB(r.Context(), company.DBName)
		if dbErr != nil {
			companyErrors++
			rows = append(rows, MasterUserRow{CompanyID: company.ID, CompanyName: company.Name, DBName: company.DBName, Status: "اتصال دیتابیس ناموفق"})
			continue
		}
		users, queryErr := db.QueryContext(r.Context(), "SELECT id,username,ISNULL(full_name,''),ISNULL(role,'user'),ISNULL(is_active,1) FROM users ORDER BY id")
		if queryErr != nil {
			companyErrors++
			rows = append(rows, MasterUserRow{CompanyID: company.ID, CompanyName: company.Name, DBName: company.DBName, Status: "خواندن کاربران ناموفق"})
			continue
		}
		for users.Next() {
			var row MasterUserRow
			var active bool
			row.CompanyID, row.CompanyName, row.DBName = company.ID, company.Name, company.DBName
			if scanErr := users.Scan(&row.UserID, &row.Username, &row.FullName, &row.Role, &active); scanErr != nil {
				users.Close()
				http.Error(w, "خواندن اطلاعات کاربر ناموفق بود.", http.StatusInternalServerError)
				return
			}
			row.IsActive = active
			row.Status = "قابل استفاده"
			if query == "" || strings.Contains(strings.ToLower(row.Username), query) || strings.Contains(strings.ToLower(row.FullName), query) || strings.Contains(strings.ToLower(row.CompanyName), query) {
				rows = append(rows, row)
			}
		}
		if err := users.Err(); err != nil {
			users.Close()
			http.Error(w, "خواندن فهرست کاربران ناموفق بود.", http.StatusInternalServerError)
			return
		}
		users.Close()
	}
	web.Render(w, "master_users.html", map[string]any{
		"Rows": rows, "Companies": companies, "CompanyFilter": companyFilter, "Query": query,
		"CompanyErrors": companyErrors, "FullName": s.FullName, "Username": s.Username, "CSRF": s.CSRFToken,
	})
}
