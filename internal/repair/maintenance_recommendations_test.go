package repair

import (
	"database/sql"
	"testing"
	"time"
)

func TestIsDeviceInspectionEnabled(t *testing.T) {
	tests := []struct {
		name       string
		preventive bool
		predictive bool
		want       bool
	}{
		{name: "both disabled", want: false},
		{name: "preventive enabled", preventive: true, want: true},
		{name: "predictive enabled", predictive: true, want: true},
		{name: "both enabled", preventive: true, predictive: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDeviceInspectionEnabled(tt.preventive, tt.predictive); got != tt.want {
				t.Fatalf("isDeviceInspectionEnabled(%v, %v) = %v, want %v", tt.preventive, tt.predictive, got, tt.want)
			}
		})
	}
}

func TestIsCompletedRepairAcceptsBitAndCompletedStatus(t *testing.T) {
	tests := []struct {
		name      string
		completed bool
		status    string
		want      bool
	}{
		{name: "bit true", completed: true, want: true},
		{name: "bit false and open status", status: "in_progress", want: false},
		{name: "completed status fallback", status: "completed", want: true},
		{name: "status comparison ignores case and spaces", status: " Completed ", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isCompletedRepair(tt.completed, tt.status); got != tt.want {
				t.Fatalf("isCompletedRepair(%v, %q) = %v, want %v", tt.completed, tt.status, got, tt.want)
			}
		})
	}
}

