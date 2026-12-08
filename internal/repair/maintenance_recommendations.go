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
	Cod, Name, Type, ComponentName, Basis, BaselineLabel, BaselineDate, RecommendedDate, Urgency        string
	FailureCount, DaysRemaining, BaseIntervalMonths, RecommendedIntervalMonths, RecommendedIntervalDays int
	RecommendedIntervalText                                                                             string
	ComponentID                                                                                         int64
	ComponentIDs                                                                                        []int64
	ComponentIDsCSV                                                                                     string
	ComponentCount                                                                                      int
	Critical                                                                                            bool
	AverageInterval                                                                                     any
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
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Today": jalali.TodayString(), "Rows": groupMaintenanceRecommendations(results),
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
	_ = cw.Write([]string{"کد دستگاه", "نام دستگاه", "مورد بازدید", "نوع بازدید", "فاصله پایه (ماه)", "فاصله پیشنهادی", "بحرانی", "تعداد خرابی در ۱۲ ماه اخیر", "میانگین فاصله خرابی (روز)", "تاریخ پیشنهادی بازدید بعدی", "روز باقی‌مانده", "وضعیت"})
	for _, x := range results {
		avg := "-"
		if x.AverageInterval != nil {
			avg = fmt.Sprint(x.AverageInterval)
		}
		criticalLabel := "خیر"
		if x.Critical {
			criticalLabel = "بله"
		}
		intervalText := x.RecommendedIntervalText
		if intervalText == "" {
			intervalText = fmt.Sprintf("%d ماه", x.RecommendedIntervalMonths)
		}
		_ = cw.Write([]string{x.Cod, x.Name, x.ComponentName, x.Type, strconv.Itoa(x.BaseIntervalMonths), intervalText, criticalLabel, strconv.Itoa(x.FailureCount), avg, x.RecommendedDate, strconv.Itoa(x.DaysRemaining), x.Urgency})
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

func jalaliDateString(date time.Time) string {
	y, m, d := jalali.GregorianToJalali(date.Year(), int(date.Month()), date.Day())
	return fmt.Sprintf("%04d/%02d/%02d", y, m, d)
}

type recommendationFailureOccurrence struct {
	Date        time.Time
	Description string
}

type recommendationFailureCluster struct {
	Description string
	Dates       []time.Time
}

type repeatedFailurePattern struct {
	Count       int
	AverageDays int
	Latest      time.Time
}

// repeatedFailurePatternFor applies the same 72% description similarity threshold
// used by duplicateRecent when identifying recurring breakdowns.
func repeatedFailurePatternFor(events []recommendationFailureOccurrence) (repeatedFailurePattern, bool) {
	sort.Slice(events, func(i, j int) bool { return events[i].Date.Before(events[j].Date) })
	clusters := make([]recommendationFailureCluster, 0)
	for _, event := range events {
		description := strings.TrimSpace(event.Description)
		if description == "" {
			continue
		}
		clusterIndex := -1
		bestSimilarity := 0.0
		for i := range clusters {
			score := similarity(description, clusters[i].Description)
			if score >= 0.72 && score > bestSimilarity {
				clusterIndex, bestSimilarity = i, score
			}
		}
		if clusterIndex < 0 {
			clusters = append(clusters, recommendationFailureCluster{Description: description, Dates: []time.Time{event.Date}})
			continue
		}
		clusters[clusterIndex].Dates = append(clusters[clusterIndex].Dates, event.Date)
	}
	var best repeatedFailurePattern
	found := false
	for _, cluster := range clusters {
		sort.Slice(cluster.Dates, func(i, j int) bool { return cluster.Dates[i].Before(cluster.Dates[j]) })
		unique := make([]time.Time, 0, len(cluster.Dates))
		for _, date := range cluster.Dates {
			if len(unique) == 0 || !date.Equal(unique[len(unique)-1]) {
				unique = append(unique, date)
			}
		}
		if len(unique) < 2 {
			continue
		}
		totalDays := 0
		for i := 1; i < len(unique); i++ {
			totalDays += int(unique[i].Sub(unique[i-1]).Hours() / 24)
		}
		average := int(float64(totalDays)/float64(len(unique)-1) + 0.5)
		candidate := repeatedFailurePattern{Count: len(unique), AverageDays: average, Latest: unique[len(unique)-1]}
		if !found || candidate.Count > best.Count || (candidate.Count == best.Count && candidate.Latest.After(best.Latest)) {
			best, found = candidate, true
		}
	}
	return best, found
}

func recommendationNextDate(base time.Time, baseMonths, repeatedDays int) (time.Time, int) {
	baseMonths = validComponentInterval(baseMonths)
	baseDate := base.AddDate(0, baseMonths, 0)
	baseDays := int(baseDate.Sub(base).Hours() / 24)
	if repeatedDays > 0 && repeatedDays < baseDays {
		return base.AddDate(0, 0, repeatedDays), repeatedDays
	}
	return baseDate, baseDays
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

		rows, err := db.QueryContext(r.Context(), "SELECT tarikhdarkhast, sharhenaghs FROM data WHERE codedastgah=@p1 AND ISNULL(etefaghi,0)=1", d.cod)
		if err != nil {
			return nil, err
		}
		var dates []time.Time
		var failureEvents []recommendationFailureOccurrence
		for rows.Next() {
			var rawDate, rawDescription sql.NullString
			if err := rows.Scan(&rawDate, &rawDescription); err != nil {
				rows.Close()
				return nil, err
			}
			if parsed, ok := jalali.ParseJalaliDate(rawDate.String); ok {
				parsedDate := *parsed
				if !parsedDate.Before(cutoff) && !parsedDate.After(*nowJ) {
					dates = append(dates, parsedDate)
					if strings.TrimSpace(rawDescription.String) != "" {
						failureEvents = append(failureEvents, recommendationFailureOccurrence{Date: parsedDate, Description: rawDescription.String})
					}
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })
		uniqueDates := make([]time.Time, 0, len(dates))
		for _, date := range dates {
			if len(uniqueDates) == 0 || !date.Equal(uniqueDates[len(uniqueDates)-1]) {
				uniqueDates = append(uniqueDates, date)
			}
		}
		pattern, hasRepeatedFailure := repeatedFailurePatternFor(failureEvents)
		var lastInspection sql.NullString
		err = db.QueryRowContext(r.Context(), "SELECT TOP 1 tarikh FROM bazdid_pishgirane WHERE kod_dastgah=@p1 AND noe_bazdid IN (N'پیشگیرانه',N'پیش‌بینانه') AND ISNULL(tarikh,'')<>'' ORDER BY tarikh DESC,id DESC", d.cod).Scan(&lastInspection)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		baseDate := *nowJ
		baseLabel := "تاریخ امروز؛ هنوز بازدید ثبت نشده"
		if lastInspection.Valid {
			if parsed, ok := jalali.ParseJalaliDate(lastInspection.String); ok {
				baseDate = *parsed
				baseLabel = "آخرین بازدید دوره‌ای"
			}
		} else if len(uniqueDates) > 0 {
			baseDate = uniqueDates[len(uniqueDates)-1]
			baseLabel = "آخرین خرابی ثبت‌شده"
		}
		baseMonths := 6
		repeatedDays := 0
		var average any
		basis := "فاصله پایه ۶ ماه؛ سابقه خرابی مشابهِ تکرارشونده کافی نیست"
		if hasRepeatedFailure {
			repeatedDays = pattern.AverageDays
			baseDate = pattern.Latest
			baseLabel = "آخرین وقوع خرابی تکراری همین دستگاه"
			average = pattern.AverageDays
			basis = fmt.Sprintf("خرابی مشابه %d بار تکرار شده؛ میانگین فاصله وقوع %d روز", pattern.Count, pattern.AverageDays)
		}
		recommended, intervalDays := recommendationNextDate(baseDate, baseMonths, repeatedDays)
		intervalText := fmt.Sprintf("%d ماه", baseMonths)
		if hasRepeatedFailure && intervalDays < baseMonths*30 {
			intervalText = fmt.Sprintf("%d روز", intervalDays)
		}
		recommendedJ := jalaliDateString(recommended)
		daysRemaining := int(recommended.Sub(*nowJ).Hours() / 24)
		urgency := "عادی"
		switch {
		case daysRemaining < 0:
			urgency = "عقب‌افتاده"
		case daysRemaining <= 14:
			urgency = "فوری (کمتر از دو هفته)"
		case daysRemaining <= 30:
			urgency = "نزدیک (کمتر از یک ماه)"
		}
		results = append(results, maintenanceRecommendation{
			Cod: d.cod, Name: d.name, ComponentName: "کل دستگاه", Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)", Basis: basis,
			BaseIntervalMonths: baseMonths, RecommendedIntervalMonths: maxRecommendationMonths(float64(intervalDays)),
			RecommendedIntervalDays: intervalDays, RecommendedIntervalText: intervalText,
			BaselineLabel: baseLabel, BaselineDate: jalaliDateString(baseDate), RecommendedDate: recommendedJ,
			Urgency: urgency, FailureCount: len(uniqueDates), AverageInterval: average, DaysRemaining: daysRemaining,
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

func groupMaintenanceRecommendations(items []maintenanceRecommendation) []maintenanceRecommendation {
	type groupKey struct {
		cod, inspectionType, recommendedDate string
		recommendedInterval                  int
		recommendedIntervalDays              int
	}
	groups := make([]maintenanceRecommendation, 0, len(items))
	indexByKey := make(map[groupKey]int)
	for _, item := range items {
		// Whole-device recommendations have no component ID and remain separate.
		if item.ComponentID <= 0 {
			groups = append(groups, item)
			continue
		}
		key := groupKey{
			cod: item.Cod, inspectionType: item.Type,
			recommendedDate:         item.RecommendedDate,
			recommendedInterval:     item.RecommendedIntervalMonths,
			recommendedIntervalDays: item.RecommendedIntervalDays,
		}
		index, exists := indexByKey[key]
		if !exists {
			item.ComponentIDs = []int64{item.ComponentID}
			item.ComponentCount = 1
			indexByKey[key] = len(groups)
			groups = append(groups, item)
			continue
		}
		group := &groups[index]
		group.ComponentIDs = append(group.ComponentIDs, item.ComponentID)
		group.ComponentCount++
		group.ComponentName += "، " + item.ComponentName
	}
	for i := range groups {
		if len(groups[i].ComponentIDs) == 0 {
			continue
		}
		ids := make([]string, 0, len(groups[i].ComponentIDs))
		for _, id := range groups[i].ComponentIDs {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		groups[i].ComponentIDsCSV = strings.Join(ids, ",")
	}
	return groups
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
	case healthyStreak >= 2 && !critical:
		if baseMonths*2 > 12 {
			return 12
		}
		return baseMonths * 2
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
				lastDate, lastDateText = *parsed, rawDate.String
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

	// Keep repair history tied to this checklist component, then cluster its
	// fault descriptions with the same similarity rule as duplicateRecent.
	var failureEvents []recommendationFailureOccurrence
	if strings.TrimSpace(component.Name) != "" {
		failureRows, queryErr := db.QueryContext(r.Context(), "SELECT tarikhdarkhast, sharhenaghs FROM dbo.data WHERE codedastgah=@p1 AND ISNULL(etefaghi,0)=1 AND (ISNULL(sharhenaghs,'') LIKE N'%'+@p2+N'%' OR ISNULL(sharhekareanjamshode,'') LIKE N'%'+@p2+N'%')", cod, component.Name)
		if queryErr != nil {
			return maintenanceRecommendation{}, queryErr
		}
		for failureRows.Next() {
			var rawDate, rawDescription sql.NullString
			if scanErr := failureRows.Scan(&rawDate, &rawDescription); scanErr != nil {
				_ = failureRows.Close()
				return maintenanceRecommendation{}, scanErr
			}
			if parsed, ok := jalali.ParseJalaliDate(rawDate.String); ok && !parsed.Before(cutoff) && !parsed.After(today) {
				failureDays[parsed.Format("2006-01-02")] = true
				if strings.TrimSpace(rawDescription.String) != "" {
					failureEvents = append(failureEvents, recommendationFailureOccurrence{Date: *parsed, Description: rawDescription.String})
				}
			}
		}
		if queryErr = failureRows.Err(); queryErr != nil {
			_ = failureRows.Close()
			return maintenanceRecommendation{}, queryErr
		}
		_ = failureRows.Close()
	}
	failureCount := len(failureDays)
	pattern, hasRepeatedFailure := repeatedFailurePatternFor(failureEvents)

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
	baseMonths := validComponentInterval(component.IntervalMonths)
	repeatedDays := 0
	if hasRepeatedFailure {
		repeatedDays = pattern.AverageDays
		baseDate = pattern.Latest
		baseLabel = "آخرین وقوع خرابی تکراری همین مورد"
	}
	recommended, intervalDays := recommendationNextDate(baseDate, baseMonths, repeatedDays)
	recommendedJ := jalaliDateString(recommended)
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
	intervalText := fmt.Sprintf("%d ماه", baseMonths)
	basis := fmt.Sprintf("فاصله پایه %d ماه؛ سابقه خرابی مشابهِ تکرارشونده کافی نیست", baseMonths)
	var avg any
	if hasRepeatedFailure {
		intervalText = fmt.Sprintf("%d روز", intervalDays)
		basis = fmt.Sprintf("خرابی مشابه %d بار تکرار شده؛ میانگین فاصله وقوع %d روز", pattern.Count, pattern.AverageDays)
		avg = pattern.AverageDays
	}
	if healthyStreak >= 2 && !component.Critical && !hasRepeatedFailure {
		basis += "؛ فاصله پایه حفظ شده و سابقه سالم ثبت شده است"
	}
	if component.Critical {
		basis += "؛ مورد بحرانی"
	}
	return maintenanceRecommendation{
		Cod: cod, Name: deviceName, ComponentID: component.ID, ComponentName: component.Name, Type: component.InspectionType,
		Basis: basis, BaselineLabel: baseLabel, BaselineDate: jalaliDateString(baseDate),
		RecommendedDate: recommendedJ, Urgency: urgency, FailureCount: failureCount,
		DaysRemaining: daysRemaining, BaseIntervalMonths: baseMonths,
		RecommendedIntervalMonths: maxRecommendationMonths(float64(intervalDays)),
		RecommendedIntervalDays:   intervalDays, RecommendedIntervalText: intervalText,
		Critical: component.Critical, AverageInterval: avg,
	}, nil
}
