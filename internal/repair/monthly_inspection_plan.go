package repair

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type MonthlyInspectionPlanHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type monthlyInspectionPlanRow struct {
	Number                            int
	ScheduleID                        int64
	Code, Device, Operation, DueDate  string
	ScheduleIDs                       []int64
	ScheduleIDsValue                  string
	ProposedDate, ProposedTime, Notes string
	EstimatedHours, MachineState      string
}

func monthlyInspectionOperationLabel(inspectionType, discipline string) string {
	inspectionType = strings.TrimSpace(inspectionType)
	if inspectionType == "" || inspectionType == "هر دو" {
		inspectionType = "پیشگیرانه"
	}
	discipline = strings.TrimSpace(discipline)
	switch discipline {
	case "برق", "مکانیک":
		return inspectionType + " " + discipline
	case "هر دو":
		return inspectionType + " برق و مکانیک"
	case "", "نیازمند تعیین نوع":
		return inspectionType + " (تعیین گروه تخصصی)"
	default:
		return inspectionType + " " + discipline
	}
}

func ensureMonthlyInspectionPlanSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `IF OBJECT_ID(N'dbo.fm111_monthly_plans', N'U') IS NULL
BEGIN
 CREATE TABLE dbo.fm111_monthly_plans (
  id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
  plan_year INT NOT NULL,
  plan_month INT NOT NULL,
  status NVARCHAR(20) NOT NULL CONSTRAINT DF_fm111_monthly_plans_status DEFAULT(N'draft'),
  created_at DATETIME2 NOT NULL CONSTRAINT DF_fm111_monthly_plans_created DEFAULT(SYSUTCDATETIME()),
  updated_at DATETIME2 NOT NULL CONSTRAINT DF_fm111_monthly_plans_updated DEFAULT(SYSUTCDATETIME()),
  finalized_at DATETIME2 NULL,
  CONSTRAINT UQ_fm111_monthly_plans_month UNIQUE(plan_year,plan_month)
 )
END
IF OBJECT_ID(N'dbo.fm111_monthly_plan_items', N'U') IS NULL
BEGIN
 CREATE TABLE dbo.fm111_monthly_plan_items (
  plan_id BIGINT NOT NULL,
  schedule_id BIGINT NOT NULL,
  device_cod NVARCHAR(100) NOT NULL,
  device_name NVARCHAR(300) NOT NULL,
  operation NVARCHAR(500) NOT NULL,
  due_date NVARCHAR(10) NOT NULL,
  proposed_date NVARCHAR(10) NOT NULL CONSTRAINT DF_fm111_items_date DEFAULT(N''),
  proposed_time NVARCHAR(5) NOT NULL CONSTRAINT DF_fm111_items_time DEFAULT(N''),
  notes NVARCHAR(1000) NOT NULL CONSTRAINT DF_fm111_items_notes DEFAULT(N''),
  estimated_hours NVARCHAR(20) NOT NULL CONSTRAINT DF_fm111_items_hours DEFAULT(N''),
  machine_state NVARCHAR(20) NOT NULL CONSTRAINT DF_fm111_items_machine_state DEFAULT(N''),
  CONSTRAINT PK_fm111_monthly_plan_items PRIMARY KEY(plan_id,schedule_id),
  CONSTRAINT FK_fm111_items_plan FOREIGN KEY(plan_id) REFERENCES dbo.fm111_monthly_plans(id)
 )
END
IF COL_LENGTH(N'dbo.fm111_monthly_plan_items', N'estimated_hours') IS NULL
 ALTER TABLE dbo.fm111_monthly_plan_items ADD estimated_hours NVARCHAR(20) NOT NULL CONSTRAINT DF_fm111_items_hours_mig DEFAULT(N'')
IF COL_LENGTH(N'dbo.fm111_monthly_plan_items', N'machine_state') IS NULL
 ALTER TABLE dbo.fm111_monthly_plan_items ADD machine_state NVARCHAR(20) NOT NULL CONSTRAINT DF_fm111_items_machine_state_mig DEFAULT(N'')
`)
	return err
}

func normalizeFM111Digits(value string) string {
	return strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", "٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9").Replace(strings.TrimSpace(value))
}

func validFM111Hours(value string) bool {
	value = normalizeFM111Digits(value)
	if value == "" {
		return true
	}
	hours, err := strconv.ParseFloat(value, 64)
	return err == nil && hours >= 0 && hours <= 999.99
}

func validFM111MachineState(value string) bool {
	return value == "" || value == "متوقف" || value == "در حال کار"
}

func validFM111Time(value string) bool {
	value = strings.TrimSpace(value)
	value = normalizeFM111Digits(value)
	if value == "" {
		return true
	}
	if len(value) != 5 || value[2] != ':' {
		return false
	}
	h, e1 := strconv.Atoi(value[:2])
	m, e2 := strconv.Atoi(value[3:])
	return e1 == nil && e2 == nil && h >= 0 && h <= 23 && m >= 0 && m <= 59
}

