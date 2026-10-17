package tenant

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/version"
	"github.com/saiedrahimi252/industrial/internal/web"

	"github.com/saiedrahimi252/industrial/internal/auth"
)

type HTTPHandler struct {
	Repo     Repository
	Sessions *auth.SessionManager
}

func (h HTTPHandler) ensureCSRF(w http.ResponseWriter, r *http.Request) string {
	if s, err := h.Sessions.Get(r); err == nil && s.CSRFToken != "" {
		return s.CSRFToken
	}
	token, err := auth.NewCSRFToken()
	if err != nil {
		return ""
	}
	_ = h.Sessions.Set(w, auth.Session{CSRFToken: token})
	return token
}

func (h HTTPHandler) SelectCompany(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		id, _ := strconv.ParseInt(r.FormValue("company_id"), 10, 64)
		c, err := h.Repo.GetCompany(r.Context(), id)
		if err != nil || !h.Repo.Allowed(c, time.Now()) {
			http.Error(w, "invalid or inactive company", 400)
			return
		}
		csrf, err := auth.NewCSRFToken()
		if err != nil {
			http.Error(w, "session error", 500)
			return
		}
		if err := h.Sessions.Set(w, auth.Session{CompanyID: c.ID, CompanyDB: c.DBName, CompanyName: c.Name, CSRFToken: csrf}); err != nil {
			http.Error(w, "session error", 500)
			return
		}
		http.Redirect(w, r, "/login", 302)
		return
	}
	companies, err := h.Repo.ListCompanies(r.Context())
	if err != nil {
		http.Error(w, "unable to load companies", 500)
		return
	}
	csrf := h.ensureCSRF(w, r)
	web.Render(w, "select_company.html", map[string]any{"Companies": companies, "CSRF": csrf, "Version": version.Current})
}

func (h HTTPHandler) MasterSetup(w http.ResponseWriter, r *http.Request) {
	exists, err := h.Repo.MasterUsersExist(r.Context())
	if err != nil {
		http.Error(w, "master database unavailable", 500)
		return
	}
	if exists {
		http.Redirect(w, r, "/master/login", 302)
		return
	}
	if r.Method == http.MethodPost {
		u, p, p2 := strings.TrimSpace(r.FormValue("username")), r.FormValue("password"), r.FormValue("password2")
		if u == "" || p == "" || p != p2 || len(p) < 8 {
			http.Error(w, "invalid master setup data", 400)
			return
		}
		if err := h.Repo.CreateMasterUser(r.Context(), u, p, strings.TrimSpace(r.FormValue("full_name"))); err != nil {
			http.Error(w, "unable to create master user", 500)
			return
		}
		http.Redirect(w, r, "/master/login", 302)
		return
	}
	csrf := h.ensureCSRF(w, r)
	web.Render(w, "master_setup.html", map[string]any{"CSRF": csrf})
}

func (h HTTPHandler) MasterLogin(w http.ResponseWriter, r *http.Request) {
	exists, err := h.Repo.MasterUsersExist(r.Context())
	if err != nil {
		http.Error(w, "master database unavailable", 500)
		return
	}
	if !exists {
		http.Redirect(w, r, "/master/setup", 302)
		return
	}
	if r.Method == http.MethodPost {
		id, fullName, username, ok, err := h.Repo.VerifyMasterUser(r.Context(), strings.TrimSpace(r.FormValue("username")), r.FormValue("password"))
		if err != nil {
			http.Error(w, "master authentication failed", 500)
			return
		}
		if !ok {
			http.Error(w, "invalid master credentials", 401)
			return
		}
		csrf, err := auth.NewCSRFToken()
		if err != nil {
			http.Error(w, "session error", 500)
			return
		}
		if err := h.Sessions.Set(w, auth.Session{UserID: id, Username: username, FullName: fullName, Role: "master", CSRFToken: csrf}); err != nil {
			http.Error(w, "session error", 500)
			return
		}
		http.Redirect(w, r, "/master/dashboard", 302)
		return
	}
	// Ensure a CSRF token and its session cookie exist before rendering the login form.
	// Otherwise a first-time visit to /master/login renders an empty token and POST fails.
	csrf := h.ensureCSRF(w, r)
	web.Render(w, "master_login.html", map[string]any{"CSRF": csrf})
}

func (h HTTPHandler) MasterLogout(w http.ResponseWriter, r *http.Request) {
	h.Sessions.Clear(w)
	http.Redirect(w, r, "/select-company", 302)
}

