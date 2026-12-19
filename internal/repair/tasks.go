package repair

import (
	"database/sql"
	"encoding/json"
	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type TaskHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}
type taskAssignee struct {
	Name              string
	DurationMinutes   int
	DurationHours     int
	DurationRemainder int
	DurationValid     bool
}
type taskDurationParts struct {
	Hours   int
	Minutes int
}
type taskItem struct {
	ID                                                                       int64
	Title, Type, Device, Location, Assignee, Date, Status, Start, End, Notes string
	Assignees                                                                []taskAssignee
	AssigneeSummary                                                          string
	TotalDurationMinutes                                                     int
	TotalDurationHours                                                       int
	TotalDurationRemainder                                                   int
	Duration                                                                 sql.NullInt64
	DurationHours                                                            float64
}

var taskTypeNames = map[string]string{"daily": "کار روزانه", "maintenance": "نگهداری", "cleaning": "نظافت", "inspection": "بازدید", "service": "سرویس", "other": "سایر"}

func (h TaskHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, e := h.Sessions.Get(r)
	if e != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", 303)
		return
	}
	if s.Role != "admin" && !containsPermission(s.Permissions, "repair.tasks") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
		return
	}
	db, e := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if e != nil {
		http.Error(w, "اتصال به پایگاه داده برقرار نشد.", 500)
		return
	}
	_, e = db.ExecContext(r.Context(), `IF OBJECT_ID('dbo.maintenance_tasks','U') IS NULL CREATE TABLE dbo.maintenance_tasks(id INT IDENTITY PRIMARY KEY,title NVARCHAR(500) NOT NULL,task_type NVARCHAR(50) NOT NULL,device_code NVARCHAR(100),location NVARCHAR(255),assignee_name NVARCHAR(255) NOT NULL,task_date NVARCHAR(20) NOT NULL,status NVARCHAR(20) NOT NULL DEFAULT 'pending',start_time NVARCHAR(10),end_time NVARCHAR(10),duration_minutes INT,notes NVARCHAR(MAX),created_by_user_id INT NOT NULL,created_at DATETIME2 DEFAULT SYSUTCDATETIME(),completed_at DATETIME2)`)
	if e != nil {
		http.Error(w, "آماده‌سازی جدول کارها ناموفق بود.", 500)
		return
	}
	// Upgrade older installations where maintenance_tasks already exists but lacks newer columns.
	migrations := []string{
		`IF COL_LENGTH('dbo.maintenance_tasks','task_type') IS NULL ALTER TABLE dbo.maintenance_tasks ADD task_type NVARCHAR(50) NOT NULL CONSTRAINT DF_maintenance_tasks_task_type DEFAULT 'other' WITH VALUES`,
		`IF COL_LENGTH('dbo.maintenance_tasks','device_code') IS NULL ALTER TABLE dbo.maintenance_tasks ADD device_code NVARCHAR(100) NULL`,
		`IF COL_LENGTH('dbo.maintenance_tasks','location') IS NULL ALTER TABLE dbo.maintenance_tasks ADD location NVARCHAR(255) NULL`,
		`IF COL_LENGTH('dbo.maintenance_tasks','assignee_name') IS NULL ALTER TABLE dbo.maintenance_tasks ADD assignee_name NVARCHAR(255) NOT NULL CONSTRAINT DF_maintenance_tasks_assignee_name DEFAULT '' WITH VALUES`,
		`IF COL_LENGTH('dbo.maintenance_tasks','task_date') IS NULL ALTER TABLE dbo.maintenance_tasks ADD task_date NVARCHAR(20) NOT NULL CONSTRAINT DF_maintenance_tasks_task_date DEFAULT '' WITH VALUES`,
		`IF COL_LENGTH('dbo.maintenance_tasks','status') IS NULL ALTER TABLE dbo.maintenance_tasks ADD status NVARCHAR(20) NOT NULL CONSTRAINT DF_maintenance_tasks_status DEFAULT 'pending' WITH VALUES`,
		`IF COL_LENGTH('dbo.maintenance_tasks','start_time') IS NULL ALTER TABLE dbo.maintenance_tasks ADD start_time NVARCHAR(10) NULL`,
		`IF COL_LENGTH('dbo.maintenance_tasks','end_time') IS NULL ALTER TABLE dbo.maintenance_tasks ADD end_time NVARCHAR(10) NULL`,
		`IF COL_LENGTH('dbo.maintenance_tasks','duration_minutes') IS NULL ALTER TABLE dbo.maintenance_tasks ADD duration_minutes INT NULL`,
		`IF COL_LENGTH('dbo.maintenance_tasks','notes') IS NULL ALTER TABLE dbo.maintenance_tasks ADD notes NVARCHAR(MAX) NULL`,
		`IF COL_LENGTH('dbo.maintenance_tasks','created_by_user_id') IS NULL ALTER TABLE dbo.maintenance_tasks ADD created_by_user_id INT NOT NULL CONSTRAINT DF_maintenance_tasks_created_by DEFAULT 0 WITH VALUES`,
		`IF COL_LENGTH('dbo.maintenance_tasks','created_at') IS NULL ALTER TABLE dbo.maintenance_tasks ADD created_at DATETIME2 NULL CONSTRAINT DF_maintenance_tasks_created_at DEFAULT SYSUTCDATETIME()`,
		`IF COL_LENGTH('dbo.maintenance_tasks','completed_at') IS NULL ALTER TABLE dbo.maintenance_tasks ADD completed_at DATETIME2 NULL`,
	}
	for _, stmt := range migrations {
		if _, e = db.ExecContext(r.Context(), stmt); e != nil {
			log.Printf("tasks schema migration failed: %v", e)
			http.Error(w, "به‌روزرسانی ساختار جدول کارها ناموفق بود.", 500)
			return
		}
	}
	_, e = db.ExecContext(r.Context(), `IF OBJECT_ID('dbo.maintenance_task_assignees','U') IS NULL
		CREATE TABLE dbo.maintenance_task_assignees(id INT IDENTITY PRIMARY KEY,task_id INT NOT NULL,assignee_user_id INT NULL,assignee_name NVARCHAR(255) NOT NULL,duration_minutes INT NULL,created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME())`)
	if e != nil {
		log.Printf("tasks assignee table creation failed: %v", e)
		http.Error(w, "آماده‌سازی مسئولان کار ناموفق بود.", 500)
		return
	}
	// Upgrade installations where the assignee table predates per-user IDs.
	if _, e = db.ExecContext(r.Context(), `IF COL_LENGTH('dbo.maintenance_task_assignees','assignee_user_id') IS NULL
		ALTER TABLE dbo.maintenance_task_assignees ADD assignee_user_id INT NULL`); e != nil {
		log.Printf("tasks assignee table migration failed: %v", e)
		http.Error(w, "به‌روزرسانی ساختار مسئولان کار ناموفق بود.", 500)
		return
	}
	_, e = db.ExecContext(r.Context(), `INSERT INTO dbo.maintenance_task_assignees(task_id,assignee_name,duration_minutes)
		SELECT t.id,t.assignee_name,t.duration_minutes FROM dbo.maintenance_tasks t
		WHERE NULLIF(LTRIM(RTRIM(ISNULL(t.assignee_name,''))),'') IS NOT NULL
		AND NOT EXISTS(SELECT 1 FROM dbo.maintenance_task_assignees a WHERE a.task_id=t.id)`)
	if e != nil {
		http.Error(w, "انتقال مسئولان قبلی کارها ناموفق بود.", 500)
		return
	}
	// Repair stores the responsible person as maintenance_tasks.assignee_user_id.
	// Industrial must read that canonical field when sharing the same company DB.
	var assigneeUserIDColumn int
	if e = db.QueryRowContext(r.Context(), "SELECT CASE WHEN COL_LENGTH('dbo.maintenance_tasks','assignee_user_id') IS NULL THEN 0 ELSE 1 END").Scan(&assigneeUserIDColumn); e != nil {
		http.Error(w, "بررسی ساختار جدول کارها ناموفق بود.", 500)
		return
	}
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/tasks"), "/")
	if p == "assignees/search" {
		if r.Method != http.MethodGet {
			http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if len([]rune(query)) < 2 {
			_ = json.NewEncoder(w).Encode([]string{})
			return
		}
		rows, queryErr := db.QueryContext(r.Context(), `
			SELECT DISTINCT TOP 15 COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)), ''), u.username) AS name
			FROM dbo.users u
			WHERE ISNULL(u.is_active, 1) = 1
			  AND COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)), ''), u.username) LIKE @p1
			  AND (
				LOWER(LTRIM(RTRIM(ISNULL(u.role, '')))) = 'admin'
				OR EXISTS (
					SELECT 1 FROM dbo.user_permissions up
					WHERE up.user_id = u.id AND up.permission_key LIKE 'repair.%'
				)
			  )
			ORDER BY name
		`, "%"+query+"%")
		if queryErr != nil {
			log.Printf("tasks assignee search failed: %v", queryErr)
			http.Error(w, "جستجوی کاربران ناموفق بود.", http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		names := []string{}
		for rows.Next() {
			var name string
			if scanErr := rows.Scan(&name); scanErr != nil {
				http.Error(w, "خواندن نتیجه جستجو ناموفق بود.", http.StatusInternalServerError)
				return
			}
			names = append(names, name)
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			http.Error(w, "خواندن نتیجه جستجو ناموفق بود.", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(names)
		return
	}
	if p == "new" || strings.HasSuffix(p, "/edit") {
		edit := strings.HasSuffix(p, "/edit")
		var id int64
		if edit {
			id, e = strconv.ParseInt(strings.TrimSuffix(p, "/edit"), 10, 64)
			if e != nil || id < 1 {
				http.Error(w, "شناسه واردشده معتبر نیست.", 400)
				return
			}
		}
		x := taskItem{Date: jalali.TodayString(), Type: "other"}
		if edit {
			selectAssignee := "ISNULL(t.assignee_name,'')"
			fromAssignee := "dbo.maintenance_tasks t"
			if assigneeUserIDColumn == 1 {
				selectAssignee = "COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)),''), NULLIF(LTRIM(RTRIM(u.username)),''), NULLIF(LTRIM(RTRIM(t.assignee_name)),''), '')"
				fromAssignee += " LEFT JOIN dbo.users u ON u.id=t.assignee_user_id"
			}
			query := "SELECT t.id,t.title,t.task_type,ISNULL(t.device_code,''),ISNULL(t.location,'')," + selectAssignee + ",t.task_date,t.status,ISNULL(t.start_time,''),ISNULL(t.end_time,''),t.duration_minutes,ISNULL(t.notes,'') FROM " + fromAssignee + " WHERE t.id=@p1"
			e = db.QueryRowContext(r.Context(), query, id).Scan(&x.ID, &x.Title, &x.Type, &x.Device, &x.Location, &x.Assignee, &x.Date, &x.Status, &x.Start, &x.End, &x.Duration, &x.Notes)
			if e == sql.ErrNoRows {
				http.NotFound(w, r)
				return
			}
			if e != nil {
				http.Error(w, "خواندن اطلاعات ناموفق بود.", 500)
				return
			}
			x.Assignees = []taskAssignee{}
			ar, ae := db.QueryContext(r.Context(), "SELECT assignee_name,duration_minutes FROM dbo.maintenance_task_assignees WHERE task_id=@p1 ORDER BY id", id)
			if ae != nil {
				http.Error(w, "خواندن مسئولان کار ناموفق بود.", 500)
				return
			}
			for ar.Next() {
				var a taskAssignee
				var dm sql.NullInt64
				if ae = ar.Scan(&a.Name, &dm); ae != nil {
					ar.Close()
					http.Error(w, "خواندن زمان مسئولان ناموفق بود.", 500)
					return
				}
				if dm.Valid {
					a.DurationMinutes = int(dm.Int64)
					a.DurationHours = a.DurationMinutes / 60
					a.DurationRemainder = a.DurationMinutes % 60
					a.DurationValid = true
					x.TotalDurationMinutes += a.DurationMinutes
				}
				x.Assignees = append(x.Assignees, a)
			}
			if ae = ar.Err(); ae != nil {
				ar.Close()
				http.Error(w, "خواندن مسئولان کار ناموفق بود.", 500)
				return
			}
			ar.Close()
		}
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			x.Title = strings.TrimSpace(r.FormValue("title"))
			x.Type = r.FormValue("type")
			x.Device = strings.TrimSpace(r.FormValue("device"))
			x.Location = strings.TrimSpace(r.FormValue("location"))
			names := r.Form["assignee"]
			hours := r.Form["duration_hours"]
			minutes := r.Form["duration_extra_minutes"]
			x.Assignees = []taskAssignee{}
			x.TotalDurationMinutes = 0
			for i, name := range names {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				h, m := 0, 0
				if i < len(hours) && strings.TrimSpace(hours[i]) != "" {
					n, er := strconv.Atoi(strings.TrimSpace(hours[i]))
					if er != nil || n < 0 {
						http.Error(w, "ساعت هر نفر معتبر نیست.", 400)
						return
					}
					h = n
				}
				if i < len(minutes) && strings.TrimSpace(minutes[i]) != "" {
					n, er := strconv.Atoi(strings.TrimSpace(minutes[i]))
					if er != nil || n < 0 || n > 59 {
						http.Error(w, "دقیقه هر نفر باید بین صفر تا 59 باشد.", 400)
						return
					}
					m = n
				}
				a := taskAssignee{Name: name, DurationMinutes: h*60 + m, DurationHours: h, DurationRemainder: m, DurationValid: true}
				x.TotalDurationMinutes += a.DurationMinutes
				x.Assignees = append(x.Assignees, a)
			}
			if len(x.Assignees) > 0 {
				x.Assignee = x.Assignees[0].Name
			} else {
				x.Assignee = ""
			}
			x.Date = strings.TrimSpace(r.FormValue("date"))
			x.Notes = strings.TrimSpace(r.FormValue("notes"))
			x.Start = strings.TrimSpace(r.FormValue("start"))
			x.End = strings.TrimSpace(r.FormValue("end"))
			if x.Title == "" || len(x.Assignees) == 0 || x.Date == "" || taskTypeNames[x.Type] == "" {
				http.Error(w, "عنوان، حداقل یک مسئول و تاریخ را وارد کنید.", 400)
				return
			}
			if x.Start != "" && !validTaskClock(x.Start) || x.End != "" && !validTaskClock(x.End) {
				http.Error(w, "ساعت واردشده معتبر نیست.", 400)
				return
			}
			var assigneeUserID any
			if assigneeUserIDColumn == 1 {
				var resolvedID int64
				resolveErr := db.QueryRowContext(r.Context(), `
					SELECT TOP 1 id FROM dbo.users
					WHERE LTRIM(RTRIM(ISNULL(full_name,'')))=@p1 OR LTRIM(RTRIM(ISNULL(username,'')))=@p1
					ORDER BY CASE WHEN LTRIM(RTRIM(ISNULL(full_name,'')))=@p1 THEN 0 ELSE 1 END, id
				`, x.Assignee).Scan(&resolvedID)
				if resolveErr != nil {
					log.Printf("tasks assignee resolution failed: name=%q err=%v", x.Assignee, resolveErr)
					http.Error(w, "مسئول انتخاب‌شده با هیچ کاربری در سامانه تطبیق داده نشد.", 400)
					return
				}
				assigneeUserID = resolvedID
			}
			tx, txErr := db.BeginTx(r.Context(), nil)
			if txErr != nil {
				http.Error(w, "شروع ذخیره کار ناموفق بود.", 500)
				return
			}
			taskID := id
			var totalValue any
			if x.TotalDurationMinutes > 0 {
				totalValue = x.TotalDurationMinutes
			}
			if edit {
				if assigneeUserIDColumn == 1 {
					_, e = tx.ExecContext(r.Context(), "UPDATE maintenance_tasks SET title=@p1,task_type=@p2,device_code=@p3,location=@p4,assignee_name=@p5,assignee_user_id=@p6,task_date=@p7,notes=@p8,start_time=@p9,end_time=@p10,duration_minutes=@p11 WHERE id=@p12", x.Title, x.Type, taskNull(x.Device), taskNull(x.Location), x.Assignee, assigneeUserID, x.Date, taskNull(x.Notes), taskNull(x.Start), taskNull(x.End), totalValue, id)
				} else {
					_, e = tx.ExecContext(r.Context(), "UPDATE maintenance_tasks SET title=@p1,task_type=@p2,device_code=@p3,location=@p4,assignee_name=@p5,task_date=@p6,notes=@p7,start_time=@p8,end_time=@p9,duration_minutes=@p10 WHERE id=@p11", x.Title, x.Type, taskNull(x.Device), taskNull(x.Location), x.Assignee, x.Date, taskNull(x.Notes), taskNull(x.Start), taskNull(x.End), totalValue, id)
				}
			} else {
				if assigneeUserIDColumn == 1 {
					_, e = tx.ExecContext(r.Context(), "INSERT INTO maintenance_tasks(title,task_type,device_code,location,assignee_name,assignee_user_id,task_date,notes,created_by_user_id,duration_minutes) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10)", x.Title, x.Type, taskNull(x.Device), taskNull(x.Location), x.Assignee, assigneeUserID, x.Date, taskNull(x.Notes), s.UserID, totalValue)
				} else {
					_, e = tx.ExecContext(r.Context(), "INSERT INTO maintenance_tasks(title,task_type,device_code,location,assignee_name,task_date,notes,created_by_user_id,duration_minutes) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9)", x.Title, x.Type, taskNull(x.Device), taskNull(x.Location), x.Assignee, x.Date, taskNull(x.Notes), s.UserID, totalValue)
				}
				if e == nil {
					e = tx.QueryRowContext(r.Context(), "SELECT CAST(SCOPE_IDENTITY() AS BIGINT)").Scan(&taskID)
				}
			}
			if e == nil {
				_, e = tx.ExecContext(r.Context(), "DELETE FROM dbo.maintenance_task_assignees WHERE task_id=@p1", taskID)
			}
			for _, a := range x.Assignees {
				if e != nil {
					break
				}
				var uid any
				if assigneeUserIDColumn == 1 {
					var n int64
					re := tx.QueryRowContext(r.Context(), `SELECT TOP 1 id FROM dbo.users WHERE LTRIM(RTRIM(ISNULL(full_name,'')))=@p1 OR LTRIM(RTRIM(ISNULL(username,'')))=@p1 ORDER BY CASE WHEN LTRIM(RTRIM(ISNULL(full_name,'')))=@p1 THEN 0 ELSE 1 END,id`, a.Name).Scan(&n)
					if re != nil {
						e = re
						break
					}
					uid = n
				}
				var dm any
				if a.DurationValid {
					dm = a.DurationMinutes
				}
				_, e = tx.ExecContext(r.Context(), "INSERT INTO dbo.maintenance_task_assignees(task_id,assignee_user_id,assignee_name,duration_minutes) VALUES(@p1,@p2,@p3,@p4)", taskID, uid, a.Name, dm)
			}
			if e != nil {
				_ = tx.Rollback()
				log.Printf("task save failed: task_id=%d assignees=%d err=%v", taskID, len(x.Assignees), e)
				http.Error(w, "ذخیره کار و مسئولان ناموفق بود.", 500)
				return
			}
			if e = tx.Commit(); e != nil {
				http.Error(w, "ثبت نهایی کار ناموفق بود.", 500)
				return
			}
			http.Redirect(w, r, "/tasks", 303)
			return
		}
		assignees := make([]string, 0, len(x.Assignees))
		for _, assignee := range x.Assignees {
			name := strings.TrimSpace(assignee.Name)
			if name == "" {
				continue
			}
			assignees = append(assignees, name)
		}
		if len(assignees) == 0 && strings.TrimSpace(x.Assignee) != "" {
			assignees = append(assignees, strings.TrimSpace(x.Assignee))
		}
		devices := []struct{ Code, Name string }{}
		deviceRows, deviceErr := db.QueryContext(r.Context(), "SELECT cod,name FROM dbo.dastgahjadid ORDER BY name,cod")
		if deviceErr != nil {
			log.Printf("tasks device list query failed: %v", deviceErr)
			http.Error(w, "خواندن فهرست دستگاه‌ها ناموفق بود.", 500)
			return
		}
		for deviceRows.Next() {
			var d struct{ Code, Name string }
			if scanErr := deviceRows.Scan(&d.Code, &d.Name); scanErr != nil {
				deviceRows.Close()
				http.Error(w, "خواندن فهرست دستگاه‌ها ناموفق بود.", 500)
				return
			}
			devices = append(devices, d)
		}
		if scanErr := deviceRows.Err(); scanErr != nil {
			deviceRows.Close()
			http.Error(w, "خواندن فهرست دستگاه‌ها ناموفق بود.", 500)
			return
		}
		deviceRows.Close()
		selectedDurations := map[string]taskDurationParts{}
		selectedNames := map[string]bool{}
		for _, a := range x.Assignees {
			selectedDurations[a.Name] = taskDurationParts{Hours: a.DurationMinutes / 60, Minutes: a.DurationMinutes % 60}
			selectedNames[a.Name] = true
		}
		web.Render(w, "tasks_form.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Task": x, "Editing": edit, "Types": taskTypeNames, "Assignees": assignees, "SelectedNames": selectedNames, "AssigneeDurations": selectedDurations, "Devices": devices, "ShowTimeFields": edit && x.Status == "done"})
		return
	}
	if p != "" {
		a := strings.Split(p, "/")
		if len(a) != 2 {
			http.NotFound(w, r)
			return
		}
		id, er := strconv.ParseInt(a[0], 10, 64)
		if er != nil || id < 1 {
			http.NotFound(w, r)
			return
		}
		if r.Method != "POST" {
			http.Error(w, "روش ارسال درخواست مجاز نیست.", 405)
			return
		}
		switch a[1] {
		case "delete":
			_, e = db.ExecContext(r.Context(), "DELETE FROM maintenance_tasks WHERE id=@p1", id)
		case "start":
			_, e = db.ExecContext(r.Context(), "UPDATE maintenance_tasks SET status='in_progress',start_time=@p1 WHERE id=@p2 AND status<>'done'", time.Now().Format("15:04"), id)
		case "complete":
			st, en, note := strings.TrimSpace(r.FormValue("start_time")), strings.TrimSpace(r.FormValue("end_time")), r.FormValue("notes")
			if st == "" {
				st = strings.TrimSpace(r.FormValue("start"))
			}
			if en == "" {
				en = strings.TrimSpace(r.FormValue("end"))
			}
			var previousStart sql.NullString
			if err := db.QueryRowContext(r.Context(), "SELECT start_time FROM maintenance_tasks WHERE id=@p1", id).Scan(&previousStart); err == nil {
				if st == "" {
					st = previousStart.String
				}
			}
			if en == "" {
				en = time.Now().Format("15:04")
			}
			var dur any
			if raw := r.FormValue("duration"); raw != "" {
				n, er := strconv.Atoi(raw)
				if er != nil || n < 0 {
					http.Error(w, "مدت زمان واردشده معتبر نیست؛ زمان را به‌صورت ساعت و دقیقه وارد کنید.", 400)
					return
				}
				dur = n
			} else if validTaskClock(st) && validTaskClock(en) {
				a, _ := time.Parse("15:04", st)
				b, _ := time.Parse("15:04", en)
				m := int(b.Sub(a).Minutes())
				if m < 0 {
					m += 1440
				}
				dur = m
			}
			if st != "" && !validTaskClock(st) || en != "" && !validTaskClock(en) {
				http.Error(w, "ساعت واردشده معتبر نیست.", 400)
				return
			}
			_, e = db.ExecContext(r.Context(), "UPDATE maintenance_tasks SET status='done',start_time=@p1,end_time=@p2,duration_minutes=@p3,notes=CASE WHEN @p4='' THEN notes ELSE @p4 END,completed_at=SYSUTCDATETIME() WHERE id=@p5", taskNull(st), taskNull(en), dur, note, id)
		default:
			http.NotFound(w, r)
			return
		}
		if e != nil {
			http.Error(w, "اجرای عملیات روی کار ناموفق بود.", 500)
			return
		}
		http.Redirect(w, r, "/tasks", 303)
		return
	}
	status := r.URL.Query().Get("status")
	selectAssignee := "ISNULL(t.assignee_name,'')"
	fromAssignee := "dbo.maintenance_tasks t"
	if assigneeUserIDColumn == 1 {
		selectAssignee = "COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)),''), NULLIF(LTRIM(RTRIM(u.username)),''), NULLIF(LTRIM(RTRIM(t.assignee_name)),''), '')"
		fromAssignee += " LEFT JOIN dbo.users u ON u.id=t.assignee_user_id"
	}
	q := "SELECT t.id,t.title,t.task_type,ISNULL(t.device_code,''),ISNULL(t.location,'')," + selectAssignee + ",t.task_date,t.status,ISNULL(t.start_time,''),ISNULL(t.end_time,''),t.duration_minutes,ISNULL(t.notes,'') FROM " + fromAssignee
	args := []any{}
	if status == "pending" || status == "in_progress" || status == "done" {
		q += " WHERE t.status=@p1"
		args = append(args, status)
	}
	q += " ORDER BY t.id DESC"
	rows, e := db.QueryContext(r.Context(), q, args...)
	if e != nil {
		log.Printf("tasks list query failed: %v", e)
		http.Error(w, "دریافت اطلاعات ناموفق بود.", 500)
		return
	}
	defer rows.Close()
	items := []taskItem{}
	for rows.Next() {
		var x taskItem
		if e = rows.Scan(&x.ID, &x.Title, &x.Type, &x.Device, &x.Location, &x.Assignee, &x.Date, &x.Status, &x.Start, &x.End, &x.Duration, &x.Notes); e != nil {
			http.Error(w, "خواندن اطلاعات ناموفق بود.", 500)
			return
		}
		if x.Duration.Valid {
			x.DurationHours = float64(x.Duration.Int64) / 60
		}
		x.Assignees = []taskAssignee{}
		ar, ae := db.QueryContext(r.Context(), "SELECT assignee_name,duration_minutes FROM dbo.maintenance_task_assignees WHERE task_id=@p1 ORDER BY id", x.ID)
		if ae != nil {
			http.Error(w, "خواندن مسئولان کار ناموفق بود.", 500)
			return
		}
		for ar.Next() {
			var a taskAssignee
			var dm sql.NullInt64
			if ae = ar.Scan(&a.Name, &dm); ae != nil {
				ar.Close()
				http.Error(w, "خواندن زمان مسئولان ناموفق بود.", 500)
				return
			}
			if dm.Valid {
				a.DurationMinutes = int(dm.Int64)
				a.DurationValid = true
				x.TotalDurationMinutes += a.DurationMinutes
			}
			x.Assignees = append(x.Assignees, a)
		}
		ar.Close()
		names := make([]string, 0, len(x.Assignees))
		for _, a := range x.Assignees {
			names = append(names, a.Name)
		}
		x.AssigneeSummary = strings.Join(names, "، ")
		x.TotalDurationHours = x.TotalDurationMinutes / 60
		x.TotalDurationRemainder = x.TotalDurationMinutes % 60
		items = append(items, x)
	}
	web.Render(w, "tasks_list.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Tasks": items, "SelectedStatus": status, "Types": taskTypeNames})
}
func validTaskClock(v string) bool {
	t, e := time.Parse("15:04", v)
	return e == nil && t.Format("15:04") == v
}
func taskNull(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
