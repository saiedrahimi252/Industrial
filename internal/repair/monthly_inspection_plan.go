package repair

import (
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
	Number                           int
	Code, Device, Operation, DueDate string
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

func (h MonthlyInspectionPlanHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if s.Role != "admin" && !containsPermission(s.Permissions, "repair.preventive") && !containsPermission(s.Permissions, "repair.maintenance") {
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
	year, month := 0, 0
	if raw := strings.TrimSpace(r.URL.Query().Get("month")); raw != "" {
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
	nextYear, nextMonth := year, month+1
	if nextMonth == 13 {
		nextYear++
		nextMonth = 1
	}
	from := fmt.Sprintf("%04d/%02d/01", year, month)
	to := fmt.Sprintf("%04d/%02d/01", nextYear, nextMonth)

	// Refresh the persisted schedule before rendering FM111 so the form uses
	// the current automatically calculated recommendations.
	if err := syncDeviceInspectionSchedule(r.Context(), db); err != nil {
		http.Error(w, "به‌روزرسانی خودکار برنامه بازدید ناموفق بود", http.StatusInternalServerError)
		return
	}
	rows, err := db.QueryContext(r.Context(), "SELECT s.device_cod, ISNULL(d.name,N''), s.title, s.inspection_type, s.due_date, s.status FROM dbo.device_inspection_schedule s LEFT JOIN dbo.dastgahjadid d ON d.cod=s.device_cod WHERE s.due_date>=@p1 AND s.due_date<@p2 AND s.status IN (N'planned',N'due') ORDER BY s.due_date,s.device_cod,s.title", from, to)
	if err != nil {
		http.Error(w, "خواندن برنامه ماهانه ناموفق بود", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	items := make([]monthlyInspectionPlanRow, 0)
	for rows.Next() {
		var item monthlyInspectionPlanRow
		var title, inspectionType, status string
		if err := rows.Scan(&item.Code, &item.Device, &title, &inspectionType, &item.DueDate, &status); err != nil {
			http.Error(w, "خطا در خواندن ردیف‌های برنامه", http.StatusInternalServerError)
			return
		}
		switch {
		case strings.HasPrefix(title, "برق | "):
			item.Operation = monthlyInspectionOperationLabel(inspectionType, "برق")
		case strings.HasPrefix(title, "مکانیک | "):
			item.Operation = monthlyInspectionOperationLabel(inspectionType, "مکانیک")
		case strings.HasPrefix(title, "هر دو | "):
			item.Operation = monthlyInspectionOperationLabel(inspectionType, "هر دو")
		case strings.HasPrefix(title, "نیازمند تعیین نوع | "):
			item.Operation = monthlyInspectionOperationLabel(inspectionType, "نیازمند تعیین نوع")
		default:
			item.Operation = monthlyInspectionOperationLabel(inspectionType, "")
		}
		item.Number = len(items) + 1
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خطا در خواندن برنامه ماهانه", http.StatusInternalServerError)
		return
	}
	web.Render(w, "monthly_inspection_plan.html", map[string]any{
		"CompanyName": s.CompanyName,
		"FullName":    s.FullName,
		"Year":        year,
		"Month":       fmt.Sprintf("%02d", month),
		"MonthValue":  fmt.Sprintf("%04d-%02d", year, month),
		"Rows":        items,
		"Count":       len(items),
	})
}
