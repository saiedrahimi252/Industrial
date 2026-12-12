package repair

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	RowNumber      int
	ID             int64
	DeviceCode     string
	DeviceName     string
	Operation      string
	InspectionType string
	Date           string
	EstimatedHours string
	MachineState   string
	ProductionDate string
	ProductionTime string
	Notes          string
	Status         string
}

func monthlyInspectionPlanPrefix(year, month int) (string, error) {
	if year < 1300 || year > 1500 || month < 1 || month > 12 {
		return "", fmt.Errorf("invalid Jalali month")
	}
	return fmt.Sprintf("%04d/%02d/%%", year, month), nil
}

func ensureMonthlyInspectionPlanColumns(ctx context.Context, db *sql.DB) error {
	if err := ensureInspectionScheduleSchema(ctx, db); err != nil {
		return err
	}
	statements := []string{
		`IF COL_LENGTH('dbo.device_inspection_schedule','machine_state') IS NULL ALTER TABLE dbo.device_inspection_schedule ADD machine_state NVARCHAR(30) NOT NULL CONSTRAINT DF_device_inspection_schedule_machine_state DEFAULT N''`,
		`IF COL_LENGTH('dbo.device_inspection_schedule','production_date') IS NULL ALTER TABLE dbo.device_inspection_schedule ADD production_date NVARCHAR(10) NOT NULL CONSTRAINT DF_device_inspection_schedule_production_date DEFAULT N''`,
		`IF COL_LENGTH('dbo.device_inspection_schedule','production_time') IS NULL ALTER TABLE dbo.device_inspection_schedule ADD production_time NVARCHAR(10) NOT NULL CONSTRAINT DF_device_inspection_schedule_production_time DEFAULT N''`,
		`IF COL_LENGTH('dbo.device_inspection_schedule','estimated_hours') IS NULL ALTER TABLE dbo.device_inspection_schedule ADD estimated_hours NVARCHAR(20) NOT NULL CONSTRAINT DF_device_inspection_schedule_estimated_hours DEFAULT N''`,
		`IF COL_LENGTH('dbo.device_inspection_schedule','notes') IS NULL ALTER TABLE dbo.device_inspection_schedule ADD notes NVARCHAR(1000) NOT NULL CONSTRAINT DF_device_inspection_schedule_notes DEFAULT N''`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (h MonthlyInspectionPlanHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if s.Role != "admin" && !containsPermission(s.Permissions, "repair.preventive") && !containsPermission(s.Permissions, "repair.maintenance") && !containsPermission(s.Permissions, "repair.reports") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", http.StatusInternalServerError)
		return
	}
	if err := ensureMonthlyInspectionPlanColumns(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی جدول برنامه زمان‌بندی ناموفق بود.", http.StatusInternalServerError)
		return
	}

	todayParts := strings.Split(jalali.TodayString(), "/")
	currentYear, currentMonth := 1405, 1
	if len(todayParts) == 3 {
		currentYear, _ = strconv.Atoi(todayParts[0])
		currentMonth, _ = strconv.Atoi(todayParts[1])
	}
	year, month := currentYear, currentMonth
	if raw := strings.TrimSpace(r.FormValue("year")); raw != "" {
		year, err = strconv.Atoi(raw)
		if err != nil {
			http.Error(w, "سال نامعتبر است.", http.StatusBadRequest)
			return
		}
	}
	if raw := strings.TrimSpace(r.FormValue("month")); raw != "" {
		month, err = strconv.Atoi(raw)
		if err != nil {
			http.Error(w, "ماه نامعتبر است.", http.StatusBadRequest)
			return
		}
	}
	prefix, err := monthlyInspectionPlanPrefix(year, month)
	if err != nil {
		http.Error(w, "ماه یا سال انتخاب‌شده معتبر نیست.", http.StatusBadRequest)
		return
	}

	if r.Method == http.MethodPost {
		if !auth.ValidCSRFToken(s.CSRFToken, r.FormValue("csrf_token")) {
			http.Error(w, "درخواست نامعتبر است؛ صفحه را تازه‌سازی کنید.", http.StatusForbidden)
			return
		}
		id, parseErr := strconv.ParseInt(strings.TrimSpace(r.FormValue("id")), 10, 64)
		if parseErr != nil || id < 1 {
			http.Error(w, "شناسه برنامه معتبر نیست.", http.StatusBadRequest)
			return
		}
		machineState := strings.TrimSpace(r.FormValue("machine_state"))
		if machineState != "" && machineState != "متوقف" && machineState != "در حال کار" {
			http.Error(w, "حالت ماشین معتبر نیست.", http.StatusBadRequest)
			return
		}
		productionDate := strings.TrimSpace(r.FormValue("production_date"))
		if productionDate != "" {
			if _, ok := jalali.ParseJalaliDate(productionDate); !ok {
				http.Error(w, "تاریخ پیشنهادی تولید معتبر نیست.", http.StatusBadRequest)
				return
			}
		}
		productionTime := strings.TrimSpace(r.FormValue("production_time"))
		if productionTime != "" {
			if _, parseErr := time.Parse("15:04", productionTime); parseErr != nil {
				http.Error(w, "زمان پیشنهادی تولید معتبر نیست.", http.StatusBadRequest)
				return
			}
		}
		estimatedHours := strings.TrimSpace(r.FormValue("estimated_hours"))
		if estimatedHours != "" {
			hours, parseErr := strconv.ParseFloat(strings.ReplaceAll(estimatedHours, ",", "."), 64)
			if parseErr != nil || hours <= 0 || hours > 1000 {
				http.Error(w, "ساعت پیش‌بینی انجام کار معتبر نیست.", http.StatusBadRequest)
				return
			}
		}
		notes := strings.TrimSpace(r.FormValue("notes"))
		if len([]rune(notes)) > 1000 {
			http.Error(w, "توضیحات نباید بیشتر از ۱۰۰۰ نویسه باشد.", http.StatusBadRequest)
			return
		}
		result, err := db.ExecContext(r.Context(), `UPDATE dbo.device_inspection_schedule
SET machine_state=@p1,production_date=@p2,production_time=@p3,estimated_hours=@p4,notes=@p5
WHERE id=@p6 AND due_date LIKE @p7 AND status IN (N'planned',N'due')`,
			machineState, productionDate, productionTime, estimatedHours, notes, id, prefix)
		if err != nil {
			http.Error(w, "ذخیره اطلاعات برنامه ناموفق بود.", http.StatusInternalServerError)
			return
		}
		affected, err := result.RowsAffected()
		if err != nil {
			http.Error(w, "بررسی ذخیره اطلاعات ناموفق بود.", http.StatusInternalServerError)
			return
		}
		if affected == 0 {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/monthly-inspection-plan?year=%d&month=%d&saved=1", year, month), http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "روش درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}

	if err := syncDeviceInspectionSchedule(r.Context(), db); err != nil {
		http.Error(w, "به‌روزرسانی خودکار برنامه بازدیدها ناموفق بود.", http.StatusInternalServerError)
		return
	}
	rows, err := db.QueryContext(r.Context(), `SELECT s.id,s.device_cod,ISNULL(d.name,N''),s.title,s.inspection_type,s.due_date,
ISNULL(s.estimated_hours,N''),ISNULL(s.machine_state,N''),ISNULL(s.production_date,N''),
ISNULL(s.production_time,N''),ISNULL(s.notes,N''),s.status
FROM dbo.device_inspection_schedule s
LEFT JOIN dbo.dastgahjadid d ON d.cod=s.device_cod
WHERE s.due_date LIKE @p1 AND s.status IN (N'planned',N'due')
ORDER BY s.due_date,s.device_cod,s.inspection_type,s.id`, prefix)
	if err != nil {
		http.Error(w, "خواندن برنامه ماهانه ناموفق بود.", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	items := make([]monthlyInspectionPlanRow, 0)
	for rows.Next() {
		var item monthlyInspectionPlanRow
		if err := rows.Scan(&item.ID, &item.DeviceCode, &item.DeviceName, &item.Operation, &item.InspectionType,
			&item.Date, &item.EstimatedHours, &item.MachineState, &item.ProductionDate, &item.ProductionTime, &item.Notes, &item.Status); err != nil {
			http.Error(w, "خواندن ردیف‌های برنامه ماهانه ناموفق بود.", http.StatusInternalServerError)
			return
		}
		item.RowNumber = len(items) + 1
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خواندن برنامه ماهانه ناموفق بود.", http.StatusInternalServerError)
		return
	}
	web.Render(w, "monthly_inspection_plan.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken,
		"Rows": items, "Year": year, "Month": month, "Saved": r.URL.Query().Get("saved") == "1",
		"Months": []struct {
			Value int
			Label string
		}{
			{1, "فروردین"}, {2, "اردیبهشت"}, {3, "خرداد"}, {4, "تیر"},
			{5, "مرداد"}, {6, "شهریور"}, {7, "مهر"}, {8, "آبان"},
			{9, "آذر"}, {10, "دی"}, {11, "بهمن"}, {12, "اسفند"},
		},
	})
}
