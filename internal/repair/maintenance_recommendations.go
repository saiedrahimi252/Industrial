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
	Cod                       string
	Name                      string
	Type                      string
	ComponentName             string
	ComponentID               int64
	Basis                     string
	BaselineLabel             string
	BaselineDate              string
	RecommendedDate           string
	Urgency                   string
	Trend                     string
	RiskLevel                 string
	FailureCount              int
	DaysRemaining             int
	BaseIntervalMonths        int
	RecommendedIntervalMonths int
	RecommendedIntervalDays   int
	Critical                  bool
	AverageInterval           any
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
	riskHigh, riskMedium, riskLow := 0, 0, 0
	for _, row := range results {
		switch row.RiskLevel {
		case "زیاد":
			riskHigh++
		case "متوسط":
			riskMedium++
		default:
			riskLow++
		}
	}
	web.Render(w, "maintenance_recommendations.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Today": jalali.TodayString(), "Rows": results,
		"RiskHigh": riskHigh, "RiskMedium": riskMedium, "RiskLow": riskLow,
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
	_ = cw.Write([]string{"کد دستگاه", "نام دستگاه", "مورد بازدید", "نوع بازدید", "فاصله پایه (ماه)", "فاصله پیشنهادی (روز)", "بحرانی", "تعداد خرابی در ۱۲ ماه اخیر", "میانگین فاصله خرابی (روز)", "روند خرابی", "سطح ریسک", "مبنای پیشنهاد", "تاریخ پیشنهادی بازدید بعدی", "روز باقی‌مانده", "وضعیت"})
	for _, x := range results {
		avg := "-"
		if x.AverageInterval != nil {
			avg = fmt.Sprint(x.AverageInterval)
		}
		criticalLabel := "خیر"
		if x.Critical {
			criticalLabel = "بله"
		}
		_ = cw.Write([]string{x.Cod, x.Name, x.ComponentName, x.Type, strconv.Itoa(x.BaseIntervalMonths), strconv.Itoa(x.RecommendedIntervalDays), criticalLabel, strconv.Itoa(x.FailureCount), avg, x.Trend, x.RiskLevel, x.Basis, x.RecommendedDate, strconv.Itoa(x.DaysRemaining), x.Urgency})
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
	if err := ensureDeviceComponents(r, db); err != nil {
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

		components, err := listDeviceComponents(r, db, d.cod)
		if err != nil {
			return nil, err
		}
		if len(components) > 0 {
			for _, component := range components {
				recommendation, err := calculateComponentMaintenanceRecommendation(r, db, d.cod, d.name, component, *nowJ, cutoff)
				if err != nil {
					return nil, err
				}
				results = append(results, recommendation)
			}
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
		avgDays, hasAverage, worsening := averageFailureIntervalDays(dates)
		recommendedDays := 180
		basis := "برنامه عادی ۶ ماهه؛ خرابی تکراری قابل محاسبه وجود ندارد"
		if hasAverage && avgDays < 180 {
			recommendedDays = max(7, int(avgDays+0.5))
			basis = "فاصله بازدید بر اساس میانگین فاصله خرابی‌های متوالی"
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
		if count > 0 && dates[count-1].After(*baseDate) {
			baseDate = &dates[count-1]
			y, m, day := jalali.GregorianToJalali(baseDate.Year(), int(baseDate.Month()), baseDate.Day())
			base = fmt.Sprintf("%04d/%02d/%02d", y, m, day)
			baseLabel = "آخرین خرابی ثبت‌شده"
		}
		recommended := baseDate.AddDate(0, 0, recommendedDays)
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
		if hasAverage {
			avg = mathRoundRecommendation(avgDays)
		}
		trend := "روند مشخص نیست"
		if hasAverage {
			trend = "پایدار"
			if worsening {
				trend = "بدترشونده"
			}
		}
		results = append(results, maintenanceRecommendation{
			Cod: d.cod, Name: d.name, ComponentName: "کل دستگاه", Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)", Basis: basis,
			BaseIntervalMonths: 6, RecommendedIntervalMonths: maxRecommendationMonths(float64(recommendedDays)), RecommendedIntervalDays: recommendedDays,
			BaselineLabel: baseLabel, BaselineDate: base, RecommendedDate: recommendedJ,
			Urgency: urgency, FailureCount: count, AverageInterval: avg, DaysRemaining: daysRemaining,
			Trend: trend, RiskLevel: recommendationRisk(count, false, worsening),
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
	if err := recordMaintenanceRecommendationHistory(r.Context(), db, results); err != nil {
		return nil, err
	}
	return results, nil
}

// averageFailureIntervalDays returns the mean gap between distinct consecutive failures.
func averageFailureIntervalDays(dates []time.Time) (float64, bool, bool) {
	if len(dates) < 2 {
		return 0, false, false
	}
	sorted := append([]time.Time(nil), dates...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	unique := sorted[:0]
	for _, date := range sorted {
		if len(unique) == 0 || !date.Equal(unique[len(unique)-1]) {
			unique = append(unique, date)
		}
	}
	if len(unique) < 2 {
		return 0, false, false
	}
	gaps := make([]float64, 0, len(unique)-1)
	sum := 0.0
	for i := 1; i < len(unique); i++ {
		gap := unique[i].Sub(unique[i-1]).Hours() / 24
		if gap <= 0 {
			continue
		}
		gaps = append(gaps, gap)
		sum += gap
	}
	if len(gaps) == 0 {
		return 0, false, false
	}
	worsening := len(gaps) >= 2
	for i := 1; i < len(gaps); i++ {
		if gaps[i] >= gaps[i-1] {
			worsening = false
			break
		}
	}
	return sum / float64(len(gaps)), true, worsening
}

func recommendationRisk(failureCount int, critical, worsening bool) string {
	if critical || worsening || failureCount >= 3 {
		return "زیاد"
	}
	if failureCount >= 2 {
		return "متوسط"
	}
	return "کم"
}

func mathRoundRecommendation(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func maxRecommendationMonths(days float64) int {
	months := int(days/30 + 0.5)
	if months < 1 {
		return 1
	}
	if months > 12 {
		return 12
	}
	return months
}

func adaptiveInspectionInterval(baseMonths, failureCount, healthyStreak int, critical bool) int {
	baseMonths = validComponentInterval(baseMonths)
	switch {
	case failureCount >= 4:
		return 1
	case failureCount >= 2:
		if baseMonths/3 < 1 {
			return 1
		}
		return baseMonths / 3
	case failureCount == 1:
		if baseMonths/2 < 1 {
			return 1
		}
		return baseMonths / 2
	case healthyStreak >= 1:
		// A healthy inspection closes the special failure cycle; return to the configured baseline.
		return baseMonths
	default:
		return baseMonths
	}
}

func calculateComponentMaintenanceRecommendation(r *http.Request, db *sql.DB, cod, deviceName string, component DeviceComponent, today, cutoff time.Time) (maintenanceRecommendation, error) {
	rows, err := db.QueryContext(r.Context(), "SELECT p.tarikh, ci.status FROM dbo.device_component_inspections ci INNER JOIN dbo.bazdid_pishgirane p ON p.id=ci.inspection_id WHERE ci.component_id=@p1 AND p.kod_dastgah=@p2 AND ISNULL(p.tarikh,'')<>'' ORDER BY p.id DESC, ci.id DESC", component.ID, cod)
	if err != nil {
		return maintenanceRecommendation{}, err
	}
	var lastDate time.Time
	lastDateText := ""
	lastInspectionStatus := ""
	failureDays := make(map[string]bool)
	healthyStreak := 0
	healthyStreakOpen := true
	for rows.Next() {
		var rawDate, rawStatus sql.NullString
		if err := rows.Scan(&rawDate, &rawStatus); err != nil {
			_ = rows.Close()
			return maintenanceRecommendation{}, err
		}
		status := strings.TrimSpace(rawStatus.String)
		if healthyStreakOpen {
			if status == "سالم" {
				healthyStreak++
			} else {
				healthyStreakOpen = false
			}
		}
		if parsed, ok := jalali.ParseJalaliDate(rawDate.String); ok {
			if lastDateText == "" {
				lastDate, lastDateText, lastInspectionStatus = *parsed, rawDate.String, status
			}
			if !parsed.Before(cutoff) && !parsed.After(today) && (strings.Contains(status, "تعمیر") || strings.Contains(status, "بحرانی") || strings.Contains(status, "خراب")) {
				failureDays[parsed.Format("2006-01-02")] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return maintenanceRecommendation{}, err
	}
	_ = rows.Close()

	// Also include historical repair requests that explicitly mention this checklist item.
	if strings.TrimSpace(component.Name) != "" {
		failureRows, queryErr := db.QueryContext(r.Context(), "SELECT tarikhdarkhast FROM dbo.data WHERE codedastgah=@p1 AND ISNULL(etefaghi,0)=1 AND (ISNULL(sharhenaghs,'') LIKE N'%'+@p2+N'%' OR ISNULL(sharhekareanjamshode,'') LIKE N'%'+@p2+N'%')", cod, component.Name)
		if queryErr != nil {
			return maintenanceRecommendation{}, queryErr
		}
		for failureRows.Next() {
			var rawDate sql.NullString
			if scanErr := failureRows.Scan(&rawDate); scanErr != nil {
				_ = failureRows.Close()
				return maintenanceRecommendation{}, scanErr
			}
			if parsed, ok := jalali.ParseJalaliDate(rawDate.String); ok && !parsed.Before(cutoff) && !parsed.After(today) {
				failureDays[parsed.Format("2006-01-02")] = true
			}
		}
		if queryErr = failureRows.Err(); queryErr != nil {
			_ = failureRows.Close()
			return maintenanceRecommendation{}, queryErr
		}
		_ = failureRows.Close()
	}
	var lastRepairDate time.Time
	if strings.TrimSpace(component.Name) != "" {
		var rawRepairDate sql.NullString
		repairErr := db.QueryRowContext(r.Context(), `SELECT TOP 1 tarikhend FROM dbo.data
			WHERE codedastgah=@p1 AND ISNULL(etefaghi,0)=1
			AND (ISNULL(sharhenaghs,'') LIKE N'%'+@p2+N'%' OR ISNULL(sharhekareanjamshode,'') LIKE N'%'+@p2+N'%')
			AND ISNULL(tarikhend,'')<>'' AND (ISNULL(is_completed,0)=1 OR ISNULL(status,'')=N'completed')
			ORDER BY id DESC`, cod, component.Name).Scan(&rawRepairDate)
		if repairErr != nil && repairErr != sql.ErrNoRows {
			return maintenanceRecommendation{}, repairErr
		}
		if rawRepairDate.Valid {
			if parsed, ok := jalali.ParseJalaliDate(rawRepairDate.String); ok && !parsed.After(today) {
				lastRepairDate = *parsed
			}
		}
	}

	// A healthy inspection closes the previous failure cycle. Only failures after
	// that inspection can trigger another special visit for this component.
	if lastInspectionStatus == "سالم" && !lastDate.IsZero() {
		for key := range failureDays {
			parsed, parseErr := time.Parse("2006-01-02", key)
			if parseErr == nil && !parsed.After(lastDate) {
				delete(failureDays, key)
			}
		}
	}
	failureDates := make([]time.Time, 0, len(failureDays))
	for key := range failureDays {
		if parsed, parseErr := time.Parse("2006-01-02", key); parseErr == nil {
			failureDates = append(failureDates, parsed)
		}
	}
	sort.Slice(failureDates, func(i, j int) bool { return failureDates[i].Before(failureDates[j]) })
	failureCount := len(failureDates)
	avgDays, hasAverage, worsening := averageFailureIntervalDays(failureDates)

	baseLabel := "تاریخ امروز؛ هنوز برای این مورد بازدید ثبت نشده"
	baseDate := today
	if lastDateText != "" {
		baseDate = lastDate
		baseLabel = "آخرین بازدید ثبت‌شده همین مورد"
	} else {
		var lastDeviceVisit sql.NullString
		err := db.QueryRowContext(r.Context(), "SELECT TOP 1 tarikh FROM dbo.bazdid_pishgirane WHERE kod_dastgah=@p1 AND noe_bazdid IN (N'پیشگیرانه',N'پیش‌بینانه') AND ISNULL(tarikh,'')<>'' ORDER BY tarikh DESC,id DESC", cod).Scan(&lastDeviceVisit)
		if err != nil && err != sql.ErrNoRows {
			return maintenanceRecommendation{}, err
		}
		if lastDeviceVisit.Valid {
			if parsed, ok := jalali.ParseJalaliDate(lastDeviceVisit.String); ok {
				baseDate = *parsed
				baseLabel = "آخرین بازدید دستگاه؛ این مورد هنوز جداگانه ثبت نشده"
			}
		}
	}

	repairUsed := !lastRepairDate.IsZero() && lastRepairDate.After(baseDate)
	if repairUsed {
		baseDate = lastRepairDate
		baseLabel = "آخرین تعمیر مرتبط؛ جلوگیری از بازدید تکراری"
	}
	repairFailed := !lastRepairDate.IsZero() && len(failureDates) > 0 && failureDates[len(failureDates)-1].After(lastRepairDate)

	baseMonths := validComponentInterval(component.IntervalMonths)
	recommendedMonths := adaptiveInspectionInterval(baseMonths, failureCount, healthyStreak, component.Critical)
	if hasAverage && avgDays >= float64(baseMonths*30) {
		recommendedMonths = baseMonths
	}
	recommendedDays := recommendedMonths * 30
	if hasAverage && avgDays < float64(baseMonths*30) {
		recommendedDays = max(7, int(avgDays+0.5))
		if len(failureDates) > 0 && failureDates[len(failureDates)-1].After(baseDate) {
			baseDate = failureDates[len(failureDates)-1]
			baseLabel = "آخرین خرابی تکراری همین قطعه"
		}
	}
	recommended := baseDate.AddDate(0, 0, recommendedDays)
	if !hasAverage || avgDays >= float64(baseMonths*30) {
		recommended = baseDate.AddDate(0, recommendedMonths, 0)
		recommendedDays = int(recommended.Sub(baseDate).Hours() / 24)
	}
	ry, rm, rd := jalali.GregorianToJalali(recommended.Year(), int(recommended.Month()), recommended.Day())
	recommendedJ := fmt.Sprintf("%04d/%02d/%02d", ry, rm, rd)
	daysRemaining := int(recommended.Sub(today).Hours() / 24)
	urgency := "عادی"
	switch {
	case daysRemaining < 0:
		urgency = "عقب‌افتاده"
	case daysRemaining <= 14:
		urgency = "فوری (کمتر از دو هفته)"
	case daysRemaining <= 30:
		urgency = "نزدیک (کمتر از یک ماه)"
	}
	basis := fmt.Sprintf("فاصله پایه %d ماه", baseMonths)
	if failureCount > 0 {
		basis += fmt.Sprintf("؛ %d خرابی مرتبط در ۱۲ ماه اخیر", failureCount)
	}
	if hasAverage && avgDays < float64(baseMonths*30) {
		basis += fmt.Sprintf("؛ میانگین فاصله خرابی %.1f روز", avgDays)
	}
	if healthyStreak >= 1 && failureCount == 0 {
		basis += "؛ بازدید سالم، بازگشت به برنامه عادی"
	}
	if repairUsed {
		basis += "؛ تعمیر اخیر به‌عنوان مبنای زمان‌بندی لحاظ شد"
	}
	if repairFailed {
		basis += "؛ خرابی پس از تعمیر دوباره تکرار شده"
	}
	if component.Critical {
		basis += "؛ مورد بحرانی، افزایش خودکار غیرفعال"
	}
	by, bm, bd := jalali.GregorianToJalali(baseDate.Year(), int(baseDate.Month()), baseDate.Day())
	baselineJ := fmt.Sprintf("%04d/%02d/%02d", by, bm, bd)
	avgValue := any(nil)
	if hasAverage {
		avgValue = mathRoundRecommendation(avgDays)
	}
	trend := "روند مشخص نیست"
	if hasAverage {
		trend = "پایدار"
		if worsening {
			trend = "رو به افزایش"
		}
	}
	return maintenanceRecommendation{
		Cod: cod, Name: deviceName, ComponentName: component.Name, ComponentID: component.ID, Type: component.InspectionType,
		Basis: basis, BaselineLabel: baseLabel, BaselineDate: baselineJ,
		RecommendedDate: recommendedJ, Urgency: urgency, FailureCount: failureCount,
		DaysRemaining: daysRemaining, BaseIntervalMonths: baseMonths,
		RecommendedIntervalMonths: maxRecommendationMonths(float64(recommendedDays)), RecommendedIntervalDays: recommendedDays,
		Critical: component.Critical, AverageInterval: avgValue, Trend: trend,
		RiskLevel: func() string {
			if repairFailed {
				return "زیاد"
			}
			return recommendationRisk(failureCount, component.Critical, worsening)
		}(),
	}, nil
}
