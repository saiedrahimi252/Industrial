package repair

import (
	"math"
	"testing"
)

func TestLegacyPeriodAvailableHoursWithinMonth(t *testing.T) {
	got, ok := legacyPeriodAvailableHours("1405/01/01", "1405/01/31", 475)
	if !ok {
		t.Fatal("expected valid Jalali period")
	}
	if math.Abs(got-475) > 0.001 {
		t.Fatalf("got %.4f hours, want 475", got)
	}
}

func TestLegacyPeriodAvailableHoursAcrossMonths(t *testing.T) {
	got, ok := legacyPeriodAvailableHours("1405/01/31", "1405/02/01", 475)
	if !ok {
		t.Fatal("expected valid Jalali period")
	}
	want := 475.0/31.0 + 475.0/31.0
	if math.Abs(got-want) > 0.001 {
		t.Fatalf("got %.4f hours, want %.4f", got, want)
	}
}

func TestValidLegacyJalaliDateRejectsOutOfRangeComponents(t *testing.T) {
	for _, value := range []string{"1405/99/99", "1405/00/01", "1405/01/32", "not-a-date"} {
		if validLegacyJalaliDate(value) {
			t.Errorf("expected %q to be rejected", value)
		}
	}
}

func TestLegacyPeriodAvailableHoursRejectsInvalidRange(t *testing.T) {
	if _, ok := legacyPeriodAvailableHours("1405/02/01", "1405/01/01", 475); ok {
		t.Fatal("expected reversed date range to be rejected")
	}
	if _, ok := legacyPeriodAvailableHours("1405/01/01", "1405/01/02", 0); ok {
		t.Fatal("expected zero monthly hours to be rejected")
	}
}

func TestLegacyJalaliPeriodsOverlap(t *testing.T) {
	tests := []struct {
		name, reportFrom, reportTo, filterFrom, filterTo string
		want                                             bool
	}{
		{"monthly form appears in annual report", "1405/07/01", "1405/07/30", "1405/01/01", "1405/12/29", true},
		{"inclusive boundary", "1405/06/20", "1405/07/01", "1405/07/01", "1405/07/30", true},
		{"same month", "1405/07/01", "1405/07/30", "1405/07/01", "1405/07/30", true},
		{"outside selected range", "1405/06/01", "1405/06/31", "1405/07/01", "1405/07/30", false},
		{"from-only filter", "1405/08/01", "1405/08/30", "1405/07/15", "", true},
		{"to-only filter", "1405/06/01", "1405/06/31", "", "1405/07/15", true},
		{"unfiltered includes legacy empty period", "", "", "", "", true},
		{"filtered excludes empty saved period", "", "", "1405/01/01", "1405/12/29", false},
		{"invalid saved period", "1405/99/01", "1405/99/30", "1405/01/01", "1405/12/29", false},
		{"invalid filter period", "1405/07/01", "1405/07/30", "1405/99/01", "1405/99/30", false},
		{"reversed saved period", "1405/08/01", "1405/07/01", "1405/07/01", "1405/08/30", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := legacyJalaliPeriodsOverlap(tt.reportFrom, tt.reportTo, tt.filterFrom, tt.filterTo); got != tt.want {
				t.Fatalf("legacyJalaliPeriodsOverlap(%q,%q,%q,%q)=%v, want %v", tt.reportFrom, tt.reportTo, tt.filterFrom, tt.filterTo, got, tt.want)
			}
		})
	}
}

func TestLegacyMTBFProblemPeriodKeySeparatesDeviceMetricAndExactPeriod(t *testing.T) {
	base := legacyMTBFProblemPeriodKey("CNC007", "mttr", "1405/07/01", "1405/07/30")
	if got := legacyMTBFProblemPeriodKey(" CNC007 ", "mttr", "1405/07/01", "1405/07/30"); got != base {
		t.Fatalf("trimmed key mismatch: got %q, want %q", got, base)
	}
	for _, different := range []string{
		legacyMTBFProblemPeriodKey("CNC008", "mttr", "1405/07/01", "1405/07/30"),
		legacyMTBFProblemPeriodKey("CNC007", "mtbf", "1405/07/01", "1405/07/30"),
		legacyMTBFProblemPeriodKey("CNC007", "mttr", "1405/07/01", "1405/07/31"),
	} {
		if different == base {
			t.Fatalf("distinct report key unexpectedly matched %q", base)
		}
	}
}
