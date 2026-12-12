package repair

import (
	"database/sql"
	"strings"
	"testing"
	"net/url"
	"time"
)

func TestInspectionScheduleIdentityIsStableBySource(t *testing.T) {
	component := maintenanceRecommendation{ComponentID: 42, ComponentName: "یاتاقان موتور", Type: "هر دو"}
	typ, key, title, inspectionType := inspectionScheduleIdentity(component)
	if typ != "component" || key != "component:42" || title != "یاتاقان موتور" || inspectionType != "هر دو" {
		t.Fatalf("unexpected component identity: %q %q %q %q", typ, key, title, inspectionType)
	}
	failure := maintenanceRecommendation{ComponentName: "خرابی تکراری: خرابی پمپ آبصابون", Type: "پیشگیرانه"}
	typ, key, title, _ = inspectionScheduleIdentity(failure)
	if typ != "failure" || len(key) != len("failure:")+64 || title != failure.ComponentName {
		t.Fatalf("unexpected failure identity: %q %q %q", typ, key, title)
	}
	base := maintenanceRecommendation{ComponentName: "کل دستگاه", Type: "دوره‌ای (پیشگیرانه و پیش‌بینانه)"}
	typ, key, _, inspectionType = inspectionScheduleIdentity(base)
	if typ != "device" || key != "device:base" || inspectionType != "هر دو" {
		t.Fatalf("unexpected base identity: %q %q %q", typ, key, inspectionType)
	}
}

func TestComponentScheduleFormIncludesFullDeviceChecklist(t *testing.T) {
	item := DeviceInspectionScheduleItem{ID: 73, Title: "یاتاقان موتور", InspectionType: "پیشگیرانه"}
	formURL := buildInspectionScheduleFormURL("AR001", "اره نواری", item, "component", "component:42|1405/10/01|پیشگیرانه")
	parsed, err := url.Parse(formURL)
	if err != nil {
		t.Fatalf("parse component schedule form URL: %v", err)
	}
	query := parsed.Query()
	if got := query.Get("schedule_id"); got != "73" {
		t.Fatalf("schedule_id=%q, want 73", got)
	}
	if got := query.Get("cod"); got != "AR001" {
		t.Fatalf("cod=%q, want AR001", got)
	}
	if got := query.Get("components"); got != "" {
		t.Fatalf("component schedule must open the full device checklist, got components=%q", got)
	}
}

func TestFailureScheduleFormRemainsTargeted(t *testing.T) {
	item := DeviceInspectionScheduleItem{ID: 91, Title: "برق | خرابی تکراری: خرابی درایو محور X", InspectionType: "پیشگیرانه"}
	formURL := buildInspectionScheduleFormURL("CNC001", "فرز CNC", item, "failure", "failure:abc")
	parsed, err := url.Parse(formURL)
	if err != nil {
		t.Fatalf("parse failure schedule form URL: %v", err)
	}
	query := parsed.Query()
	if query.Get("scope") != "failure" || query.Get("target") != "خرابی درایو محور X" {
		t.Fatalf("failure schedule lost its targeted scope: %v", query)
	}
	if query.Get("components") != "" {
		t.Fatalf("failure schedule must not become a component checklist: %v", query)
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

func TestInspectionScheduleIdentityPreservesDisciplineAndFailureSource(t *testing.T) {
	rec := maintenanceRecommendation{
		Discipline:    "برق",
		ComponentName: "خرابی تکراری: خرابی درایو محور X",
		Type:          "پیشگیرانه",
	}
	sourceType, key, title, inspectionType := inspectionScheduleIdentity(rec)
	if sourceType != "failure" || !strings.HasPrefix(key, "failure:") ||
		title != "برق | خرابی تکراری: خرابی درایو محور X" || inspectionType != "پیشگیرانه" {
		t.Fatalf("unexpected discipline-aware failure identity: %q %q %q %q", sourceType, key, title, inspectionType)
	}
}
