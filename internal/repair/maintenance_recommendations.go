package repair

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type MaintenanceRecommendationHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type maintenanceRecommendation struct {
	Cod, Name, Type, Basis, BaselineLabel, BaselineDate, RecommendedDate, Urgency string
	FailureCount, DaysRemaining                                                   int
	AverageInterval                                                               any
}

func (h MaintenanceRecommendationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if s.Role != "admin" && !containsPermission(s.Permissions, "repair.preventive") && !containsPermission(s.Permissions, "repair.reports") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/export") {
		h.export(w, r, db)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	results, err := calculateMaintenanceRecommendations(r, db)
	if err != nil {
		http.Error(w, "خطا در محاسبه زمان‌بندی بازدید", http.StatusInternalServerError)
		return
	}
	web.Render(w, "maintenance_recommendations.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Today": jalali.TodayString(), "Rows": results,
	})
}

func (h MaintenanceRecommendationHandler) export(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	results, err := calculateMaintenanceRecommendations(r, db)
	if err != nil {
		http.Error(w, "خطا در محاسبه خروجی زمان‌بندی بازدید", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=maintenance_recommendations.csv")
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"کد دستگاه", "نام دستگاه", "نوع بازدید", "تعداد خرابی در ۱۲ ماه اخیر", "میانگین فاصله خرابی (روز)", "تاریخ پیشنهادی بازدید بعدی", "روز باقی‌مانده", "وضعیت"})
	for _, x := range results {
		avg := "-"
		if x.AverageInterval != nil {
			avg = fmt.Sprint(x.AverageInterval)
		}
		_ = cw.Write([]string{x.Cod, x.Name, x.Type, strconv.Itoa(x.FailureCount), avg, x.RecommendedDate, strconv.Itoa(x.DaysRemaining), x.Urgency})
	}
	cw.Flush()
}

// isRecommendationMachine excludes location/group placeholders from the preventive visit plan.
func isRecommendationMachine(cod, name string) bool {
	normalize := func(v string) string {
		v = strings.ToLower(strings.TrimSpace(v))
		v = strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "ة", "ه", "ۀ", "ه").Replace(v)
		v = strings.Join(strings.Fields(v), " ")
		return v
	}
	cod, name = normalize(cod), normalize(name)
	if cod == "" || name == "" {
		return false
	}
	excluded := []string{
		"سالن", "متفرقه", "غیره", "سایر", "عمومی", "نامشخص",
		"بدون دستگاه", "محوطه", "ساختمان", "کل مجموعه",
	}
	for _, word := range excluded {
		if strings.Contains(name, word) || strings.Contains(cod, word) {
			return false
		}
	}
	return true
}

func isDeviceInspectionEnabled(preventiveEnabled, predictiveEnabled bool) bool {
	return preventiveEnabled || predictiveEnabled
}

