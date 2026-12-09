package repair

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestInspectionScheduleIdentityIsStableBySource(t *testing.T) {
	component := maintenanceRecommendation{ComponentID: 42, ComponentName: "یاتاقان موتور", Type: "هر دو", Discipline: "مکانیک"}
	typ, key, title, inspectionType := inspectionScheduleIdentity(component)
	if typ != "component" || key != "component:42|discipline:مکانیک" || title != "مکانیک | یاتاقان موتور" || inspectionType != "هر دو" {
		t.Fatalf("unexpected component identity: %q %q %q %q", typ, key, title, inspectionType)
	}
	failure := maintenanceRecommendation{ComponentName: "خرابی تکراری: خرابی پمپ آبصابون", Type: "پیشگیرانه", Discipline: "مکانیک"}
	typ, key, title, _ = inspectionScheduleIdentity(failure)
	if typ != "failure" || !strings.HasPrefix(key, "failure:") || !strings.Contains(key, "|discipline:مکانیک") || title != "مکانیک | "+failure.ComponentName {
		t.Fatalf("unexpected failure identity: %q %q %q", typ, key, title)
	}
	base := maintenanceRecommendation{ComponentName: "کل دستگاه", Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)", Discipline: "نامشخص"}
	typ, key, _, inspectionType = inspectionScheduleIdentity(base)
	if typ != "device" || key != "device:base|discipline:نامشخص" || inspectionType != "هر دو" {
		t.Fatalf("unexpected base identity: %q %q %q", typ, key, inspectionType)
	}
}

func TestInspectionScheduleStatus(t *testing.T) {
	for _, tc := range []struct{ due, today, want string }{
		{"1405/09/20", "1405/09/20", "due"},
		{"1405/09/19", "1405/09/20", "due"},
		{"1405/09/21", "1405/09/20", "planned"},
	} {
		if got := inspectionScheduleStatus(tc.due, tc.today); got != tc.want {
			t.Errorf("inspectionScheduleStatus(%q,%q)=%q, want %q", tc.due, tc.today, got, tc.want)
		}
	}
}

func TestNextFailureScheduleDateStartsNewIntervalAfterCompletedVisit(t *testing.T) {
	completedAt := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	completed := sql.NullTime{Time: completedAt, Valid: true}
	recommendationDate := jalaliDateString(completedAt.AddDate(0, 0, 10))
	got := nextFailureScheduleDate(recommendationDate, completed, 40)
	want := jalaliDateString(completedAt.AddDate(0, 0, 40))
	if got != want {
		t.Fatalf("next schedule date=%q, want %q", got, want)
	}
}

func TestNextFailureScheduleDateKeepsLaterFaultDerivedDate(t *testing.T) {
	completedAt := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	completed := sql.NullTime{Time: completedAt, Valid: true}
	recommendationDate := jalaliDateString(completedAt.AddDate(0, 0, 60))
	got := nextFailureScheduleDate(recommendationDate, completed, 40)
	if got != recommendationDate {
		t.Fatalf("next schedule date=%q, want later fault-derived date %q", got, recommendationDate)
	}
}

func TestInspectionScheduleTypesKeepsCombinedModeAsOneAppointment(t *testing.T) {
	got := inspectionScheduleTypes("هر دو")
	if len(got) != 1 || got[0] != "هر دو" {
		t.Fatalf("inspectionScheduleTypes(هر دو)=%v", got)
	}
}

func TestRepairTextMatchesOnlyTheNamedComponent(t *testing.T) {
	tests := []struct {
		name, fault, work string
		want              bool
	}{
		{"اسپیندل", "صدای غیرعادی اسپیندل", "تعویض بلبرینگ", true},
		{"اسپیندل", "خرابی پمپ", "تعمیر پمپ هیدرولیک", false},
		{"پمپ آب صابون", "خرابی مدار", "تعمیر پمپ آب صابون و تعویض شیلنگ", true},
		{"سیستم آب صابون", "خرابی مدار", "تعمیر پمپ آبصابون و تعویض شیلنگ", true},
		{"", "خرابی اسپیندل", "تعمیر اسپیندل", false},
	}
	for _, tc := range tests {
		if got := repairTextMatchesComponent(tc.name, tc.fault, tc.work); got != tc.want {
			t.Errorf("repairTextMatchesComponent(%q,%q,%q)=%v, want %v", tc.name, tc.fault, tc.work, got, tc.want)
		}
	}
}


func TestInspectionScheduleIdentityIncludesDiscipline(t *testing.T) {
	for _, tc := range []struct{ discipline, wantKey, wantTitle string }{
		{"برق", "discipline:برق", "برق | تابلو برق"},
		{"مکانیک", "discipline:مکانیک", "مکانیک | بلبرینگ اسپیندل"},
		{"نامشخص", "discipline:نامشخص", "نامشخص | مورد مبهم"},
	} {
		rec := maintenanceRecommendation{ComponentID: 8, ComponentName: strings.TrimPrefix(tc.wantTitle, tc.discipline+" | "), Discipline: tc.discipline, Type: "هر دو"}
		sourceType, key, title, inspectionType := inspectionScheduleIdentity(rec)
		if sourceType != "component" || !strings.Contains(key, tc.wantKey) || title != tc.wantTitle || inspectionType != "هر دو" {
			t.Errorf("identity(%q)=(%q,%q,%q,%q)", tc.discipline, sourceType, key, title, inspectionType)
		}
	}
}
