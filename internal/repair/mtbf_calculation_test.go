package repair

import (
	"math"
	"testing"
)

func TestLegacyMTBFHistoricalBaselineAveragesMonthlyValues(t *testing.T) {
	monthly := map[string]legacyMTBFMonthlyValue{
		"1404/01": {count: 2, downtime: 10},
		"1403/02": {count: 1, downtime: 9},
		"1402/03": {count: 0, downtime: 100},
	}

	got := legacyMTBFHistoricalBaseline(monthly, 8, true)
	if got.mttrMonths != 2 {
		t.Fatalf("MTTR months = %d, want 2", got.mttrMonths)
	}
	if math.Abs(got.averageMTTR-7) > 0.001 {
		t.Fatalf("average MTTR = %.3f, want 7 (unweighted average of monthly MTTR values)", got.averageMTTR)
	}
	if got.mtbfMonths != 2 {
		t.Fatalf("MTBF months = %d, want 2", got.mtbfMonths)
	}
	if math.Abs(got.averageMTBF-179) > 0.001 {
		t.Fatalf("average MTBF = %.3f, want 179", got.averageMTBF)
	}
	if got.years != 2 {
		t.Fatalf("historical years = %d, want 2", got.years)
	}
}

func TestLegacyMTBFHistoricalBaselineWithoutDailyHours(t *testing.T) {
	monthly := map[string]legacyMTBFMonthlyValue{
		"1404/01": {count: 1, downtime: 12},
	}

	got := legacyMTBFHistoricalBaseline(monthly, 0, false)
	if got.mttrMonths != 1 || math.Abs(got.averageMTTR-12) > 0.001 {
		t.Fatalf("unexpected MTTR baseline: %+v", got)
	}
	if got.mtbfMonths != 0 || got.averageMTBF != 0 {
		t.Fatalf("MTBF should not be calculated without daily hours: %+v", got)
	}
}