func calculateMaintenanceRecommendations(r *http.Request, db *sql.DB) ([]maintenanceRecommendation, error) {
	if err := ensureDeviceInspectionEligibility(r, db); err != nil {
		return nil, err
	}
	nowJ, ok := jalali.ParseJalaliDate(jalali.TodayString())
	if !ok {
		return nil, fmt.Errorf("invalid current Jalali date")
	}
	cutoff := nowJ.AddDate(-1, 0, 0)
	today := jalali.TodayString()

	devices, err := db.QueryContext(r.Context(), "SELECT cod,name,ISNULL(inspection_preventive_enabled,0),ISNULL(inspection_predictive_enabled,0) FROM dastgahjadid ORDER BY name")
	if err != nil {
		return nil, err
	}
	type device struct {
		cod, name                            string
		preventiveEnabled, predictiveEnabled bool
	}
	var all []device
	for devices.Next() {
		var d device
		if err := devices.Scan(&d.cod, &d.name, &d.preventiveEnabled, &d.predictiveEnabled); err != nil {
			devices.Close()
			return nil, err
		}
		all = append(all, d)
	}
	if err := devices.Err(); err != nil {
		devices.Close()
		return nil, err
	}
	devices.Close()

	results := make([]maintenanceRecommendation, 0, len(all))
	for _, d := range all {
		// Per-device opt-in is authoritative; name heuristics remain as a second
		// guard against generic locations such as production halls.
		if !isDeviceInspectionEnabled(d.preventiveEnabled, d.predictiveEnabled) || !isRecommendationMachine(d.cod, d.name) {
			continue
		}

		rows, err := db.QueryContext(r.Context(), "SELECT tarikhdarkhast FROM data WHERE codedastgah=@p1 AND ISNULL(etefaghi,0)=1", d.cod)
		if err != nil {
			return nil, err
		}
		var dates []time.Time
		for rows.Next() {
			var raw sql.NullString
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return nil, err
			}
			if parsed, ok := jalali.ParseJalaliDate(raw.String); ok {
				parsedDate := *parsed
				if !parsedDate.Before(cutoff) && !parsedDate.After(*nowJ) {
					dates = append(dates, parsedDate)
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })
		count := len(dates)
		avgDays := 180.0
		basis := "پیش‌فرض ۶ ماهه؛ در ۱۲ ماه اخیر خرابی ثبت نشده"
		if count > 0 {
			avgDays = 360.0 / float64(count)
			basis = "فاصله پیشنهادی بر اساس ۱۲ ماه تقسیم بر تعداد خرابی‌های ۱۲ ماه اخیر"
		}

		// Both visit categories share one recommendation and use the latest
		// recorded visit of either category as their common baseline.
		var lastInspection sql.NullString
		err = db.QueryRowContext(r.Context(), "SELECT TOP 1 tarikh FROM bazdid_pishgirane WHERE kod_dastgah=@p1 AND noe_bazdid IN (N'پیشگیرانه',N'پیش‌بینانه') AND ISNULL(tarikh,'')<>'' ORDER BY tarikh DESC,id DESC", d.cod).Scan(&lastInspection)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		base, baseLabel := "", ""
		if lastInspection.Valid {
			if _, ok := jalali.ParseJalaliDate(lastInspection.String); ok {
				base, baseLabel = lastInspection.String, "آخرین بازدید دوره‌ای"
			}
		}
			if base == "" && count > 0 {
				y, m, day := jalali.GregorianToJalali(dates[count-1].Year(), int(dates[count-1].Month()), dates[count-1].Day())
				base = fmt.Sprintf("%04d/%02d/%02d", y, m, day)
				baseLabel = "آخرین خرابی ثبت‌شده در ۱۲ ماه اخیر"
			}
			if base == "" {
				base = strings.Split(today, "/")[0] + "/01/01"
				baseLabel = "اول سال جاری؛ بدون بازدید یا خرابی قبلی"
			}
			baseDate, ok := jalali.ParseJalaliDate(base)
			if !ok {
				return nil, fmt.Errorf("invalid baseline date for device %s", d.cod)
			}
			recommended := baseDate.AddDate(0, 0, int(avgDays+0.5))
			ry, rm, rd := jalali.GregorianToJalali(recommended.Year(), int(recommended.Month()), recommended.Day())
			recommendedJ := fmt.Sprintf("%04d/%02d/%02d", ry, rm, rd)
			todayDate, _ := jalali.ParseJalaliDate(today)
			daysRemaining := int(recommended.Sub(*todayDate).Hours() / 24)
			urgency := "عادی"
			switch {
			case daysRemaining < 0:
				urgency = "عقب‌افتاده"
			case daysRemaining <= 14:
				urgency = "فوری (کمتر از دو هفته)"
			case daysRemaining <= 30:
				urgency = "نزدیک (کمتر از یک ماه)"
			}
			var avg any
			if count > 0 {
				avg = mathRoundRecommendation(avgDays)
			}
		results = append(results, maintenanceRecommendation{
				Cod: d.cod, Name: d.name, Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)", Basis: basis,
				BaselineLabel: baseLabel, BaselineDate: base, RecommendedDate: recommendedJ,
				Urgency: urgency, FailureCount: count, AverageInterval: avg, DaysRemaining: daysRemaining,
		})
	}
	urgencyOrder := map[string]int{"عقب‌افتاده": 0, "فوری (کمتر از دو هفته)": 1, "نزدیک (کمتر از یک ماه)": 2, "عادی": 3}
	sort.SliceStable(results, func(i, j int) bool {
		a, b := urgencyOrder[results[i].Urgency], urgencyOrder[results[j].Urgency]
		if a != b {
			return a < b
		}
		return results[i].DaysRemaining < results[j].DaysRemaining
	})
	return results, nil
}

func mathRoundRecommendation(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