func TestAdaptiveInspectionInterval(t *testing.T) {
	tests := []struct {
		name                    string
		base, failures, healthy int
		critical                bool
		want                    int
	}{
		{name: "one failure halves interval", base: 12, failures: 1, want: 6},
		{name: "repeated failures shorten more", base: 12, failures: 2, want: 4},
		{name: "many failures force monthly", base: 12, failures: 4, want: 1},
		{name: "two healthy inspections extend", base: 6, healthy: 2, want: 12},
		{name: "critical item never extends", base: 6, healthy: 3, critical: true, want: 6},
		{name: "critical item still shortens after failure", base: 6, failures: 1, healthy: 3, critical: true, want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := adaptiveInspectionInterval(tt.base, tt.failures, tt.healthy, tt.critical); got != tt.want {
				t.Fatalf("adaptiveInspectionInterval(...) = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMaintenanceRecommendationFormValuesDoNotRestrictDeviceChecklist(t *testing.T) {
	row := maintenanceRecommendation{
		Cod: "AR003", Name: "اره نواری بازاری", Type: "پیشگیرانه",
		ComponentIDsCSV: "97",
	}
	query := maintenanceRecommendationFormValues(row)
	if got := query.Get("components"); got != "" {
		t.Fatalf("component recommendation must open the full device checklist, got components=%q", got)
	}
	if query.Get("cod") != row.Cod || query.Get("name") != row.Name || query.Get("type") != row.Type {
		t.Fatalf("device identity or inspection type was lost: %v", query)
	}
}

func TestGroupMaintenanceRecommendations(t *testing.T) {
	items := []maintenanceRecommendation{
		{Cod: "AR001", Name: "اره نواری", Type: "هر دو", ComponentID: 1, ComponentName: "بدنه", RecommendedDate: "1406/02/09", RecommendedIntervalMonths: 6, DaysRemaining: 142},
		{Cod: "AR001", Name: "اره نواری", Type: "هر دو", ComponentID: 2, ComponentName: "حفاظ", RecommendedDate: "1406/02/09", RecommendedIntervalMonths: 6, DaysRemaining: 142},
		{Cod: "AR001", Name: "اره نواری", Type: "هر دو", ComponentID: 3, ComponentName: "تیغه", RecommendedDate: "1406/03/09", RecommendedIntervalMonths: 6, DaysRemaining: 172},
		{Cod: "AR001", Name: "اره نواری", Type: "هر دو", ComponentID: 4, ComponentName: "موتور", RecommendedDate: "1406/02/09", RecommendedIntervalMonths: 3, DaysRemaining: 142},
		{Cod: "TM002", Name: "ترک متر", Type: "هر دو", ComponentID: 5, ComponentName: "بدنه", RecommendedDate: "1406/02/09", RecommendedIntervalMonths: 6, DaysRemaining: 142},
	}
	got := groupMaintenanceRecommendations(items)
	if len(got) != 4 {
		t.Fatalf("got %d groups, want 4", len(got))
	}
	if got[0].ComponentCount != 2 || got[0].ComponentName != "بدنه، حفاظ" || got[0].ComponentIDsCSV != "1,2" {
		t.Fatalf("first group was not combined correctly: %+v", got[0])
	}
	for _, group := range got {
		if group.ComponentCount > 1 && (group.Cod != "AR001" || group.RecommendedDate != "1406/02/09" || group.RecommendedIntervalMonths != 6) {
			t.Fatalf("unrelated recommendations were grouped: %+v", group)
		}
	}
}

func TestRepeatedFailurePatternUsesActualIntervalsAndSimilarity(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got, ok := repeatedFailurePatternFor([]recommendationFailureOccurrence{
		{Date: base, Description: "خرابی درایو محور X"},
		{Date: base.AddDate(0, 0, 40), Description: "خرابی درایو محور X"},
		{Date: base.AddDate(0, 0, 80), Description: "خرابی درایو محور X"},
	})
	if !ok {
		t.Fatal("expected repeated drive failure pattern")
	}
	if got.Count != 3 || got.AverageDays != 40 || !got.Latest.Equal(base.AddDate(0, 0, 80)) {
		t.Fatalf("unexpected repeated pattern: %+v", got)
	}
}

func TestRepeatedFailurePatternsRemainIndependent(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	drive, ok := repeatedFailurePatternFor([]recommendationFailureOccurrence{
		{Date: base, Description: "خرابی درایو محور X"},
		{Date: base.AddDate(0, 0, 40), Description: "خرابی درایو محور X"},
	})
	if !ok || drive.AverageDays != 40 {
		t.Fatalf("drive pattern should be 40 days: %+v, %v", drive, ok)
	}
	hydraulic, ok := repeatedFailurePatternFor([]recommendationFailureOccurrence{
		{Date: base, Description: "نشتی روغن سیستم هیدرولیک"},
		{Date: base.AddDate(0, 0, 60), Description: "نشتی روغن سیستم هیدرولیک"},
	})
	if !ok || hydraulic.AverageDays != 60 {
		t.Fatalf("hydraulic pattern should be 60 days: %+v, %v", hydraulic, ok)
	}
}

func TestRecommendationIntervalPreservesBaseWhenNoRepeatedFault(t *testing.T) {
	if next, got := recommendationNextDate(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 6, 0); got != 184 || !next.Equal(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("six-month calendar interval = %d days, want 184", got)
	}
	if next, got := recommendationNextDate(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 12, 0); got != 365 || !next.Equal(time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("twelve-month calendar interval = %d days, want 365", got)
	}
	if next, got := recommendationNextDate(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 6, 40); got != 40 || !next.Equal(time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("repeated 40-day fault interval = %d, want 40", got)
	}
	if _, got := recommendationNextDate(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 12, 60); got != 60 {
		t.Fatalf("repeated 60-day fault interval = %d, want 60", got)
	}
	if next, got := recommendationNextDate(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 6, 240); got != 184 || !next.Equal(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("interval must not exceed the configured calendar base: got %d, want 184", got)
	}
}

func TestRepeatedFailurePatternsReturnEveryIndependentCluster(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got := repeatedFailurePatternsFor([]recommendationFailureOccurrence{
		{Date: base, Description: "خرابی درایو محور X"},
		{Date: base.AddDate(0, 0, 40), Description: "خرابی درایو محور X"},
		{Date: base.AddDate(0, 0, 80), Description: "خرابی درایو محور X"},
		{Date: base, Description: "نشتی روغن سیستم هیدرولیک"},
		{Date: base.AddDate(0, 0, 60), Description: "نشتی روغن سیستم هیدرولیک"},
		{Date: base.AddDate(0, 0, 15), Description: "خرابی سنسور درب"},
	})
	if len(got) != 2 {
		t.Fatalf("got %d recurring clusters, want 2: %+v", len(got), got)
	}
	intervals := map[string]int{}
	for _, pattern := range got {
		intervals[pattern.Description] = pattern.AverageDays
	}
	if intervals["خرابی درایو محور X"] != 40 || intervals["نشتی روغن سیستم هیدرولیک"] != 60 {
		t.Fatalf("independent intervals were mixed: %+v", intervals)
	}
}

func TestRepeatedFailurePatternNeedsTwoDistinctDates(t *testing.T) {
	date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got := repeatedFailurePatternsFor([]recommendationFailureOccurrence{
		{Date: date, Description: "خرابی موتور"},
		{Date: date, Description: "خرابی موتور"},
	})
	if len(got) != 0 {
		t.Fatalf("same-day duplicate records must not count as recurrence: %+v", got)
	}
}

func TestRepeatedFailureDescriptionsRecognizeOperatorAliases(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got := repeatedFailurePatternsFor([]recommendationFailureOccurrence{
		{Date: base, Description: "قطع شدن اب صابون"},
		{Date: base.AddDate(0, 0, 1), Description: "اب صابون قطع شده"},
		{Date: base.AddDate(0, 1, 9), Description: "خرابی پمپ آبصابون"},
		{Date: base, Description: "خرابی سنسور چنگک"},
		{Date: base.AddDate(0, 0, 5), Description: "خرابی سنسور چنگک ابزار گیر"},
		{Date: base, Description: "خرابی چنگک تعویض ابزار"},
		{Date: base.AddDate(0, 0, 10), Description: "خرابی سیستم تعویض ابزار"},
	})
	if len(got) != 3 {
		t.Fatalf("got %d patterns, want 3 independent subsystem groups: %+v", len(got), got)
	}
	intervals := map[string]int{}
	counts := map[string]int{}
	for _, pattern := range got {
		key := failureDescriptionKey(pattern.Description)
		intervals[key] = pattern.AverageDays
		counts[key] = pattern.Count
	}
	if intervals["سیستم آب صابون"] != 20 || counts["سیستم آب صابون"] != 3 {
		t.Fatalf("water-soap aliases were not grouped: intervals=%v counts=%v", intervals, counts)
	}
	if intervals["سنسور چنگک ابزارگیر"] != 5 || counts["سنسور چنگک ابزارگیر"] != 2 {
		t.Fatalf("tool-gripper sensor aliases were not grouped: intervals=%v counts=%v", intervals, counts)
	}
	if intervals["سیستم تعویض ابزار"] != 10 || counts["سیستم تعویض ابزار"] != 2 {
		t.Fatalf("tool-changer aliases were not grouped: intervals=%v counts=%v", intervals, counts)
	}
}

func TestClassifyInspectionDisciplineSeparatesElectricalMechanicalAndUnknown(t *testing.T) {
	tests := []struct {
		description string
		want        string
	}{
		{"خرابی درایو محور X", "برق"},
		{"خرابی سنسور چنگک ابزارگیر", "برق"},
		{"سوختن فیوز تابلو برق", "برق"},
		{"تعویض بلبرینگ اسپیندل", "مکانیک"},
		{"نشتی روغن پمپ هیدرولیک", "مکانیک"},
		{"خرابی سیستم تعویض ابزار", "مکانیک"},
		{"خرابی دستگاه", "نیازمند تعیین نوع"},
		{"خرابی موتور", "نیازمند تعیین نوع"},
		{"خرابی موتور و درایو", "برق"},
	}
	for _, tc := range tests {
		if got := classifyInspectionDiscipline(tc.description); got != tc.want {
			t.Errorf("classifyInspectionDiscipline(%q)=%q, want %q", tc.description, got, tc.want)
		}
	}
}

func TestGroupMaintenanceRecommendationsKeepsDisciplinesSeparate(t *testing.T) {
	items := []maintenanceRecommendation{
		{Cod: "CNC001", Type: "پیشگیرانه", Discipline: "برق", ComponentID: 11, ComponentName: "درایو", RecommendedDate: "1405/10/01", RecommendedIntervalDays: 30},
		{Cod: "CNC001", Type: "پیشگیرانه", Discipline: "مکانیک", ComponentID: 12, ComponentName: "بلبرینگ", RecommendedDate: "1405/10/01", RecommendedIntervalDays: 30},
		{Cod: "CNC001", Type: "پیشگیرانه", Discipline: "برق", ComponentID: 13, ComponentName: "سنسور", RecommendedDate: "1405/10/01", RecommendedIntervalDays: 30},
	}
	got := groupMaintenanceRecommendations(items)
	if len(got) != 2 || got[0].Discipline != "برق" || got[0].ComponentCount != 2 || got[1].Discipline != "مکانیک" {
		t.Fatalf("electrical and mechanical groups were mixed: %+v", got)
	}
}

func TestInspectionDisciplinesComeOnlyFromSavedRepairFlags(t *testing.T) {
	tests := []struct {
		name                   string
		electrical, mechanical int
		want                   []string
	}{
		{name: "electrical", electrical: 1, want: []string{"برق"}},
		{name: "mechanical", mechanical: 1, want: []string{"مکانیک"}},
		{name: "both", electrical: 1, mechanical: 1, want: []string{"برق", "مکانیک"}},
		{name: "unselected", want: []string{"نیازمند تعیین نوع"}},
	}
	for _, tt := range tests {
		got := inspectionDisciplinesFromDepartmentFlags(tt.electrical, tt.mechanical)
		if len(got) != len(tt.want) {
			t.Fatalf("%s: got %v, want %v", tt.name, got, tt.want)
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Fatalf("%s: got %v, want %v", tt.name, got, tt.want)
			}
		}
	}
}

func TestRepeatedFailureRecommendationUsesLatestRepairEvenWhenOldOccurrenceIsLatestFault(t *testing.T) {
	faultDate := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	latestRepair := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	pattern := repeatedFailurePattern{
		Latest: faultDate, LatestRepair: latestRepair, AverageDays: 90,
	}
	baseline, next := repeatedFailureRecommendationDates(pattern)
	if !baseline.Equal(latestRepair) {
		t.Fatalf("baseline = %v, want latest repair %v", baseline, latestRepair)
	}
	if want := latestRepair.AddDate(0, 0, 90); !next.Equal(want) {
		t.Fatalf("next recommendation = %v, want %v", next, want)
	}
}

func TestRepeatedFailureRecommendationKeepsLatestFaultWhenNoRepair(t *testing.T) {
	faultDate := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	pattern := repeatedFailurePattern{Latest: faultDate, AverageDays: 90}
	baseline, next := repeatedFailureRecommendationDates(pattern)
	if !baseline.Equal(faultDate) || !next.Equal(faultDate.AddDate(0, 0, 90)) {
		t.Fatalf("unexpected dates without completed repair: baseline=%v next=%v", baseline, next)
	}
}

func TestRecurringFailurePatternUsesLatestCompletedRepairAsNextBaseline(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repair := base.AddDate(0, 2, 0)
	events := []recommendationFailureOccurrence{
		{Date: base, Description: "خرابی درایو", Discipline: "برق"},
		{Date: base.AddDate(0, 0, 30), Description: "خرابی درایو", Discipline: "برق"},
		{Date: base.AddDate(0, 0, 30), Description: "خرابی درایو", Discipline: "برق", RepairDate: repair},
	}
	pattern, ok := repeatedFailurePatternFor(events)
	if !ok {
		t.Fatal("expected recurring pattern")
	}
	nextFromFault := pattern.Latest.AddDate(0, 0, pattern.AverageDays)
	nextFromRepair := pattern.LatestRepair.AddDate(0, 0, pattern.AverageDays)
	if !nextFromRepair.After(nextFromFault) {
		t.Fatalf("completed repair should move the next baseline forward: fault=%v repair=%v", nextFromFault, nextFromRepair)
	}
}

func TestLatestRecommendationBaselineUsesLatestDeviceRepairForEveryInspection(t *testing.T) {
	latestInspection := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	latestDeviceRepair := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	got := latestRecommendationBaseline(latestInspection, latestDeviceRepair)
	if !got.Equal(latestDeviceRepair) {
		t.Fatalf("baseline = %v, want latest device repair %v", got, latestDeviceRepair)
	}
	laterInspection := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if got := latestRecommendationBaseline(latestDeviceRepair, laterInspection); !got.Equal(laterInspection) {
		t.Fatalf("baseline = %v, want later inspection %v", got, laterInspection)
	}
}

func TestRecurringFailureScheduleResetsFromRepairToAnotherPart(t *testing.T) {
	oldFault := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	repairOfDifferentPart := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	pattern := repeatedFailurePattern{Latest: oldFault, AverageDays: 90}
	pattern.LatestRepair = latestRecommendationBaseline(pattern.Latest, repairOfDifferentPart)
	baseline, next := repeatedFailureRecommendationDates(pattern)
	if !baseline.Equal(repairOfDifferentPart) || !next.Equal(repairOfDifferentPart.AddDate(0, 0, 90)) {
		t.Fatalf("unexpected schedule after unrelated device repair: baseline=%v next=%v", baseline, next)
	}
}

func TestInspectionCompletedAfterLatestFailureClosesRecommendation(t *testing.T) {
	failure := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		completed sql.NullTime
		want      bool
	}{
		{name: "completed after failure", completed: sql.NullTime{Time: failure.Add(2 * time.Hour), Valid: true}, want: true},
		{name: "completed same day", completed: sql.NullTime{Time: failure.Add(12 * time.Hour), Valid: true}, want: true},
		{name: "completed before later failure", completed: sql.NullTime{Time: failure.Add(-24 * time.Hour), Valid: true}, want: false},
		{name: "not completed", completed: sql.NullTime{}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inspectionCompletedAfterLatestFailure(tt.completed, failure); got != tt.want {
				t.Fatalf("inspectionCompletedAfterLatestFailure()=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortMaintenanceRecommendationsByDateOldestFirst(t *testing.T) {
	rows := []maintenanceRecommendation{
		{Cod: "AR003", RecommendedDate: "1405/09/20"},
		{Cod: "AR001", RecommendedDate: "1405/09/10"},
		{Cod: "AR002", RecommendedDate: "1405/09/15"},
		{Cod: "AR004"},
	}
	sortMaintenanceRecommendationsByDate(rows)
	want := []string{"AR001", "AR002", "AR003", "AR004"}
	for i := range want {
		if rows[i].Cod != want[i] {
			t.Fatalf("sorted row %d has device %q, want %q; rows=%+v", i, rows[i].Cod, want[i], rows)
		}
	}
}

func TestGroupRecurringFailureRecommendationsByDeviceAndDisciplineUsingLatestDate(t *testing.T) {
	items := []maintenanceRecommendation{
		{Cod: "AR002", Name: "اره نواری", Type: "پیشگیرانه", Discipline: "مکانیک", ComponentName: "خرابی تکراری: بلبرینگ", RecommendedDate: "1405/09/10", FailureCount: 2, RecommendedIntervalDays: 13, DaysRemaining: -10, Urgency: "عقب‌افتاده"},
		{Cod: "AR002", Name: "اره نواری", Type: "پیشگیرانه", Discipline: "مکانیک", ComponentName: "خرابی تکراری: تسمه", RecommendedDate: "1405/09/20", FailureCount: 3, RecommendedIntervalDays: 20, DaysRemaining: 0, Urgency: "فوری (کمتر از دو هفته)"},
		{Cod: "AR002", Name: "اره نواری", Type: "پیشگیرانه", Discipline: "برق", ComponentName: "خرابی تکراری: کلید استارت", RecommendedDate: "1405/09/15", FailureCount: 1},
		{Cod: "AR003", Name: "دستگاه دیگر", Type: "پیشگیرانه", Discipline: "مکانیک", ComponentName: "خرابی تکراری: بلبرینگ", RecommendedDate: "1405/09/25", FailureCount: 1},
	}
	got := groupMaintenanceRecommendations(items)
	if len(got) != 3 {
		t.Fatalf("got %d groups, want 3: %+v", len(got), got)
	}
	var mechanical *maintenanceRecommendation
	for i := range got {
		if got[i].Cod == "AR002" && got[i].Discipline == "مکانیک" {
			mechanical = &got[i]
		}
	}
	if mechanical == nil || len(mechanical.FailureTargets) != 2 || mechanical.RecommendedDate != "1405/09/20" || mechanical.FailureCount != 5 {
		t.Fatalf("same-device mechanical failures were not merged at latest date: %+v", mechanical)
	}
	if mechanical.FailureTargets[0] != "بلبرینگ" || mechanical.FailureTargets[1] != "تسمه" {
		t.Fatalf("fault descriptions were not preserved: %+v", mechanical.FailureTargets)
	}
}

func TestComponentInspectionDisciplinesRequireMatchingHistory(t *testing.T) {
	component := DeviceComponent{Name: "یاتاقان موتور", Discipline: "مکانیک"}
	if got := componentInspectionDisciplines(component, nil); len(got) != 0 {
		t.Fatalf("component without failure history got disciplines %v", got)
	}
	unrelated := []recommendationFailureOccurrence{{Description: "خرابی سنسور ابزارگیر", Discipline: "برق"}}
	if got := componentInspectionDisciplines(component, unrelated); len(got) != 0 {
		t.Fatalf("unrelated failure created a component recommendation: %v", got)
	}
}

func TestComponentInspectionDisciplinesUsePassportSetting(t *testing.T) {
	events := []recommendationFailureOccurrence{{
		Description:     "خرابی یاتاقان موتور",
		WorkDescription: "تعویض بلبرینگ موتور",
		Discipline:      "برق",
	}}
	mechanical := DeviceComponent{Name: "یاتاقان موتور", Discipline: "مکانیک"}
	got := componentInspectionDisciplines(mechanical, events)
	if len(got) != 1 || got[0] != "مکانیک" {
		t.Fatalf("passport mechanical setting ignored: %v", got)
	}
	shared := DeviceComponent{Name: "یاتاقان موتور", Discipline: "هر دو"}
	got = componentInspectionDisciplines(shared, events)
	if len(got) != 2 || got[0] != "برق" || got[1] != "مکانیک" {
		t.Fatalf("shared discipline should create two streams: %v", got)
	}
}


func TestComponentInspectionIntervalDays(t *testing.T) {
	tests := []struct {
		name string
		baseDays, failures, averageDays, want int
	}{
		{name: "no failure keeps base", baseDays: 180, want: 180},
		{name: "one failure halves base", baseDays: 180, failures: 1, want: 90},
		{name: "two failures use 75 percent mean", baseDays: 180, failures: 2, averageDays: 80, want: 60},
		{name: "repeated failure capped at half base", baseDays: 180, failures: 3, averageDays: 300, want: 90},
		{name: "repeated failure minimum 14 days", baseDays: 180, failures: 2, averageDays: 5, want: 14},
		{name: "short base still has 14 day minimum", baseDays: 20, failures: 2, averageDays: 5, want: 14},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := componentInspectionIntervalDays(tt.baseDays, tt.failures, tt.averageDays); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestAverageRecommendationGapDaysDeduplicatesSameDay(t *testing.T) {
	got := averageRecommendationGapDays(map[string]bool{
		"2026-01-01": true,
		"2026-02-10": true,
		"2026-03-22": true,
	})
	if got != 40 {
		t.Fatalf("average gap = %d, want 40", got)
	}
}
