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
	Cod, Name, Type, ComponentName, Basis, BaselineLabel, BaselineDate, RecommendedDate, Urgency, Discipline string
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
	_ = cw.Write([]string{"کد دستگاه", "نام دستگاه", "گروه تخصصی", "مورد بازدید", "نوع بازدید", "فاصله پایه (ماه)", "فاصله پیشنهادی", "بحرانی", "تعداد خرابی در ۱۲ ماه اخیر", "میانگین فاصله خرابی (روز)", "تاریخ پیشنهادی بازدید بعدی", "روز باقی‌مانده", "وضعیت"})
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
		_ = cw.Write([]string{x.Cod, x.Name, x.Discipline, x.ComponentName, x.Type, strconv.Itoa(x.BaseIntervalMonths), intervalText, criticalLabel, strconv.Itoa(x.FailureCount), avg, x.RecommendedDate, strconv.Itoa(x.DaysRemaining), x.Urgency})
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


// classifyInspectionDiscipline assigns a fault/component to one maintenance group.
// Mixed or weak evidence is deliberately kept in the separate unknown group.
func classifyInspectionDiscipline(value string) string {
	v := norm(value)
	electrical := []string{"برق", "برقی", "تابلو", "سیم کشی", "سیمکشی", "کابل", "فیوز", "کنتاکتور", "رله", "plc", "پی ال سی", "سنسور", "میکروسوئیچ", "لیمیت سوئیچ", "انکودر", "درایو", "اینورتر", "برد کنترل", "منبع تغذیه", "اتصالات برق", "مدار فرمان", "مدار قدرت", "سروو"}
	mechanical := []string{"بلبرینگ", "بیرینگ", "یاتاقان", "اسپیندل", "گیربکس", "کوپلینگ", "تسمه", "زنجیر", "هیدرولیک", "پنوماتیک", "پمپ", "روغن", "نشتی", "ریل", "بال اسکرو", "پیچ", "مهره", "شفت", "چرخدنده", "چرخ دنده", "کلاچ", "ترمز مکانیکی", "گریس", "روانکاری", "فک", "گیره", "بدنه", "لقی", "لرزش مکانیکی"}
	hasAny := func(words []string) bool {
		for _, word := range words {
			if strings.Contains(v, norm(word)) { return true }
		}
		return false
	}
	e, m := hasAny(electrical), hasAny(mechanical)
	if e && !m { return "برق" }
	if m && !e { return "مکانیک" }
	return "نامشخص"
}

type recommendationFailureOccurrence struct {
	Date        time.Time
	Description string
	Discipline  string
}

type recommendationFailureCluster struct {
	Description string
	Dates       []time.Time
}

type repeatedFailurePattern struct {
	Description string
	Discipline  string
	Count       int
	AverageDays int
	Latest      time.Time
}

func failureDescriptionKey(description string) string {
	value := norm(description)
	value = strings.NewReplacer(
		"آبصابون", "آب صابون",
		"ابصابون", "آب صابون",
		"اب صابون", "آب صابون",
	).Replace(value)

	has := func(words ...string) bool {
		for _, word := range words {
			if !strings.Contains(value, word) {
				return false
			}
		}
		return true
	}
	if has("سنسور") && (strings.Contains(value, "چنگک") || strings.Contains(value, "ابزار گیر") || strings.Contains(value, "ابزارگیر")) {
		return "سنسور چنگک ابزارگیر"
	}
	if strings.Contains(value, "آب صابون") || strings.Contains(value, "کولانت") || has("مایع", "خنک کاری") {
		return "سیستم آب صابون"
	}
	if strings.Contains(value, "تعویض ابزار") || has("چنگک", "ابزار") {
		return "سیستم تعویض ابزار"
	}
	if strings.Contains(value, "هیدرولیک") {
		return "سیستم هیدرولیک"
	}
	return ""
}

