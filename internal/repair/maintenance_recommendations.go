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
	Cod, Name, Basis, BaselineLabel, BaselineDate, RecommendedDate, Urgency string
	FailureCount, DaysRemaining                                             int
	AverageInterval                                                         any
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
	_ = cw.Write([]string{"کد دستگاه", "نام دستگاه", "تعداد خرابی در ۱۲ ماه اخیر", "میانگین فاصله خرابی (روز)", "مبنای محاسبه", "مبنای شروع", "تاریخ مبنا", "تاریخ پیشنهادی بازدید بعدی", "روز باقی‌مانده", "وضعیت"})
	for _, x := range results {
		avg := "-"
		if x.AverageInterval != nil {
			avg = fmt.Sprint(x.AverageInterval)
		}
		_ = cw.Write([]string{x.Cod, x.Name, strconv.Itoa(x.FailureCount), avg, x.Basis, x.BaselineLabel, x.BaselineDate, x.RecommendedDate, strconv.Itoa(x.DaysRemaining), x.Urgency})
	}
	cw.Flush()
}

func calculateMaintenanceRecommendations(r *http.Request, db *sql.DB) ([]maintenanceRecommendation, error) {
	nowJ, ok := jalali.ParseJalaliDate(jalali.TodayString())
	if !ok {
		return nil, fmt.Errorf("invalid current Jalali date")
	}
	cutoff := nowJ.AddDate(-1, 0, 0)
	cy, cm, cd := jalali.GregorianToJalali(cutoff.Year(), int(cutoff.Month()), cutoff.Day())
	cutoffJ := fmt.Sprintf("%04d/%02d/%02d", cy, cm, cd)
	today := jalali.TodayString()

	devices, err := db.QueryContext(r.Context(), "SELECT cod,name FROM dastgahjadid ORDER BY name")
	if err != nil {
		return nil, err
	}
	type device struct{ cod, name string }
	var all []device
	for devices.Next() {
		var d device
		if err := devices.Scan(&d.cod, &d.name); err != nil {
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
		rows, err := db.QueryContext(r.Context(), "SELECT tarikhdarkhast FROM data WHERE codedastgah=@p1 AND ISNULL(etefaghi,0)=1 AND tarikhdarkhast>=@p2 AND tarikhdarkhast<=@p3 ORDER BY tarikhdarkhast", d.cod, cutoffJ, today)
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
				dates = append(dates, *parsed)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		count := len(dates)
		avgDays := 180.0
		basis := "پیش‌فرض ۶ ماهه؛ داده کافی در ۱۲ ماه اخیر نیست"
		if count >= 2 {
			avgDays = float64(dates[count-1].Sub(dates[0]).Hours()/24) / float64(count-1)
			if avgDays <= 0 {
				avgDays = 180
				basis = "پیش‌فرض ۶ ماهه؛ تاریخ خرابی‌ها فاصله معتبر ندارد"
			} else {
				basis = "محاسبه‌شده از خرابی‌های ۱۲ ماه اخیر"
			}
		}

		var lastPreventive sql.NullString
		err = db.QueryRowContext(r.Context(), "SELECT TOP 1 tarikh FROM bazdid_pishgirane WHERE kod_dastgah=@p1 AND ISNULL(tarikh,'')<>'' ORDER BY tarikh DESC", d.cod).Scan(&lastPreventive)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		base := ""
		baseLabel := ""
		factor := 0.7
		if count < 2 {
			factor = 1
			if lastPreventive.Valid {
				if _, ok := jalali.ParseJalaliDate(lastPreventive.String); ok {
					base, baseLabel = lastPreventive.String, "آخرین بازدید ثبت‌شده؛ مبنای پیش‌فرض"
				}
			}
			if base == "" {
				base = strings.Split(today, "/")[0] + "/01/01"
				baseLabel = "اول سال جاری؛ بدون بازدید قبلی"
			}
		} else if lastPreventive.Valid {
			if _, ok := jalali.ParseJalaliDate(lastPreventive.String); ok {
				base, baseLabel = lastPreventive.String, "آخرین بازدید پیشگیرانه"
			}
		}
		if base == "" && count > 0 {
			y, m, day := jalali.GregorianToJalali(dates[count-1].Year(), int(dates[count-1].Month()), dates[count-1].Day())
			base = fmt.Sprintf("%04d/%02d/%02d", y, m, day)
			baseLabel = "آخرین خرابی ثبت‌شده در ۱۲ ماه اخیر"
		}
		baseDate, ok := jalali.ParseJalaliDate(base)
		if !ok {
			return nil, fmt.Errorf("invalid baseline date for device %s", d.cod)
		}
		recommended := baseDate.AddDate(0, 0, int(avgDays*factor+0.5))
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
		if count >= 2 && basis == "محاسبه‌شده از خرابی‌های ۱۲ ماه اخیر" {
			avg = mathRoundRecommendation(avgDays)
		}
		results = append(results, maintenanceRecommendation{Cod: d.cod, Name: d.name, Basis: basis, BaselineLabel: baseLabel, BaselineDate: base, RecommendedDate: recommendedJ, Urgency: urgency, FailureCount: count, AverageInterval: avg, DaysRemaining: daysRemaining})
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
