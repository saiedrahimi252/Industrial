package repair

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type OrganizationalKPIHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type organizationalMonth struct {
	Month     int
	MonthName string
	Downtime  float64
	Cost      sql.NullFloat64
	MTTR      sql.NullFloat64
	MTBF      sql.NullFloat64
	Repeated  int64
}

func (h OrganizationalKPIHandler) db(r *http.Request) (*sql.DB, auth.Session, error) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		return nil, auth.Session{}, fmt.Errorf("unauthorized")
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	return db, s, err
}

func ensureOrganizationalCostTable(db *sql.DB) error {
	_, err := db.Exec(`IF OBJECT_ID('dbo.monthly_repair_cost','U') IS NULL
	BEGIN
		CREATE TABLE dbo.monthly_repair_cost (
			jalali_year INT NOT NULL,
			jalali_month INT NOT NULL,
			amount FLOAT NULL,
			updated_at DATETIME2 NOT NULL CONSTRAINT DF_monthly_repair_cost_updated DEFAULT SYSUTCDATETIME(),
			updated_by NVARCHAR(255) NULL,
			CONSTRAINT PK_monthly_repair_cost PRIMARY KEY (jalali_year,jalali_month)
		)
	END`)
	return err
}

func organizationalYear(r *http.Request) int {
	year := jalali.CurrentJalaliYear()
	if raw := strings.TrimSpace(r.URL.Query().Get("year")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1300 && n <= 1600 {
			year = n
		}
	}
	return year
}