// failureDescriptionSimilarity canonicalizes known subsystem aliases first, then
// applies fuzzy matching after removing generic words that add no fault identity.
func failureDescriptionSimilarity(a, b string) float64 {
	keyA, keyB := failureDescriptionKey(a), failureDescriptionKey(b)
	if keyA != "" || keyB != "" {
		if keyA != "" && keyA == keyB {
			return 1
		}
		return 0
	}
	stripGeneric := func(value string) string {
		value = norm(value)
		stop := map[string]bool{
			"خرابی": true, "خراب": true, "دستگاه": true, "سیستم": true,
			"مشکل": true, "شده": true, "شد": true, "گردید": true,
			"قطع": true, "نشدن": true, "عدم": true, "عملکرد": true,
			"کارکرد": true, "بررسی": true, "و": true, "در": true,
			"از": true, "به": true, "برای": true, "قسمت": true, "بخش": true,
		}
		words := strings.Fields(value)
		kept := words[:0]
		for _, word := range words {
			if !stop[word] {
				kept = append(kept, word)
			}
		}
		return strings.Join(kept, " ")
	}
	cleanA, cleanB := stripGeneric(a), stripGeneric(b)
	if cleanA == "" || cleanB == "" {
		return 0
	}
	return similarity(cleanA, cleanB)
}

// repeatedFailurePatternsFor keeps every independent recurring-failure cluster.
// Known subsystem aliases are checked before the normalized fuzzy-match fallback.
func repeatedFailurePatternsFor(events []recommendationFailureOccurrence) []repeatedFailurePattern {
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
			score := failureDescriptionSimilarity(description, clusters[i].Description)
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
	patterns := make([]repeatedFailurePattern, 0, len(clusters))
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
		patterns = append(patterns, repeatedFailurePattern{
			Description: cluster.Description, Count: len(unique), AverageDays: average, Latest: unique[len(unique)-1],
		})
	}
	sort.Slice(patterns, func(i, j int) bool { return patterns[i].Latest.After(patterns[j].Latest) })
	return patterns
}