func canAccessFM111(role string, permissions []string) bool {
	return role == "admin" || containsPermission(permissions, "repair.fm111")
}

func (h MonthlyInspectionPlanHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !canAccessFM111(s.Role, s.Permissions) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if err := ensureInspectionScheduleSchema(r.Context(), db); err != nil {
		http.Error(w, "خطا در آماده‌سازی برنامه بازدید", http.StatusInternalServerError)
		return
	}
	if err := ensureMonthlyInspectionPlanSchema(r.Context(), db); err != nil {
		http.Error(w, "خطا در آماده‌سازی فرم FM111", http.StatusInternalServerError)
		return
	}
	year, month := 0, 0
	if raw := strings.TrimSpace(r.FormValue("month")); raw != "" {
		parts := strings.Split(raw, "-")
		if len(parts) != 2 {
			http.Error(w, "ماه نامعتبر است؛ قالب صحیح 1405-09 است", http.StatusBadRequest)
			return
		}
		year, _ = strconv.Atoi(parts[0])
		month, _ = strconv.Atoi(parts[1])
	} else {
		today := strings.Split(strings.ReplaceAll(jalali.TodayString(), "-", "/"), "/")
		if len(today) == 3 {
			year, _ = strconv.Atoi(today[0])
			month, _ = strconv.Atoi(today[1])
		}
	}
	if year < 1300 || year > 1500 || month < 1 || month > 12 {
		http.Error(w, "سال یا ماه نامعتبر است", http.StatusBadRequest)
		return
	}
	monthValue := fmt.Sprintf("%04d-%02d", year, month)

	var planID int64
	var planStatus string
	planErr := db.QueryRowContext(r.Context(), "SELECT id,status FROM dbo.fm111_monthly_plans WHERE plan_year=@p1 AND plan_month=@p2", year, month).Scan(&planID, &planStatus)
	if planErr != nil && !errors.Is(planErr, sql.ErrNoRows) {
		http.Error(w, "خواندن وضعیت فرم FM111 ناموفق بود", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		if planStatus == "finalized" {
			http.Error(w, "این برنامه نهایی شده و امکان ویرایش ندارد.", http.StatusConflict)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "اطلاعات ارسالی نامعتبر است", http.StatusBadRequest)
			return
		}
		groupIDs := r.Form["schedule_ids"]
		dates := r.Form["group_proposed_date"]
		times := r.Form["group_proposed_time"]
		notes := r.Form["group_notes"]
		hoursValues := r.Form["group_estimated_hours"]
		machineStates := r.Form["group_machine_state"]
		if len(groupIDs) != len(dates) || len(groupIDs) != len(times) || len(groupIDs) != len(notes) || len(groupIDs) != len(hoursValues) || len(groupIDs) != len(machineStates) {
			http.Error(w, "تعداد اطلاعات ردیف‌ها یکسان نیست", http.StatusBadRequest)
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "شروع ذخیره‌سازی ناموفق بود", 500)
			return
		}
		defer tx.Rollback()
		if planID == 0 {
			if err := tx.QueryRowContext(r.Context(), "INSERT INTO dbo.fm111_monthly_plans(plan_year,plan_month,status) OUTPUT INSERTED.id VALUES(@p1,@p2,N'draft')", year, month).Scan(&planID); err != nil {
				http.Error(w, "ایجاد برنامه ماهانه ناموفق بود", 500)
				return
			}
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM dbo.fm111_monthly_plan_items WHERE plan_id=@p1", planID); err != nil {
			http.Error(w, "آماده‌سازی ردیف‌های برنامه ناموفق بود", 500)
			return
		}
		for i, rawGroup := range groupIDs {
			ids := make([]int64, 0)
			seen := make(map[int64]bool)
			for _, part := range strings.Split(rawGroup, ",") {
				id, parseErr := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
				if parseErr != nil || id < 1 || seen[id] {
					http.Error(w, "شناسه یکی از ردیف‌های برنامه نامعتبر است", 400)
					return
				}
				seen[id] = true
				ids = append(ids, id)
			}
			if len(ids) == 0 {
				http.Error(w, "برای یکی از دستگاه‌ها بازدیدی انتخاب نشده است", 400)
				return
			}
			date := strings.TrimSpace(dates[i])
			if date != "" {
				if _, ok := jalali.ParseJalaliDate(date); !ok {
					http.Error(w, "تاریخ پیشنهادی تولید نامعتبر است", 400)
					return
				}
			}
			clock := strings.TrimSpace(times[i])
			if !validFM111Time(clock) {
				http.Error(w, "زمان پیشنهادی تولید باید به صورت ساعت:دقیقه باشد", 400)
				return
			}
			note := strings.TrimSpace(notes[i])
			if len([]rune(note)) > 1000 {
				http.Error(w, "توضیحات هر ردیف حداکثر ۱۰۰۰ نویسه است", 400)
				return
			}
			hours := normalizeFM111Digits(hoursValues[i])
			if !validFM111Hours(hours) {
				http.Error(w, "ساعات کار پیش‌بینی‌شده نامعتبر است", 400)
				return
			}
			state := strings.TrimSpace(machineStates[i])
			if !validFM111MachineState(state) {
				http.Error(w, "وضعیت دستگاه نامعتبر است", 400)
				return
			}
			type scheduleRecord struct {
				id                                  int64
				code, device, operation, dueDate string
			}
			records := make([]scheduleRecord, 0, len(ids))
			firstDate, deviceCode := "", ""
			for _, id := range ids {
				var rec scheduleRecord
				var title, inspectionType string
				err := tx.QueryRowContext(r.Context(), `SELECT s.device_cod,ISNULL(d.name,N''),s.title,s.inspection_type,s.due_date
FROM dbo.device_inspection_schedule s LEFT JOIN dbo.dastgahjadid d ON d.cod=s.device_cod
WHERE s.id=@p1 AND s.due_date>=@p2 AND s.due_date<@p3 AND s.status IN (N'planned',N'due')`,
					id, fmt.Sprintf("%04d/%02d/01", year, month), nextFM111Month(year, month)).Scan(&rec.code, &rec.device, &title, &inspectionType, &rec.dueDate)
				if err != nil {
					http.Error(w, "یکی از ردیف‌های برنامه دیگر معتبر نیست؛ صفحه را تازه‌سازی کنید", 409)
					return
				}
				if deviceCode != "" && deviceCode != rec.code {
					http.Error(w, "بازدیدهای انتخاب‌شده متعلق به یک دستگاه نیستند", 400)
					return
				}
				deviceCode = rec.code
				rec.id = id
				discipline := ""
				for _, d := range []string{"برق", "مکانیک", "هر دو", "نیازمند تعیین نوع"} {
					if strings.HasPrefix(title, d+" | ") {
						discipline = d
						break
					}
				}
				rec.operation = monthlyInspectionOperationLabel(inspectionType, discipline)
				if firstDate == "" || rec.dueDate < firstDate {
					firstDate = rec.dueDate
				}
				records = append(records, rec)
			}
			for _, rec := range records {
				if _, err := tx.ExecContext(r.Context(), `INSERT INTO dbo.fm111_monthly_plan_items(plan_id,schedule_id,device_cod,device_name,operation,due_date,proposed_date,proposed_time,notes,estimated_hours,machine_state)
VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11)`, planID, rec.id, rec.code, rec.device, rec.operation, firstDate, date, clock, note, hours, state); err != nil {
					http.Error(w, "ذخیره ردیف برنامه ناموفق بود", 500)
					return
				}
			}
		}
		action := r.FormValue("action")
		if action == "finalize" {
			if _, err := tx.ExecContext(r.Context(), "UPDATE dbo.fm111_monthly_plans SET status=N'finalized',updated_at=SYSUTCDATETIME(),finalized_at=SYSUTCDATETIME() WHERE id=@p1 AND status=N'draft'", planID); err != nil {
				http.Error(w, "ثبت نهایی برنامه ناموفق بود", 500)
				return
			}
		} else {
			if _, err := tx.ExecContext(r.Context(), "UPDATE dbo.fm111_monthly_plans SET updated_at=SYSUTCDATETIME() WHERE id=@p1 AND status=N'draft'", planID); err != nil {
				http.Error(w, "ذخیره پیش‌نویس ناموفق بود", 500)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "ثبت اطلاعات ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/maintenance/monthly-plan?month="+monthValue, http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if planStatus != "finalized" {
		if err := syncDeviceInspectionSchedule(r.Context(), db); err != nil {
			http.Error(w, "به‌روزرسانی خودکار برنامه بازدید ناموفق بود", http.StatusInternalServerError)
			return
		}
	}
	var rowsQuery string
	var args []any
	if planStatus == "finalized" {
		rowsQuery = `SELECT schedule_id,device_cod,device_name,operation,due_date,proposed_date,proposed_time,notes,estimated_hours,machine_state
FROM dbo.fm111_monthly_plan_items WHERE plan_id=@p1 ORDER BY due_date,device_cod,operation`
		args = []any{planID}
	} else {
		rowsQuery = `SELECT s.id,s.device_cod,ISNULL(d.name,N''),s.title,s.inspection_type,COALESCE(NULLIF(i.due_date,N''),s.due_date),
ISNULL(i.proposed_date,N''),ISNULL(i.proposed_time,N''),ISNULL(i.notes,N''),ISNULL(i.estimated_hours,N''),ISNULL(i.machine_state,N'')
FROM dbo.device_inspection_schedule s
LEFT JOIN dbo.dastgahjadid d ON d.cod=s.device_cod
LEFT JOIN dbo.fm111_monthly_plan_items i ON i.plan_id=@p1 AND i.schedule_id=s.id
WHERE s.due_date>=@p2 AND s.due_date<@p3 AND s.status IN (N'planned',N'due')
ORDER BY s.due_date,s.device_cod,s.title`
		args = []any{planID, fmt.Sprintf("%04d/%02d/01", year, month), nextFM111Month(year, month)}
	}
	rows, err := db.QueryContext(r.Context(), rowsQuery, args...)
	if err != nil {
		http.Error(w, "خواندن برنامه ماهانه ناموفق بود", 500)
		return
	}
	defer rows.Close()
	items := make([]monthlyInspectionPlanRow, 0)
	for rows.Next() {
		var item monthlyInspectionPlanRow
		var title, inspectionType string
		if planStatus == "finalized" {
			if err := rows.Scan(&item.ScheduleID, &item.Code, &item.Device, &item.Operation, &item.DueDate, &item.ProposedDate, &item.ProposedTime, &item.Notes, &item.EstimatedHours, &item.MachineState); err != nil {
				http.Error(w, "خطا در خواندن سوابق فرم", 500)
				return
			}
		} else {
			if err := rows.Scan(&item.ScheduleID, &item.Code, &item.Device, &title, &inspectionType, &item.DueDate, &item.ProposedDate, &item.ProposedTime, &item.Notes, &item.EstimatedHours, &item.MachineState); err != nil {
				http.Error(w, "خطا در خواندن ردیف‌های برنامه", 500)
				return
			}
			discipline := ""
			for _, d := range []string{"برق", "مکانیک", "هر دو", "نیازمند تعیین نوع"} {
				if strings.HasPrefix(title, d+" | ") {
					discipline = d
					break
				}
			}
			item.Operation = monthlyInspectionOperationLabel(inspectionType, discipline)
		}
		item.ScheduleIDs = []int64{item.ScheduleID}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خطا در خواندن برنامه ماهانه", 500)
		return
	}
	items = groupMonthlyInspectionPlanRows(items)
	for i := range items {
		items[i].Number = i + 1
	}
	statusLabel := "پیش‌نویس"
	if planStatus == "finalized" {
		statusLabel = "ثبت نهایی شده"
	}
	web.Render(w, "monthly_inspection_plan.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken,
		"Year": year, "Month": fmt.Sprintf("%02d", month), "MonthValue": monthValue,
		"Rows": items, "Count": len(items), "PlanStatus": planStatus, "PlanStatusLabel": statusLabel,
		"Finalized": planStatus == "finalized",
	})
}

func nextFM111Month(year, month int) string {
	if month == 12 {
		return fmt.Sprintf("%04d/01/01", year+1)
	}
	return fmt.Sprintf("%04d/%02d/01", year, month+1)
}

func groupMonthlyInspectionPlanRows(rows []monthlyInspectionPlanRow) []monthlyInspectionPlanRow {
	grouped := make([]monthlyInspectionPlanRow, 0, len(rows))
	indices := make(map[string]int)
	seenOperations := make(map[string]map[string]bool)
	for _, row := range rows {
		key := strings.TrimSpace(row.Code)
		if key == "" {
			key = fmt.Sprintf("schedule:%d", row.ScheduleID)
		}
		index, exists := indices[key]
		if !exists {
			if len(row.ScheduleIDs) == 0 {
				row.ScheduleIDs = []int64{row.ScheduleID}
			}
			indices[key] = len(grouped)
			seenOperations[key] = map[string]bool{row.Operation: true}
			grouped = append(grouped, row)
			continue
		}
		current := &grouped[index]
		current.ScheduleIDs = append(current.ScheduleIDs, row.ScheduleIDs...)
		if len(row.ScheduleIDs) == 0 {
			current.ScheduleIDs = append(current.ScheduleIDs, row.ScheduleID)
		}
		if row.DueDate != "" && (current.DueDate == "" || row.DueDate < current.DueDate) {
			current.DueDate = row.DueDate
		}
		if row.Operation != "" && !seenOperations[key][row.Operation] {
			current.Operation += "، " + row.Operation
			seenOperations[key][row.Operation] = true
		}
	}
	for i := range grouped {
		parts := make([]string, 0, len(grouped[i].ScheduleIDs))
		for _, id := range grouped[i].ScheduleIDs {
			parts = append(parts, strconv.FormatInt(id, 10))
		}
		grouped[i].ScheduleIDsValue = strings.Join(parts, ",")
	}
	return grouped
}