func (h HTTPHandler) MasterCompanies(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", 302)
		return
	}
	if r.Method == http.MethodPost {
		if err := h.Repo.CreateCompany(r.Context(), r.FormValue("name"), r.FormValue("admin_username"), r.FormValue("admin_password"), r.FormValue("admin_full_name"), r.FormValue("plan_code")); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		http.Redirect(w, r, "/master/companies", 302)
		return
	}
	companies, err := h.Repo.ListCompanies(r.Context())
	if err != nil {
		http.Error(w, "unable to load companies", 500)
		return
	}
	csrf := s.CSRFToken
	web.Render(w, "master_companies.html", map[string]any{"Companies": companies, "Plans": Plans, "CSRF": csrf, "FullName": s.FullName, "Username": s.Username})
}

// MasterDashboard displays cross-company operational health to authenticated master administrators.
func (h HTTPHandler) MasterDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", http.StatusSeeOther)
		return
	}
	companies, err := h.Repo.ListCompanies(r.Context())
	if err != nil {
		http.Error(w, "unable to load master dashboard", http.StatusInternalServerError)
		return
	}
	type companyHealth struct {
		Name         string
		DBName       string
		Active       bool
		DBStatus     string
		UserCount    string
		BackupStatus string
		BackupAt     string
		BackupSize   string
		BackupType   string
	}
	rows := make([]companyHealth, 0, len(companies))
	activeCount, totalUsers, checkedDBs, healthyDBs, userCountErrors := 0, 0, 0, 0, 0
	backupAvailable, backupMissing, backupUnknown := 0, 0, 0
	for _, company := range companies {
		row := companyHealth{
			Name: company.Name, DBName: company.DBName, Active: company.IsActive,
			DBStatus: "بررسی ناموفق", UserCount: "نامشخص",
			BackupStatus: "نامشخص", BackupAt: "-", BackupSize: "-", BackupType: "-",
		}
		if company.IsActive {
			activeCount++
		}
		db, dbErr := h.Repo.ConfiguredCompanyDB(r.Context(), company.DBName)
		if dbErr == nil {
			checkedDBs++
			if pingErr := db.PingContext(r.Context()); pingErr == nil {
				healthyDBs++
				row.DBStatus = "متصل"
				var backupAt sql.NullTime
				var backupSize sql.NullInt64
				var backupType sql.NullString
				backupErr := db.QueryRowContext(r.Context(), `SELECT TOP 1 backup_finish_date, backup_size, type
					FROM msdb.dbo.backupset WHERE database_name = DB_NAME()
					ORDER BY backup_finish_date DESC`).Scan(&backupAt, &backupSize, &backupType)
				switch {
				case backupErr == sql.ErrNoRows:
					row.BackupStatus = "بکاپ ثبت نشده"
					backupMissing++
				case backupErr != nil:
					row.BackupStatus = "اطلاعات در دسترس نیست"
					backupUnknown++
				case !backupAt.Valid:
					row.BackupStatus = "اطلاعات ناقص"
					backupUnknown++
				default:
					row.BackupStatus = "موجود"
					row.BackupAt = backupAt.Time.Format("2006-01-02 15:04")
					if backupSize.Valid && backupSize.Int64 >= 0 {
						row.BackupSize = fmt.Sprintf("%.1f MB", float64(backupSize.Int64)/1024/1024)
					}
					switch backupType.String {
					case "D":
						row.BackupType = "کامل"
					case "I":
						row.BackupType = "تفاضلی"
					case "L":
						row.BackupType = "لاگ"
					default:
						row.BackupType = backupType.String
					}
					backupAvailable++
				}
			} else {
				row.DBStatus = "قطع"
				row.BackupStatus = "بررسی نشد"
				backupUnknown++
			}
		} else {
			row.DBStatus = "قطع"
			row.BackupStatus = "بررسی نشد"
			backupUnknown++
		}
		_, count, _, countErr := h.Repo.CompanyLimit(r.Context(), company.ID, "users")
		if countErr == nil {
			row.UserCount = strconv.Itoa(count)
			totalUsers += count
		} else {
			userCountErrors++
		}
		rows = append(rows, row)
	}
	web.Render(w, "master_dashboard.html", map[string]any{
		"FullName": s.FullName, "Username": s.Username, "Companies": rows,
		"CompanyCount": len(companies), "ActiveCount": activeCount, "TotalUsers": totalUsers,
		"CheckedDBs": checkedDBs, "HealthyDBs": healthyDBs, "UserCountErrors": userCountErrors,
		"BackupAvailable": backupAvailable, "BackupMissing": backupMissing, "BackupUnknown": backupUnknown,
	})
}