// repeatedFailurePatternFor remains as a focused helper for existing tests and callers.
func repeatedFailurePatternFor(events []recommendationFailureOccurrence) (repeatedFailurePattern, bool) {
	patterns := repeatedFailurePatternsFor(events)
	if len(patterns) == 0 {
		return repeatedFailurePattern{}, false
	}
	best := patterns[0]
	for _, pattern := range patterns[1:] {
		if pattern.Count > best.Count || (pattern.Count == best.Count && pattern.Latest.After(best.Latest)) {
			best = pattern
		}
	}
	return best, true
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

func recommendationUrgency(daysRemaining int) string {
	switch {
	case daysRemaining < 0:
		return "عقب‌افتاده"
	case daysRemaining <= 14:
		return "فوری (کمتر از دو هفته)"
	case daysRemaining <= 30:
		return "نزدیک (کمتر از یک ماه)"
	default:
		return "عادی"
	}
}

func calculateMaintenanceRecommendations(r *http.Request, db *sql.DB) ([]maintenanceRecommendation, error) {
	if err := ensureInspectionScheduleSchema(r.Context(), db); err != nil {
		return nil, fmt.Errorf("ensure inspection schedule schema: %w", err)
	}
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

		// Read unexpected breakdown requests once per device. Recurring clusters
		// are independent rows and never alter checklist-component base intervals.
		failureRows, err := db.QueryContext(r.Context(), "SELECT tarikhdarkhast, sharhenaghs FROM dbo.data WHERE codedastgah=@p1 AND (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1)", d.cod)
		if err != nil {
			return nil, err
		}
		var failureEvents []recommendationFailureOccurrence
		var failureDates []time.Time
		for failureRows.Next() {
			var rawDate, rawDescription sql.NullString
			if err := failureRows.Scan(&rawDate, &rawDescription); err != nil {
				_ = failureRows.Close()
				return nil, err
			}
			parsed, valid := jalali.ParseJalaliDate(rawDate.String)
			if !valid || parsed.Before(cutoff) || parsed.After(*nowJ) {
				continue
			}
			failureDates = append(failureDates, *parsed)
			if strings.TrimSpace(rawDescription.String) != "" {
				failureEvents = append(failureEvents, recommendationFailureOccurrence{Date: *parsed, Description: rawDescription.String, Discipline: classifyInspectionDiscipline(rawDescription.String)})
			}
		}
		if err := failureRows.Err(); err != nil {
			_ = failureRows.Close()
			return nil, err
		}
		_ = failureRows.Close()
		sort.Slice(failureDates, func(i, j int) bool { return failureDates[i].Before(failureDates[j]) })
		uniqueFailureDates := make([]time.Time, 0, len(failureDates))
		for _, date := range failureDates {
			if len(uniqueFailureDates) == 0 || !date.Equal(uniqueFailureDates[len(uniqueFailureDates)-1]) {
				uniqueFailureDates = append(uniqueFailureDates, date)
			}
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
		} else {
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
			}
			for _, discipline := range []string{"برق", "مکانیک", "نامشخص"} {
				groupBaseDate, err := inspectionDisciplineBaseline(r.Context(), db, d.cod, discipline, baseDate)
				if err != nil {
					return nil, fmt.Errorf("read %s inspection baseline for device %s: %w", discipline, d.cod, err)
				}
				groupBaseLabel := baseLabel
				if !groupBaseDate.Equal(baseDate) {
					groupBaseLabel = "آخرین بازدید همین گروه تخصصی"
				}
				recommended, intervalDays := recommendationNextDate(groupBaseDate, 6, 0)
				daysRemaining := int(recommended.Sub(*nowJ).Hours() / 24)
				groupFailureDates := make(map[string]bool)
				for _, event := range failureEvents {
					if event.Discipline == discipline {
						groupFailureDates[event.Date.Format("2006-01-02")] = true
					}
				}
				results = append(results, maintenanceRecommendation{
					Cod: d.cod, Name: d.name, ComponentName: "بازدید گروه " + discipline, Discipline: discipline,
					Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)", Basis: "فاصله پایه ۶ ماه؛ برنامه مستقل گروه",
					BaseIntervalMonths: 6, RecommendedIntervalMonths: 6, RecommendedIntervalDays: intervalDays,
					RecommendedIntervalText: "۶ ماه", BaselineLabel: groupBaseLabel, BaselineDate: jalaliDateString(groupBaseDate),
					RecommendedDate: jalaliDateString(recommended), Urgency: recommendationUrgency(daysRemaining),
					DaysRemaining: daysRemaining, FailureCount: len(groupFailureDates),
				})
			}
		}

		for _, discipline := range []string{"برق", "مکانیک", "نامشخص"} {
			groupEvents := make([]recommendationFailureOccurrence, 0)
			for _, event := range failureEvents { if event.Discipline == discipline { groupEvents = append(groupEvents, event) } }
			for _, pattern := range repeatedFailurePatternsFor(groupEvents) {
				pattern.Discipline = discipline
				nextDate := pattern.Latest.AddDate(0, 0, pattern.AverageDays)
			daysRemaining := int(nextDate.Sub(*nowJ).Hours() / 24)
			results = append(results, maintenanceRecommendation{
				Cod: d.cod, Name: d.name,
				ComponentName:      "خرابی تکراری: " + pattern.Description,
				Discipline:         discipline,
				Type:               "پیشگیرانه",
				Basis:              fmt.Sprintf("این خرابی %d بار تکرار شده؛ میانگین فاصله وقوع %d روز", pattern.Count, pattern.AverageDays),
				BaseIntervalMonths: 0, RecommendedIntervalMonths: maxRecommendationMonths(float64(pattern.AverageDays)),
				RecommendedIntervalDays: pattern.AverageDays, RecommendedIntervalText: fmt.Sprintf("%d روز", pattern.AverageDays),
				BaselineLabel: "آخرین وقوع همین خرابی تکراری", BaselineDate: jalaliDateString(pattern.Latest),
				RecommendedDate: jalaliDateString(nextDate), Urgency: recommendationUrgency(daysRemaining),
				FailureCount: pattern.Count, AverageInterval: pattern.AverageDays, DaysRemaining: daysRemaining,
				})
			}
		}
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
		discipline                           string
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
			discipline: item.Discipline,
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

