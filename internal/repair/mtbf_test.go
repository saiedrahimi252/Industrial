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
