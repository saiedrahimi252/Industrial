package repair

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"log"
	"net/http"
	"net/url"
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
	FailureCount, DaysRemaining, BaseIntervalMonths, RecommendedIntervalMonths, RecommendedIntervalDays      int
	RecommendedIntervalText                                                                                  string
	FormURL                                                                                                  string
	ComponentID                                                                                              int64
	ComponentIDs                                                                                             []int64
	ComponentIDsCSV                                                                                          string
	ComponentCount                                                                                           int
	Critical                                                                                                 bool
	AverageInterval                                                                                          any
	FailureTargets                                                                                           []string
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
	// Keep the recurring-failure rows connected to their persisted schedule records.
	// The recommendation table previously linked every row to the generic manual
	// inspection form, which discarded the fault scope and displayed the full checklist.
	if err := syncDeviceInspectionSchedule(r.Context(), db); err != nil {
		log.Printf("maintenance recommendation schedule sync failed: %v", err)
	}
	// The persisted schedule may move a recurring fault's date forward after a
	// completed inspection. Group by those actual active due dates, not stale
	// dates from the raw recommendation calculation.
	today, todayOK := jalali.ParseJalaliDate(jalali.TodayString())
	for i := range results {
		if !strings.HasPrefix(strings.TrimSpace(results[i].ComponentName), "خرابی تکراری:") {
			continue
		}
		_, _, scheduleTitle, scheduleType := inspectionScheduleIdentity(results[i])
		var scheduledDate string
		err := db.QueryRowContext(r.Context(), `SELECT TOP 1 due_date
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND source_type=N'failure' AND title=@p2
  AND inspection_type=@p3 AND status IN (N'planned',N'due')
ORDER BY due_date DESC,id DESC`, results[i].Cod, scheduleTitle, scheduleType).Scan(&scheduledDate)
		if err != nil {
			if err != sql.ErrNoRows {
				log.Printf("maintenance recommendation persisted date lookup failed: device=%q title=%q err=%v", results[i].Cod, scheduleTitle, err)
			}
			continue
		}
		results[i].RecommendedDate = scheduledDate
		if due, ok := jalali.ParseJalaliDate(scheduledDate); ok && todayOK {
			results[i].DaysRemaining = int(due.Sub(*today).Hours() / 24)
			results[i].Urgency = recommendationUrgency(results[i].DaysRemaining)
		}
	}
	rows := groupMaintenanceRecommendations(results)
	sortMaintenanceRecommendationsByDate(rows)
	for i := range rows {
		q := url.Values{}
		q.Set("cod", rows[i].Cod)
		q.Set("name", rows[i].Name)
		formType := rows[i].Type
		if formType == "هر دو" {
			formType = "پیشگیرانه"
		}
		q.Set("type", formType)
		if len(rows[i].FailureTargets) > 0 {
			q.Set("scope", "failure")
			allTargets := make([]string, 0, len(rows[i].FailureTargets))
			for _, target := range rows[i].FailureTargets {
				target = strings.TrimSpace(target)
				if target == "" {
					continue
				}
				allTargets = append(allTargets, target)
				q.Add("target", target)
				q.Add("notes", "بازدید پیگیری خرابی تکراری: "+target)
				scheduleTitle := strings.TrimSpace(rows[i].Discipline) + " | خرابی تکراری: " + target
				var scheduleID int64
				err := db.QueryRowContext(r.Context(), `SELECT TOP 1 id
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND source_type=N'failure' AND title=@p2
  AND inspection_type=@p3 AND status IN (N'planned',N'due')
ORDER BY due_date DESC,id DESC`, rows[i].Cod, scheduleTitle, formType).Scan(&scheduleID)
				if err != nil {
					log.Printf("maintenance recommendation grouped failure schedule lookup failed: device=%q title=%q type=%q err=%v", rows[i].Cod, scheduleTitle, formType, err)
				} else {
					q.Add("schedule_id", strconv.FormatInt(scheduleID, 10))
				}
			}
			q.Set("notes", "بازدید پیگیری خرابی‌های تکراری: "+strings.Join(allTargets, "؛ "))
		} else if strings.HasPrefix(strings.TrimSpace(rows[i].ComponentName), "خرابی تکراری:") {
			target := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rows[i].ComponentName), "خرابی تکراری:"))
			q.Set("scope", "failure")
			q.Set("target", target)
			q.Set("notes", "بازدید پیگیری خرابی تکراری: "+target)
			scheduleTitle := strings.TrimSpace(rows[i].Discipline) + " | " + strings.TrimSpace(rows[i].ComponentName)
			var scheduleID int64
			err := db.QueryRowContext(r.Context(), `SELECT TOP 1 id FROM dbo.device_inspection_schedule WHERE device_cod=@p1 AND source_type=N'failure' AND title=@p2 AND inspection_type=@p3 AND status IN (N'planned',N'due') ORDER BY due_date DESC,id DESC`, rows[i].Cod, scheduleTitle, formType).Scan(&scheduleID)
			if err == nil {
				q.Set("schedule_id", strconv.FormatInt(scheduleID, 10))
			}
		} else if rows[i].ComponentIDsCSV != "" {
			q.Set("components", rows[i].ComponentIDsCSV)
		}
		rows[i].FormURL = "/inspections/preventive/new?" + q.Encode()
	}
	web.Render(w, "maintenance_recommendations.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Today": jalali.TodayString(), "Rows": rows,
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

func classifyInspectionDiscipline(description string) string {
	value := norm(description)
	electrical := []string{
		"برق", "الکتریک", "الکترونیک", "تابلو", "سیم کشی", "سیمکشی",
		"کابل", "فیوز", "کنتاکتور", "رله", "درایو", "اینورتر", "سنسور",
		"میکروسوئیچ", "میکرو سوئیچ", "plc", "انکودر", "encoder",
		"منبع تغذیه", "پاور", "ترانس", "برد", "فرمان", "کنترل",
		"اتصال کوتاه", "ارت",
	}
	mechanical := []string{
		"مکانیک", "بلبرینگ", "یاتاقان", "اسپیندل", "گیربکس", "کوپلینگ",
		"پمپ", "هیدرولیک", "پنوماتیک", "روغن", "نشتی", "شیلنگ", "شلنگ",
		"تسمه", "زنجیر", "ریل", "بال اسکرو", "پیچ", "مهره", "روانکاری",
		"آب صابون", "اب صابون", "کولانت", "چنگک", "ابزارگیر", "ابزار گیر",
		"تعویض ابزار", "قلم بند", "فک", "گیره", "کلاچ", "ترمز",
	}
	has := func(words []string) bool {
		for _, word := range words {
			if strings.Contains(value, norm(word)) {
				return true
			}
		}
		return false
	}
	if strings.Contains(value, "سنسور") &&
		(strings.Contains(value, "چنگک") || strings.Contains(value, "ابزارگیر") || strings.Contains(value, "ابزار گیر")) {
		return "برق"
	}
	isElectrical, isMechanical := has(electrical), has(mechanical)
	switch {
	case isElectrical && !isMechanical:
		return "برق"
	case isMechanical && !isElectrical:
		return "مکانیک"
	default:
		return "نیازمند تعیین نوع"
	}
}

func isDeviceInspectionEnabled(preventiveEnabled, predictiveEnabled bool) bool {
	return preventiveEnabled || predictiveEnabled
}

func isCompletedRepair(completed bool, status string) bool {
	return completed || strings.EqualFold(strings.TrimSpace(status), "completed")
}

func jalaliDateString(date time.Time) string {
	y, m, d := jalali.GregorianToJalali(date.Year(), int(date.Month()), date.Day())
	return fmt.Sprintf("%04d/%02d/%02d", y, m, d)
}

type recommendationFailureOccurrence struct {
	Date            time.Time
	Description     string
	Discipline      string
	RepairDate      time.Time
	WorkDescription string
}

type recommendationFailureCluster struct {
	Description string
	Dates       []time.Time
}

type repeatedFailurePattern struct {
	Description  string
	Count        int
	AverageDays  int
	Latest       time.Time
	LatestRepair time.Time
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
	for i := range patterns {
		for _, event := range events {
			if failureDescriptionSimilarity(event.Description, patterns[i].Description) >= 0.72 &&
				event.RepairDate.After(patterns[i].LatestRepair) {
				patterns[i].LatestRepair = event.RepairDate
			}
		}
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

func inspectionDisciplinesFromDepartmentFlags(electrical, mechanical int) []string {
	switch {
	case electrical != 0 && mechanical != 0:
		return []string{"برق", "مکانیک"}
	case electrical != 0:
		return []string{"برق"}
	case mechanical != 0:
		return []string{"مکانیک"}
	default:
		return []string{"نیازمند تعیین نوع"}
	}
}

func calculateMaintenanceRecommendations(r *http.Request, db *sql.DB) ([]maintenanceRecommendation, error) {
	if err := ensureInspectionScheduleSchema(r.Context(), db); err != nil {
		return nil, err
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

		// Every inspection stream for this device shares one baseline: its latest
		// completed repair, regardless of which component or discipline was repaired.
		deviceRepairDate, hasDeviceRepair, repairErr := latestCompletedRepairForDevice(r, db, d.cod, *nowJ)
		if repairErr != nil {
			return nil, repairErr
		}

		// Read unexpected breakdown requests once per device. Recurring clusters
		// remain separate recommendations, but all are reset by the same device repair.
		failureRows, err := db.QueryContext(r.Context(), "SELECT ISNULL(tarikhdarkhast,N''), ISNULL(sharhenaghs,N''), ISNULL(barghi,0), ISNULL(mekanik,0), ISNULL(tarikhend,N''), ISNULL(is_completed,0), ISNULL(status,N''), ISNULL(sharhekareanjamshode,N'') FROM dbo.data WHERE codedastgah=@p1 AND (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1)", d.cod)
		if err != nil {
			return nil, err
		}
		var failureEvents []recommendationFailureOccurrence
		var failureDates []time.Time
		for failureRows.Next() {
			var rawDate, rawDescription, rawRepairDate, rawStatus, rawWork sql.NullString
			var electrical, mechanical int
			var completed bool
			if err := failureRows.Scan(&rawDate, &rawDescription, &electrical, &mechanical, &rawRepairDate, &completed, &rawStatus, &rawWork); err != nil {
				_ = failureRows.Close()
				return nil, err
			}
			parsed, valid := jalali.ParseJalaliDate(rawDate.String)
			if !valid || parsed.Before(cutoff) || parsed.After(*nowJ) {
				continue
			}
			failureDates = append(failureDates, *parsed)
			description := strings.TrimSpace(rawDescription.String)
			if description == "" {
				continue
			}
			var repairDate time.Time
			if isCompletedRepair(completed, rawStatus.String) {
				if end, ok := jalali.ParseJalaliDate(rawRepairDate.String); ok && !end.After(*nowJ) {
					repairDate = *end
				}
			}
			addEvent := func(discipline string) {
				failureEvents = append(failureEvents, recommendationFailureOccurrence{
					Date: *parsed, Description: description, Discipline: discipline, RepairDate: repairDate, WorkDescription: rawWork.String,
				})
			}
			for _, discipline := range inspectionDisciplinesFromDepartmentFlags(electrical, mechanical) {
				addEvent(discipline)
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
				recommendation, err := calculateComponentMaintenanceRecommendation(r, db, d.cod, d.name, component, *nowJ, cutoff, deviceRepairDate, hasDeviceRepair)
				if err != nil {
					return nil, err
				}
				// Component identity never determines discipline. Only the repair request's
				// saved electrical/mechanical department flags are authoritative.
				componentDisciplines := map[string]bool{}
				for _, event := range failureEvents {
					if repairTextMatchesComponent(component.Name, event.Description, event.WorkDescription) {
						componentDisciplines[event.Discipline] = true
					}
				}
				if len(componentDisciplines) == 0 {
					recommendation.Discipline = "نیازمند تعیین نوع"
					results = append(results, recommendation)
				} else {
					for _, discipline := range []string{"برق", "مکانیک", "نیازمند تعیین نوع"} {
						if componentDisciplines[discipline] {
							copy := recommendation
							copy.Discipline = discipline
							results = append(results, copy)
						}
					}
				}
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
			// Any completed repair resets the whole-device inspection interval.
			previousBaseDate := baseDate
			baseDate = latestRecommendationBaseline(baseDate, deviceRepairDate)
			if baseDate.After(previousBaseDate) {
				baseLabel = "آخرین تعمیر ثبت‌شده دستگاه"
			}
			recommended, intervalDays := recommendationNextDate(baseDate, 6, 0)
			daysRemaining := int(recommended.Sub(*nowJ).Hours() / 24)
			baseDisciplines := map[string]bool{}
			for _, event := range failureEvents {
				baseDisciplines[event.Discipline] = true
			}
			if len(baseDisciplines) == 0 {
				baseDisciplines["نیازمند تعیین نوع"] = true
			}
			for _, discipline := range []string{"برق", "مکانیک", "نیازمند تعیین نوع"} {
				if !baseDisciplines[discipline] {
					continue
				}
				results = append(results, maintenanceRecommendation{
					Cod: d.cod, Name: d.name, ComponentName: "کل دستگاه", Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)", Discipline: discipline,
					Basis: "فاصله پایه ۶ ماه؛ برنامه عادی کل دستگاه", BaseIntervalMonths: 6,
					RecommendedIntervalMonths: 6, RecommendedIntervalDays: intervalDays,
					RecommendedIntervalText: "۶ ماه", BaselineLabel: baseLabel,
					BaselineDate: jalaliDateString(baseDate), RecommendedDate: jalaliDateString(recommended),
					Urgency: recommendationUrgency(daysRemaining), DaysRemaining: daysRemaining,
					FailureCount: len(uniqueFailureDates),
				})
			}
		}

		for _, discipline := range []string{"برق", "مکانیک", "نیازمند تعیین نوع"} {
			var scopedEvents []recommendationFailureOccurrence
			for _, event := range failureEvents {
				if event.Discipline == discipline {
					scopedEvents = append(scopedEvents, event)
				}
			}
			for _, pattern := range repeatedFailurePatternsFor(scopedEvents) {
				// A completed inspection closes this exact recurring-fault stream.
				// Only a later failure occurrence may reopen it.
				closed, closeErr := completedRecurringFailureInspection(r.Context(), db, d.cod, discipline, pattern.Description, pattern.Latest)
				if closeErr != nil {
					return nil, closeErr
				}
				if closed {
					continue
				}
				// A repair to any part of the device resets every recurring-fault
				// inspection stream, not only the fault family named in the request.
				pattern.LatestRepair = latestRecommendationBaseline(pattern.LatestRepair, deviceRepairDate)
				baselineDate, nextDate := repeatedFailureRecommendationDates(pattern)
				daysRemaining := int(nextDate.Sub(*nowJ).Hours() / 24)
				results = append(results, maintenanceRecommendation{
					Cod: d.cod, Name: d.name, Discipline: discipline,
					ComponentName: "خرابی تکراری: " + pattern.Description, Type: "پیشگیرانه",
					Basis:              fmt.Sprintf("خرابی تکراری گروه %s؛ %d بار؛ میانگین فاصله %d روز", discipline, pattern.Count, pattern.AverageDays),
					BaseIntervalMonths: 0, RecommendedIntervalMonths: maxRecommendationMonths(float64(pattern.AverageDays)),
					RecommendedIntervalDays: pattern.AverageDays, RecommendedIntervalText: fmt.Sprintf("%d روز", pattern.AverageDays),
					BaselineLabel: "آخرین وقوع خرابی یا تعمیر تکمیل‌شده", BaselineDate: jalaliDateString(baselineDate),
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
	type failureGroupKey struct{ cod, inspectionType, discipline string }
	type componentGroupKey struct {
		cod, inspectionType, recommendedDate, discipline string
		recommendedInterval, recommendedIntervalDays     int
	}
	groups := make([]maintenanceRecommendation, 0, len(items))
	failureIndexes := make(map[failureGroupKey]int)
	componentIndexes := make(map[componentGroupKey]int)
	for _, item := range items {
		if strings.HasPrefix(strings.TrimSpace(item.ComponentName), "خرابی تکراری:") {
			target := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(item.ComponentName), "خرابی تکراری:"))
			key := failureGroupKey{cod: item.Cod, inspectionType: item.Type, discipline: item.Discipline}
			if index, exists := failureIndexes[key]; exists {
				group := &groups[index]
				group.FailureTargets = append(group.FailureTargets, target)
				group.ComponentName += "؛ خرابی تکراری: " + target
				group.FailureCount += item.FailureCount
				if item.RecommendedDate > group.RecommendedDate {
					group.RecommendedDate = item.RecommendedDate
					group.DaysRemaining = item.DaysRemaining
					group.Urgency = item.Urgency
				}
				group.AverageInterval = nil
				group.RecommendedIntervalDays = 0
				group.RecommendedIntervalText = "چند فاصله مستقل"
				continue
			}
			item.FailureTargets = []string{target}
			failureIndexes[key] = len(groups)
			groups = append(groups, item)
			continue
		}
		if item.ComponentID <= 0 {
			groups = append(groups, item)
			continue
		}
		key := componentGroupKey{
			cod: item.Cod, inspectionType: item.Type, discipline: item.Discipline,
			recommendedDate:         item.RecommendedDate,
			recommendedInterval:     item.RecommendedIntervalMonths,
			recommendedIntervalDays: item.RecommendedIntervalDays,
		}
		index, exists := componentIndexes[key]
		if !exists {
			item.ComponentIDs = []int64{item.ComponentID}
			item.ComponentCount = 1
			componentIndexes[key] = len(groups)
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

// sortMaintenanceRecommendationsByDate orders visit recommendations by Jalali due date,
// oldest first. Rows without a date remain at the end; equal dates keep their prior order.
func sortMaintenanceRecommendationsByDate(rows []maintenanceRecommendation) {
	sort.SliceStable(rows, func(i, j int) bool {
		left := strings.TrimSpace(rows[i].RecommendedDate)
		right := strings.TrimSpace(rows[j].RecommendedDate)
		if left == "" {
			return false
		}
		if right == "" {
			return true
		}
		return left < right
	})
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

// latestCompletedRepairForDevice returns the latest completed repair end date
// for the device, regardless of the repaired component or discipline.
func latestCompletedRepairForDevice(r *http.Request, db *sql.DB, cod string, today time.Time) (time.Time, bool, error) {
	rows, err := db.QueryContext(r.Context(), `
SELECT ISNULL(tarikhend,N'')
FROM dbo.data
WHERE codedastgah=@p1
  AND (ISNULL(is_completed,0)=1 OR status=N'completed')
  AND NULLIF(LTRIM(RTRIM(ISNULL(tarikhend,N''))),N'') IS NOT NULL`, cod)
	if err != nil {
		return time.Time{}, false, err
	}
	defer rows.Close()

	var latest time.Time
	found := false
	for rows.Next() {
		var rawDate sql.NullString
		if err := rows.Scan(&rawDate); err != nil {
			return time.Time{}, false, err
		}
		parsed, ok := jalali.ParseJalaliDate(rawDate.String)
		if !ok || parsed.After(today) {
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

func latestRecommendationBaseline(base time.Time, candidates ...time.Time) time.Time {
	for _, candidate := range candidates {
		if !candidate.IsZero() && candidate.After(base) {
			base = candidate
		}
	}
	return base
}

func repeatedFailureRecommendationDates(pattern repeatedFailurePattern) (time.Time, time.Time) {
	baseline := latestRecommendationBaseline(pattern.Latest, pattern.LatestRepair)
	return baseline, baseline.AddDate(0, 0, pattern.AverageDays)
}

func inspectionCompletedAfterLatestFailure(completedAt sql.NullTime, latestFailure time.Time) bool {
	if !completedAt.Valid || latestFailure.IsZero() {
		return false
	}
	completedDate := completedAt.Time.UTC()
	failureDate := latestFailure.UTC()
	return !completedDate.Before(time.Date(failureDate.Year(), failureDate.Month(), failureDate.Day(), 0, 0, 0, 0, time.UTC))
}

// completedRecurringFailureInspection checks the exact device/fault/discipline
// stream. A completed visit closes the current recommendation, but a later
// breakdown in that stream is allowed to create a new recommendation.
func completedRecurringFailureInspection(ctx context.Context, db *sql.DB, cod, discipline, description string, latestFailure time.Time) (bool, error) {
	rec := maintenanceRecommendation{
		Cod: cod, Discipline: discipline,
		ComponentName: "خرابی تکراری: " + description,
		Type:          "پیشگیرانه",
	}
	sourceType, baseKey, _, _ := inspectionScheduleIdentity(rec)
	if sourceType != "failure" || baseKey == "" {
		return false, nil
	}
	var completedAt sql.NullTime
	err := db.QueryRowContext(ctx, `SELECT TOP 1 completed_at
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND source_key LIKE @p2
  AND status=N'completed' AND completed_at IS NOT NULL
ORDER BY completed_at DESC,id DESC`, cod, baseKey+"|%").Scan(&completedAt)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return inspectionCompletedAfterLatestFailure(completedAt, latestFailure), nil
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

func calculateComponentMaintenanceRecommendation(r *http.Request, db *sql.DB, cod, deviceName string, component DeviceComponent, today, cutoff, deviceRepairDate time.Time, hasDeviceRepair bool) (maintenanceRecommendation, error) {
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

	failureCount := 0
	requestRows, requestErr := db.QueryContext(r.Context(), `SELECT ISNULL(tarikhdarkhast,N''),ISNULL(sharhenaghs,N''),ISNULL(sharhekareanjamshode,N'')
FROM dbo.data
WHERE codedastgah=@p1 AND (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1)`, cod)
	if requestErr != nil {
		return maintenanceRecommendation{}, requestErr
	}
	requestDays := map[string]bool{}
	for requestRows.Next() {
		var rawDate, fault, work sql.NullString
		if err := requestRows.Scan(&rawDate, &fault, &work); err != nil {
			_ = requestRows.Close()
			return maintenanceRecommendation{}, err
		}
		parsed, ok := jalali.ParseJalaliDate(rawDate.String)
		if !ok || parsed.Before(cutoff) || parsed.After(today) || !repairTextMatchesComponent(component.Name, fault.String, work.String) {
			continue
		}
		requestDays[parsed.Format("2006-01-02")] = true
	}
	if err := requestRows.Err(); err != nil {
		_ = requestRows.Close()
		return maintenanceRecommendation{}, err
	}
	_ = requestRows.Close()
	failureCount = len(requestDays)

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
	// Any completed repair on the device resets this component's interval.
	// Keep a later component inspection as the baseline if one exists.
	previousBaseDate := baseDate
	baseDate = latestRecommendationBaseline(baseDate, deviceRepairDate)
	if baseDate.After(previousBaseDate) {
		baseLabel = "آخرین تعمیر ثبت‌شده دستگاه"
	}

	baseMonths := validComponentInterval(component.IntervalMonths)
	adaptiveMonths := adaptiveInspectionInterval(baseMonths, failureCount, healthyStreak, component.Critical)
	recommended, intervalDays := recommendationNextDate(baseDate, adaptiveMonths, 0)
	recommendedJ := jalaliDateString(recommended)
	daysRemaining := int(recommended.Sub(today).Hours() / 24)
	urgency := recommendationUrgency(daysRemaining)
	intervalText := fmt.Sprintf("%d ماه", adaptiveMonths)
	basis := fmt.Sprintf("فاصله پایه %d ماه؛ فاصله اصلاح‌شده بر اساس %d خرابی واقعی: %d ماه", baseMonths, failureCount, adaptiveMonths)
	var avg any
	if healthyStreak >= 2 && !component.Critical {
		basis += "؛ سابقه سالم ثبت شده است"
	}
	if component.Critical {
		basis += "؛ مورد بحرانی"
	}
	return maintenanceRecommendation{
		Cod: cod, Name: deviceName, ComponentID: component.ID, ComponentName: component.Name, Type: component.InspectionType,
		Basis: basis, BaselineLabel: baseLabel, BaselineDate: jalaliDateString(baseDate),
		RecommendedDate: recommendedJ, Urgency: urgency, FailureCount: failureCount,
		DaysRemaining: daysRemaining, BaseIntervalMonths: baseMonths,
		RecommendedIntervalMonths: adaptiveMonths,
		RecommendedIntervalDays:   intervalDays, RecommendedIntervalText: intervalText,
		Critical: component.Critical, AverageInterval: avg,
	}, nil
}
