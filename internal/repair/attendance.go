package repair

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type AttendanceHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type AttendanceRow struct {
	ID         int64
	UserID     int64
	FullName   string
	Username   string
	WorkDate   string
	JalaliDate string
	EntryTime  string
	ExitTime   string
	Notes      string
	UpdatedAt  string
	Editable   bool
}

var attendanceTimePattern = regexp.MustCompile(`^(?:[01]\d|2[0-3]):[0-5]\d$`)

func attendanceNow() time.Time {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return time.Now()
	}
	return time.Now().In(loc)
}

func (h AttendanceHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	admin := s.Role == "admin"
	allowed := admin
	for _, p := range s.Permissions {
		if p == "attendance.register" {
			allowed = true
			break
		}
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}

	// Create this additive table automatically in each tenant database.
	_, err = db.ExecContext(r.Context(), `IF OBJECT_ID('dbo.employee_attendance','U') IS NULL
	BEGIN
		CREATE TABLE dbo.employee_attendance (
			id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
			user_id BIGINT NOT NULL,
			work_date DATE NOT NULL,
			entry_time CHAR(5) NULL,
			exit_time CHAR(5) NULL,
			notes NVARCHAR(500) NULL,
			created_at DATETIME2 NOT NULL CONSTRAINT DF_employee_attendance_created DEFAULT SYSDATETIME(),
			updated_at DATETIME2 NOT NULL CONSTRAINT DF_employee_attendance_updated DEFAULT SYSDATETIME(),
			CONSTRAINT UQ_employee_attendance_user_date UNIQUE(user_id, work_date)
		)
	END`)
	if err != nil {
		http.Error(w, "attendance table initialization failed", http.StatusInternalServerError)
		return
	}

	now := attendanceNow()
	today := now.Format("2006-01-02")
	canEditDate := func(date string) bool {
		if admin {
			return true
		}
		if date == today {
			return true
		}
		yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
		return date == yesterday && now.Hour() < 8
	}

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "درخواست نامعتبر است", http.StatusBadRequest)
			return
		}
		if !auth.ValidCSRFToken(s.CSRFToken, r.FormValue("csrf_token")) {
			http.Error(w, "درخواست امنیتی معتبر نیست؛ صفحه را تازه‌سازی کنید", http.StatusForbidden)
			return
		}
		if !admin && r.FormValue("action") == "delete" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		switch r.FormValue("action") {
		case "save":
			dateInput := strings.TrimSpace(r.FormValue("work_date"))
			date := ""
			entry := strings.TrimSpace(r.FormValue("entry_time"))
			exit := strings.TrimSpace(r.FormValue("exit_time"))
			notes := strings.TrimSpace(r.FormValue("notes"))
			targetUserID := s.UserID

			if admin && r.FormValue("user_id") != "" {
				if _, err := fmt.Sscan(r.FormValue("user_id"), &targetUserID); err != nil || targetUserID < 1 {
					http.Error(w, "invalid user id", http.StatusBadRequest)
					return
				}
			}

			parsed, ok := jalali.ParseJalaliDate(dateInput)
			if !ok {
				http.Error(w, "تاریخ شمسی نامعتبر است؛ نمونه: 14050727", http.StatusBadRequest)
				return
			}
			date = parsed.Format("2006-01-02")
			if !admin && !canEditDate(date) {
				http.Error(w, "ویرایش این تاریخ مجاز نیست", http.StatusForbidden)
				return
			}
			if entry != "" && !attendanceTimePattern.MatchString(entry) {
				http.Error(w, "ساعت ورود نامعتبر است", http.StatusBadRequest)
				return
			}
			if exit != "" && !attendanceTimePattern.MatchString(exit) {
				http.Error(w, "ساعت خروج نامعتبر است", http.StatusBadRequest)
				return
			}
			if len(notes) > 500 {
				http.Error(w, "یادداشت بیش از حد طولانی است", http.StatusBadRequest)
				return
			}

			_, err = db.ExecContext(r.Context(), `MERGE dbo.employee_attendance AS target
				USING (SELECT @p1 AS user_id, CONVERT(date,@p2) AS work_date) AS source
				ON target.user_id=source.user_id AND target.work_date=source.work_date
				WHEN MATCHED THEN UPDATE SET entry_time=NULLIF(@p3,''), exit_time=NULLIF(@p4,''), notes=NULLIF(@p5,''), updated_at=SYSDATETIME()
				WHEN NOT MATCHED THEN INSERT(user_id,work_date,entry_time,exit_time,notes) VALUES(@p1,CONVERT(date,@p2),NULLIF(@p3,''),NULLIF(@p4,''),NULLIF(@p5,''));`, targetUserID, date, entry, exit, notes)
			if err != nil {
				http.Error(w, "ثبت ورود و خروج ناموفق بود", http.StatusInternalServerError)
				return
			}

		case "delete":
			if !admin {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			var id int64
			if _, err := fmt.Sscan(r.FormValue("id"), &id); err != nil || id < 1 {
				http.Error(w, "invalid record id", http.StatusBadRequest)
				return
			}
			if _, err := db.ExecContext(r.Context(), "DELETE FROM dbo.employee_attendance WHERE id=@p1", id); err != nil {
				http.Error(w, "حذف سابقه ناموفق بود", http.StatusInternalServerError)
				return
			}

		default:
			http.Error(w, "invalid action", http.StatusBadRequest)
			return
		}

		http.Redirect(w, r, "/attendance", http.StatusSeeOther)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows, err := db.QueryContext(r.Context(), `SELECT TOP 200 a.id,a.user_id,ISNULL(u.full_name,''),u.username,
		CONVERT(varchar(10),a.work_date,23),ISNULL(a.entry_time,''),ISNULL(a.exit_time,''),ISNULL(a.notes,''),
		CONVERT(varchar(19),a.updated_at,120)
		FROM dbo.employee_attendance a INNER JOIN dbo.users u ON u.id=a.user_id
		WHERE (@p1=1 OR a.user_id=@p2) ORDER BY a.work_date DESC,a.id DESC`, admin, s.UserID)
	if err != nil {
		http.Error(w, "خطا در خواندن سوابق ورود و خروج", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	entries := []AttendanceRow{}
	for rows.Next() {
		var a AttendanceRow
		if err := rows.Scan(&a.ID, &a.UserID, &a.FullName, &a.Username, &a.WorkDate, &a.EntryTime, &a.ExitTime, &a.Notes, &a.UpdatedAt); err != nil {
			http.Error(w, "خطا در خواندن سوابق ورود و خروج", http.StatusInternalServerError)
			return
		}
		a.Editable = canEditDate(a.WorkDate)
		if parsed, err := time.Parse("2006-01-02", a.WorkDate); err == nil {
			y, m, d := jalali.GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
			a.JalaliDate = jalali.Format(y, m, d)
		}
		entries = append(entries, a)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خطا در خواندن سوابق ورود و خروج", http.StatusInternalServerError)
		return
	}

	users := []struct {
		ID   int64
		Name string
	}{}
	if admin {
		userRows, err := db.QueryContext(r.Context(), "SELECT id, COALESCE(NULLIF(full_name,''),username) FROM dbo.users WHERE ISNULL(is_active,1)=1 ORDER BY full_name,username")
		if err != nil {
			http.Error(w, "خطا در خواندن کاربران", http.StatusInternalServerError)
			return
		}
		defer userRows.Close()

		for userRows.Next() {
			var u struct {
				ID   int64
				Name string
			}
			if err := userRows.Scan(&u.ID, &u.Name); err != nil {
				http.Error(w, "خطا در خواندن کاربران", http.StatusInternalServerError)
				return
			}
			users = append(users, u)
		}
		if err := userRows.Err(); err != nil {
			http.Error(w, "خطا در خواندن کاربران", http.StatusInternalServerError)
			return
		}
	}

	web.Render(w, "attendance.html", map[string]any{
		"CompanyName": s.CompanyName,
		"FullName":    s.FullName,
		"CSRFToken":   s.CSRFToken,
		"Today":       jalali.TodayString(),
		"NowTime":     now.Format("15:04"),
		"Admin":       admin,
		"Entries":     entries,
		"Users":       users,
	})
}