func (h OrganizationalKPIHandler) load(r *http.Request, db *sql.DB, year int) ([]organizationalMonth, error) {
	if err := ensureOrganizationalCostTable(db); err != nil {
		return nil, err
	}
	months := make([]organizationalMonth, 12)
	costs := map[int]sql.NullFloat64{}
	costRows, err := db.QueryContext(r.Context(), "SELECT jalali_month,amount FROM dbo.monthly_repair_cost WHERE jalali_year=@p1", year)
	if err != nil {
		return nil, err
	}
	for costRows.Next() {
		var month int
		var amount sql.NullFloat64
		if err := costRows.Scan(&month, &amount); err != nil {
			costRows.Close()
			return nil, err
		}
		costs[month] = amount
	}
	if err := costRows.Err(); err != nil {
		costRows.Close()
		return nil, err
	}
	costRows.Close()

	for i := 1; i <= 12; i++ {
		m := organizationalMonth{Month: i, MonthName: jalali.MonthNamesFA[i-1], Cost: costs[i]}
		prefix := fmt.Sprintf("%04d/%02d/%%", year, i)
		rows, err := db.QueryContext(r.Context(),
			"SELECT ISNULL(codedastgah,''),ISNULL(CONVERT(nvarchar(100),timetavaghofdastgah),'') FROM dbo.data WHERE (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1) AND tarikhdarkhast LIKE @p1",
			prefix)
		if err != nil {
			return nil, err
		}
		type failure struct{ cod, hours string }
		failures := []failure{}
		for rows.Next() {
			var f failure
			if err := rows.Scan(&f.cod, &f.hours); err != nil {
				rows.Close()
				return nil, err
			}
			if strings.TrimSpace(f.cod) != "" {
				failures = append(failures, f)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		type deviceTotals struct {
			count    int
			downtime float64
		}
		devices := map[string]deviceTotals{}
		for _, f := range failures {
			d := devices[strings.TrimSpace(f.cod)]
			d.count++
			d.downtime += parseLegacyHours(f.hours)
			m.Downtime += parseLegacyHours(f.hours)
			devices[strings.TrimSpace(f.cod)] = d
		}
		var sumMTTR, sumMTBF float64
		deviceCount := 0
		for _, d := range devices {
			if d.count == 0 {
				continue
			}
			deviceCount++
			mttr, mtbf := organizationalDeviceMetrics(d.downtime, d.count)
			sumMTTR += mttr
			sumMTBF += mtbf
		}
		if deviceCount > 0 {
			m.MTTR = sql.NullFloat64{Float64: roundKPI(sumMTTR/float64(deviceCount), 4), Valid: true}
			m.MTBF = sql.NullFloat64{Float64: roundKPI(sumMTBF/float64(deviceCount), 3), Valid: true}
		}
		if err := db.QueryRowContext(r.Context(),
			"SELECT COUNT(1) FROM dbo.data WHERE ISNULL(tekrary,0)=1 AND tarikhdarkhast LIKE @p1", prefix).Scan(&m.Repeated); err != nil {
			return nil, err
		}
		m.Downtime = roundKPI(m.Downtime, 2)
		months[i-1] = m
	}
	return months, nil
}

// organizationalDeviceMetrics returns per-device monthly MTTR and MTBF.
// The organizational report uses a fixed 475-hour monthly availability baseline.
// MTBF cannot be negative when recorded downtime exceeds the baseline.
func organizationalDeviceMetrics(downtime float64, failures int) (mttr, mtbf float64) {
	if failures <= 0 {
		return 0, 0
	}
	mttr = downtime / float64(failures)
	mtbf = math.Max(0, 475.0-downtime) / float64(failures)
	return mttr, mtbf
}

func roundKPI(v float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	if v >= 0 {
		return float64(int64(v*p+0.5)) / p
	}
	return float64(int64(v*p-0.5)) / p
}

func (h OrganizationalKPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if !legacyAllowed(&s, "repair.reports") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	year := organizationalYear(r)
	if strings.HasSuffix(r.URL.Path, "/save-costs") {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if s.Role != "admin" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "اطلاعات فرم نامعتبر است", 400)
			return
		}
		if n, e := strconv.Atoi(r.FormValue("year")); e == nil && n >= 1300 && n <= 1600 {
			year = n
		}
		if err := ensureOrganizationalCostTable(db); err != nil {
			http.Error(w, "خطا در آماده‌سازی جدول هزینه‌ها", 500)
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "ذخیره هزینه‌ها انجام نشد", 500)
			return
		}
		defer tx.Rollback()
		for month := 1; month <= 12; month++ {
			raw := strings.TrimSpace(r.FormValue(fmt.Sprintf("cost_%d", month)))
			raw = strings.NewReplacer(",", "", "٬", "", "٫", ".", "۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9").Replace(raw)
			var amount any
			if raw != "" {
				n, e := strconv.ParseFloat(raw, 64)
				if e != nil || n < 0 {
					http.Error(w, fmt.Sprintf("هزینه ماه %d نامعتبر است", month), 400)
					return
				}
				amount = n
			}
			_, err = tx.ExecContext(r.Context(), `UPDATE dbo.monthly_repair_cost SET amount=@p3,updated_at=SYSUTCDATETIME(),updated_by=@p4 WHERE jalali_year=@p1 AND jalali_month=@p2`, year, month, amount, s.Username)
			if err != nil {
				http.Error(w, "ذخیره هزینه‌ها انجام نشد", 500)
				return
			}
			res, e := tx.ExecContext(r.Context(), `IF NOT EXISTS (SELECT 1 FROM dbo.monthly_repair_cost WHERE jalali_year=@p1 AND jalali_month=@p2)
				INSERT INTO dbo.monthly_repair_cost(jalali_year,jalali_month,amount,updated_at,updated_by) VALUES(@p1,@p2,@p3,SYSUTCDATETIME(),@p4)`, year, month, amount, s.Username)
			_ = res
			if e != nil {
				http.Error(w, "ذخیره هزینه‌ها انجام نشد", 500)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "ذخیره هزینه‌ها انجام نشد", 500)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/reports/organizational-kpi?year=%d&saved=1", year), http.StatusSeeOther)
		return
	}
	selectedMonth := 0
	var repeatedRequests []struct {
		ID                            int64
		Number                        int64
		Date, Code, Name, Description string
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("month")); raw != "" {
		month, parseErr := strconv.Atoi(raw)
		if parseErr != nil || month < 1 || month > 12 {
			http.Error(w, "ماه نامعتبر است", http.StatusBadRequest)
			return
		}
		selectedMonth = month
		prefix := fmt.Sprintf("%04d/%02d/%%", year, month)
		rows, queryErr := db.QueryContext(r.Context(), `SELECT id,shomare_darkhast,ISNULL(tarikhdarkhast,''),ISNULL(codedastgah,''),ISNULL(namdastgah,''),ISNULL(sharhenaghs,'') FROM dbo.data WHERE ISNULL(tekrary,0)=1 AND tarikhdarkhast LIKE @p1 ORDER BY id DESC`, prefix)
		if queryErr != nil {
			http.Error(w, "خطا در دریافت درخواست‌های تکراری", http.StatusInternalServerError)
			return
		}
		for rows.Next() {
			var item struct {
				ID                            int64
				Number                        int64
				Date, Code, Name, Description string
			}
			if scanErr := rows.Scan(&item.ID, &item.Number, &item.Date, &item.Code, &item.Name, &item.Description); scanErr != nil {
				rows.Close()
				http.Error(w, "خطا در خواندن درخواست‌های تکراری", http.StatusInternalServerError)
				return
			}
			repeatedRequests = append(repeatedRequests, item)
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			rows.Close()
			http.Error(w, "خطا در خواندن درخواست‌های تکراری", http.StatusInternalServerError)
			return
		}
		rows.Close()
	}
	months, err := h.load(r, db, year)
	if err != nil {
		http.Error(w, "خطا در محاسبه شاخص‌های سازمانی", 500)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/export") {
		headers := []string{"شاخص"}
		for _, m := range months {
			headers = append(headers, m.MonthName)
		}
		rows := [][]string{}
		downtime := []string{"توقفات پیش‌بینی‌نشده (ساعت)"}
		cost := []string{"هزینه تعمیرات"}
		mttr := []string{"MTTR"}
		mtbf := []string{"MTBF"}
		repeated := []string{"تعداد خرابی‌های تکراری"}
		for _, m := range months {
			downtime = append(downtime, fmt.Sprintf("%.2f", m.Downtime))
			if m.Cost.Valid {
				cost = append(cost, fmt.Sprintf("%.0f", m.Cost.Float64))
			} else {
				cost = append(cost, "-")
			}
			if m.MTTR.Valid {
				mttr = append(mttr, fmt.Sprintf("%.4f", m.MTTR.Float64))
			} else {
				mttr = append(mttr, "-")
			}
			if m.MTBF.Valid {
				mtbf = append(mtbf, fmt.Sprintf("%.3f", m.MTBF.Float64))
			} else {
				mtbf = append(mtbf, "-")
			}
			repeated = append(repeated, strconv.FormatInt(m.Repeated, 10))
		}
		rows = append(rows, downtime, cost, mttr, mtbf, repeated)
		file, err := buildPassportXLSX(headers, rows)
		if err != nil {
			http.Error(w, "ساخت فایل اکسل ناموفق بود", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=organizational_kpi_%d.xlsx", year))
		_, _ = w.Write(file)
		return
	}
	web.Render(w, "organizational_kpi.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken,
		"Year": year, "Monthly": months, "CanEditCost": s.Role == "admin", "Saved": r.URL.Query().Get("saved") == "1",
		"SelectedMonth": selectedMonth, "SelectedMonthName": func() string {
			if selectedMonth >= 1 && selectedMonth <= 12 {
				return jalali.MonthNamesFA[selectedMonth-1]
			}
			return ""
		}(), "RepeatedRequests": repeatedRequests,
	})
}