// repairTextMatchesComponent requires the complete normalized component name
// to occur in the fault description or completed-work report.
func repairTextMatchesComponent(componentName, faultText, workText string) bool {
	componentName = strings.Join(strings.Fields(norm(componentName)), " ")
	if componentName == "" {
		return false
	}
	componentKey := failureDescriptionKey(componentName)
	for _, value := range []string{faultText, workText} {
		value = strings.Join(strings.Fields(norm(value)), " ")
		if value == "" {
			continue
		}
		if strings.Contains(value, componentName) {
			return true
		}
		if componentKey != "" && failureDescriptionKey(value) == componentKey {
			return true
		}
	}
	return false
}

// latestCompletedRepairForComponent uses the actual repair end date. Open
// requests, unrelated repairs, and records without a valid end date are ignored.
func latestCompletedRepairForComponent(r *http.Request, db *sql.DB, cod, componentName string) (time.Time, bool, error) {
	rows, err := db.QueryContext(r.Context(), `
SELECT ISNULL(tarikhend,N''),ISNULL(sharhenaghs,N''),ISNULL(sharhekareanjamshode,N'')
FROM dbo.data
WHERE codedastgah=@p1
  AND (ISNULL(is_completed,0)=1 OR status=N'completed')
  AND NULLIF(LTRIM(RTRIM(ISNULL(sharhekareanjamshode,N''))),N'') IS NOT NULL
  AND NULLIF(LTRIM(RTRIM(ISNULL(tarikhend,N''))),N'') IS NOT NULL`, cod)
	if err != nil {
		return time.Time{}, false, err
	}
	defer rows.Close()

	var latest time.Time
	found := false
	for rows.Next() {
		var rawDate, fault, work sql.NullString
		if err := rows.Scan(&rawDate, &fault, &work); err != nil {
			return time.Time{}, false, err
		}
		if !repairTextMatchesComponent(componentName, fault.String, work.String) {
			continue
		}
		parsed, ok := jalali.ParseJalaliDate(rawDate.String)
		if !ok {
			continue
		}
		if !found || parsed.After(latest) {
			latest, found = *parsed, true
		}
	}
	if err := rows.Err(); err != nil {
		return time.Time{}, false, err
	}
	return latest, found, nil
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

	failureCount := len(failureDays)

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
	// A completed repair only resets the interval of the component explicitly
	// named in the fault description or completed-work report. Repairs to other
	// parts leave this component's last-inspection baseline untouched.
	repairDate, hasMatchingRepair, err := latestCompletedRepairForComponent(r, db, cod, component.Name)
	if err != nil {
		return maintenanceRecommendation{}, err
	}
	if hasMatchingRepair && repairDate.After(baseDate) {
		baseDate = repairDate
		baseLabel = "آخرین تعمیر ثبت‌شده همین قسمت"
	}

	baseMonths := validComponentInterval(component.IntervalMonths)
	recommended, intervalDays := recommendationNextDate(baseDate, baseMonths, 0)
	recommendedJ := jalaliDateString(recommended)
	daysRemaining := int(recommended.Sub(today).Hours() / 24)
	urgency := recommendationUrgency(daysRemaining)
	intervalText := fmt.Sprintf("%d ماه", baseMonths)
	basis := fmt.Sprintf("فاصله پایه %d ماه؛ زمان‌بندی مستقل از خرابی‌های ثبت‌شده", baseMonths)
	var avg any
	if healthyStreak >= 2 && !component.Critical {
		basis += "؛ سابقه سالم ثبت شده است"
	}
	if component.Critical {
		basis += "؛ مورد بحرانی"
	}
	return maintenanceRecommendation{
		Cod: cod, Name: deviceName, ComponentID: component.ID, ComponentName: component.Name, Type: component.InspectionType, Discipline: component.Discipline,
		Basis: basis, BaselineLabel: baseLabel, BaselineDate: jalaliDateString(baseDate),
		RecommendedDate: recommendedJ, Urgency: urgency, FailureCount: failureCount,
		DaysRemaining: daysRemaining, BaseIntervalMonths: baseMonths,
		RecommendedIntervalMonths: maxRecommendationMonths(float64(intervalDays)),
		RecommendedIntervalDays:   intervalDays, RecommendedIntervalText: intervalText,
		Critical: component.Critical, AverageInterval: avg,
	}, nil
}
