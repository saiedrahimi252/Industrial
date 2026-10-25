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
	ID              int64
	UserID          int64
	FullName        string
	Username        string
	WorkDate        string
	DayType         string
	JalaliDate      string
	EntryTime       string
	ExitTime        string
	Notes           string
	BreakDuration   string
	MissionsData    string
	MissionsSummary string
	LeavesData      string
	LeavesSummary   string
	UpdatedAt       string
	Editable        bool
}

var attendanceTimePattern = regexp.MustCompile(`^(?:[01]\d|2[0-3]):[0-5]\d$`)

func clockMinutes(value string) int {
	t, err := time.Parse("15:04", value)
	if err != nil {
		return 0
	}
	return t.Hour()*60 + t.Minute()
}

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
			day_type NVARCHAR(20) NOT NULL CONSTRAINT DF_employee_attendance_day_type DEFAULT 'normal',
			break_minutes INT NOT NULL CONSTRAINT DF_employee_attendance_break_minutes DEFAULT 0,
			notes NVARCHAR(500) NULL,
			created_at DATETIME2 NOT NULL CONSTRAINT DF_employee_attendance_created DEFAULT SYSDATETIME(),
			updated_at DATETIME2 NOT NULL CONSTRAINT DF_employee_attendance_updated DEFAULT SYSDATETIME(),
			CONSTRAINT UQ_employee_attendance_user_date UNIQUE(user_id, work_date)
		)
	END
	IF COL_LENGTH('dbo.employee_attendance','day_type') IS NULL
		ALTER TABLE dbo.employee_attendance ADD day_type NVARCHAR(20) NOT NULL CONSTRAINT DF_employee_attendance_day_type DEFAULT 'normal';
	IF COL_LENGTH('dbo.employee_attendance','break_minutes') IS NULL
		ALTER TABLE dbo.employee_attendance ADD break_minutes INT NOT NULL CONSTRAINT DF_employee_attendance_break_minutes DEFAULT 0;
	IF OBJECT_ID('dbo.employee_leaves','U') IS NULL
	BEGIN
		CREATE TABLE dbo.employee_leaves (
			id BIGINT IDENTITY(1,1) PRIMARY KEY,
			user_id BIGINT NOT NULL,
			work_date DATE NOT NULL,
			start_time CHAR(5) NOT NULL,
			end_time CHAR(5) NOT NULL
		)
	END
	IF OBJECT_ID('dbo.employee_missions','U') IS NULL
	BEGIN
		CREATE TABLE dbo.employee_missions (
			id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
			user_id BIGINT NOT NULL,
			work_date DATE NOT NULL,
			start_time CHAR(5) NOT NULL,
			end_time CHAR(5) NOT NULL,
			created_at DATETIME2 NOT NULL CONSTRAINT DF_employee_missions_created DEFAULT SYSDATETIME()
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
			breakDuration := strings.TrimSpace(r.FormValue("break_duration"))
			notes := strings.TrimSpace(r.FormValue("notes"))
			dayType := strings.TrimSpace(r.FormValue("day_type"))
			if dayType != "normal" && dayType != "friday" && dayType != "holiday" {
				dayType = "normal"
			}
			missionStarts, missionEnds := r.Form["mission_start"], r.Form["mission_end"]
			leaveStarts, leaveEnds := r.Form["leave_start"], r.Form["leave_end"]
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
			breakMinutes := 0
			if breakDuration != "" {
				// Accept plain minutes (e.g. 30) as well as HH:MM for older entries.
				if attendanceTimePattern.MatchString(breakDuration) {
					breakMinutes = clockMinutes(breakDuration)
				} else {
					var minutes int
					if _, parseErr := fmt.Sscan(breakDuration, &minutes); parseErr != nil || minutes < 0 || minutes > 1439 || fmt.Sprintf("%d", minutes) != breakDuration {
						http.Error(w, "مدت استراحت نامعتبر است؛ تعداد دقیقه را وارد کنید (مثلاً 30)", http.StatusBadRequest)
						return
					}
					breakMinutes = minutes
				}
			}
			if len(missionStarts) != len(missionEnds) || len(missionStarts) > 20 {
				http.Error(w, "بازه‌های مأموریت نامعتبر است", http.StatusBadRequest)
				return
			}
			type missionInterval struct{ start, end string }
			missions := make([]missionInterval, 0, len(missionStarts))
			for i := range missionStarts {
				ms, me := strings.TrimSpace(missionStarts[i]), strings.TrimSpace(missionEnds[i])
				if ms == "" && me == "" {
					continue
				}
				if !attendanceTimePattern.MatchString(ms) || !attendanceTimePattern.MatchString(me) {
					http.Error(w, "ساعت شروع یا پایان مأموریت نامعتبر است", http.StatusBadRequest)
					return
				}
				if clockMinutes(me) <= clockMinutes(ms) {
					http.Error(w, "ساعت پایان مأموریت باید بعد از ساعت شروع باشد", http.StatusBadRequest)
					return
				}
				for _, old := range missions {
					if clockMinutes(ms) < clockMinutes(old.end) && clockMinutes(old.start) < clockMinutes(me) {
						http.Error(w, "بازه‌های مأموریت نباید هم‌پوشانی داشته باشند", http.StatusBadRequest)
						return
					}
				}
				missions = append(missions, missionInterval{ms, me})
			}
			if len(leaveStarts) != len(leaveEnds) || len(leaveStarts) > 20 {
				http.Error(w, "بازه‌های مرخصی نامعتبر است", http.StatusBadRequest)
				return
			}
			leaves := make([]missionInterval, 0, len(leaveStarts))
			for i := range leaveStarts {
				ls, le := strings.TrimSpace(leaveStarts[i]), strings.TrimSpace(leaveEnds[i])
				if ls == "" && le == "" {
					continue
				}
				if !attendanceTimePattern.MatchString(ls) || !attendanceTimePattern.MatchString(le) || clockMinutes(le) <= clockMinutes(ls) {
					http.Error(w, "ساعت شروع یا پایان مرخصی نامعتبر است", http.StatusBadRequest)
					return
				}
				for _, old := range leaves {
					if clockMinutes(ls) < clockMinutes(old.end) && clockMinutes(old.start) < clockMinutes(le) {
						http.Error(w, "بازه‌های مرخصی نباید هم‌پوشانی داشته باشند", http.StatusBadRequest)
						return
					}
				}
				leaves = append(leaves, missionInterval{ls, le})
			}
			if len(notes) > 500 {
				http.Error(w, "یادداشت بیش از حد طولانی است", http.StatusBadRequest)
				return
			}

			tx, txErr := db.BeginTx(r.Context(), nil)
			if txErr != nil {
				http.Error(w, "شروع ثبت اطلاعات ناموفق بود", http.StatusInternalServerError)
				return
			}
			_, err = tx.ExecContext(r.Context(), `MERGE dbo.employee_attendance AS target
				USING (SELECT @p1 AS user_id, CONVERT(date,@p2) AS work_date) AS source
				ON target.user_id=source.user_id AND target.work_date=source.work_date
				WHEN MATCHED THEN UPDATE SET entry_time=NULLIF(@p3,''), exit_time=NULLIF(@p4,''), break_minutes=@p5, notes=NULLIF(@p6,''), updated_at=SYSDATETIME()
				WHEN NOT MATCHED THEN INSERT(user_id,work_date,entry_time,exit_time,break_minutes,notes) VALUES(@p1,CONVERT(date,@p2),NULLIF(@p3,''),NULLIF(@p4,''),@p5,NULLIF(@p6,''));`, targetUserID, date, entry, exit, breakMinutes, notes)
			if err == nil {
				_, err = tx.ExecContext(r.Context(), "UPDATE dbo.employee_attendance SET day_type=@p1 WHERE user_id=@p2 AND work_date=CONVERT(date,@p3)", dayType, targetUserID, date)
			}
			if err == nil {
				_, err = tx.ExecContext(r.Context(), "DELETE FROM dbo.employee_missions WHERE user_id=@p1 AND work_date=CONVERT(date,@p2)", targetUserID, date)
			}
			for _, mission := range missions {
				if err != nil {
					break
				}
				_, err = tx.ExecContext(r.Context(), "INSERT INTO dbo.employee_missions(user_id,work_date,start_time,end_time) VALUES(@p1,CONVERT(date,@p2),@p3,@p4)", targetUserID, date, mission.start, mission.end)
			}
			if err == nil {
				_, err = tx.ExecContext(r.Context(), "DELETE FROM dbo.employee_leaves WHERE user_id=@p1 AND work_date=CONVERT(date,@p2)", targetUserID, date)
			}
			for _, leave := range leaves {
				if err != nil {
					break
				}
				_, err = tx.ExecContext(r.Context(), "INSERT INTO dbo.employee_leaves(user_id,work_date,start_time,end_time) VALUES(@p1,CONVERT(date,@p2),@p3,@p4)", targetUserID, date, leave.start, leave.end)
			}
			if err == nil {
				err = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
			if err != nil {
				_ = tx.Rollback()
				http.Error(w, "ثبت ورود و خروج یا مأموریت ناموفق بود", http.StatusInternalServerError)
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

	filterUserID := int64(0)
	filterFrom, filterTo := strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to"))
	if admin {
		if raw := strings.TrimSpace(r.URL.Query().Get("user_id")); raw != "" && raw != "0" {
			if _, parseErr := fmt.Sscan(raw, &filterUserID); parseErr != nil || filterUserID < 1 {
				http.Error(w, "شناسه پرسنل نامعتبر است", http.StatusBadRequest)
				return
			}
		}
	}
	fromDate, toDate := "", ""
	if filterFrom != "" {
		parsed, ok := jalali.ParseJalaliDate(filterFrom)
		if !ok {
			http.Error(w, "تاریخ شروع جستجو نامعتبر است", http.StatusBadRequest)
			return
		}
		fromDate = parsed.Format("2006-01-02")
	}
	if filterTo != "" {
		parsed, ok := jalali.ParseJalaliDate(filterTo)
		if !ok {
			http.Error(w, "تاریخ پایان جستجو نامعتبر است", http.StatusBadRequest)
			return
		}
		toDate = parsed.Format("2006-01-02")
	}
	if fromDate != "" && toDate != "" && fromDate > toDate {
		http.Error(w, "تاریخ شروع نباید بعد از تاریخ پایان باشد", http.StatusBadRequest)
		return
	}

	query := `SELECT a.id,a.user_id,ISNULL(u.full_name,''),u.username,
		CONVERT(varchar(10),a.work_date,23),ISNULL(a.entry_time,''),ISNULL(a.exit_time,''),ISNULL(a.day_type,'normal'),ISNULL(a.break_minutes,0),ISNULL(a.notes,''),
		CONVERT(varchar(19),a.updated_at,120)
		FROM dbo.employee_attendance a INNER JOIN dbo.users u ON u.id=a.user_id WHERE 1=1`
	args := []any{}
	if !admin {
		args = append(args, s.UserID)
		query += fmt.Sprintf(" AND a.user_id=@p%d", len(args))
	} else if filterUserID > 0 {
		args = append(args, filterUserID)
		query += fmt.Sprintf(" AND a.user_id=@p%d", len(args))
	}
	if fromDate != "" {
		args = append(args, fromDate)
		query += fmt.Sprintf(" AND a.work_date>=CONVERT(date,@p%d)", len(args))
	}
	if toDate != "" {
		args = append(args, toDate)
		query += fmt.Sprintf(" AND a.work_date<=CONVERT(date,@p%d)", len(args))
	}
	query += " ORDER BY a.work_date DESC,a.user_id ASC,a.id DESC"
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "خطا در خواندن سوابق ورود و خروج", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	entries := []AttendanceRow{}
	for rows.Next() {
		var a AttendanceRow
		var breakMinutes int
		if err := rows.Scan(&a.ID, &a.UserID, &a.FullName, &a.Username, &a.WorkDate, &a.EntryTime, &a.ExitTime, &a.DayType, &breakMinutes, &a.Notes, &a.UpdatedAt); err != nil {
			http.Error(w, "خطا در خواندن سوابق ورود و خروج", http.StatusInternalServerError)
			return
		}
		a.BreakDuration = fmt.Sprintf("%02d:%02d", breakMinutes/60, breakMinutes%60)
		if updated, parseErr := time.Parse("2006-01-02 15:04:05", a.UpdatedAt); parseErr == nil {
			y, m, d := jalali.GregorianToJalali(updated.Year(), int(updated.Month()), updated.Day())
			a.UpdatedAt = jalali.Format(y, m, d) + " " + updated.Format("15:04")
		}
		missionRows, missionErr := db.QueryContext(r.Context(), "SELECT start_time,end_time FROM dbo.employee_missions WHERE user_id=@p1 AND work_date=CONVERT(date,@p2) ORDER BY start_time", a.UserID, a.WorkDate)
		if missionErr != nil {
			http.Error(w, "خطا در خواندن مأموریت‌ها", http.StatusInternalServerError)
			return
		}
		var missionParts []string
		for missionRows.Next() {
			var ms, me string
			if missionRows.Scan(&ms, &me) == nil {
				missionParts = append(missionParts, ms+"-"+me)
			}
		}
		missionRows.Close()
		a.MissionsData = strings.Join(missionParts, ";")
		a.MissionsSummary = strings.Join(missionParts, "، ")
		leaveRows, leaveErr := db.QueryContext(r.Context(), "SELECT start_time,end_time FROM dbo.employee_leaves WHERE user_id=@p1 AND work_date=CONVERT(date,@p2) ORDER BY start_time", a.UserID, a.WorkDate)
		if leaveErr != nil {
			http.Error(w, "خطا در خواندن مرخصی‌ها", http.StatusInternalServerError)
			return
		}
		var leaveParts []string
		for leaveRows.Next() {
			var ls, le string
			if leaveRows.Scan(&ls, &le) == nil {
				leaveParts = append(leaveParts, ls+"-"+le)
			}
		}
		leaveRows.Close()
		a.LeavesData = strings.Join(leaveParts, ";")
		a.LeavesSummary = strings.Join(leaveParts, "، ")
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

	currentUserName := strings.TrimSpace(s.FullName)
	if currentUserName == "" {
		currentUserName = s.Username
	}
	web.Render(w, "attendance.html", map[string]any{
		"CompanyName":     s.CompanyName,
		"FullName":        s.FullName,
		"CurrentUserName": currentUserName,
		"CSRFToken":       s.CSRFToken,
		"Today":           jalali.TodayString(),
		"NowTime":         now.Format("15:04"),
		"Admin":           admin,
		"Entries":         entries,
		"Users":           users,
		"FilterUserID": func() string {
			if filterUserID == 0 {
				return ""
			}
			return fmt.Sprintf("%d", filterUserID)
		}(),
		"FilterFrom": filterFrom,
		"FilterTo":   filterTo,
	})
}
