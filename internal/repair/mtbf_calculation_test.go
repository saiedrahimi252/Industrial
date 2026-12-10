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

func TestOrganizationalDeviceMetricsClampsNegativeMTBF(t *testing.T) {
	mttr, mtbf := organizationalDeviceMetrics(500, 2)
	if math.Abs(mttr-250) > 0.001 {
		t.Fatalf("MTTR = %.3f, want 250", mttr)
	}
	if mtbf != 0 {
		t.Fatalf("MTBF = %.3f, want 0 when downtime exceeds monthly availability", mtbf)
	}
}

func TestOrganizationalDeviceMetricsNoFailures(t *testing.T) {
	mttr, mtbf := organizationalDeviceMetrics(0, 0)
	if mttr != 0 || mtbf != 0 {
		t.Fatalf("metrics without failures = %.3f, %.3f, want 0, 0", mttr, mtbf)
	}
}


func TestLegacyMTBFMetricStatusesNoFailuresStayNeutral(t *testing.T) {
	baseline := legacyMTBFBaseline{averageMTTR: 8, averageMTBF: 120, mttrMonths: 3, mtbfMonths: 3}
	for _, hasDailyHours := range []bool{false, true} {
		mttrStatus, mtbfStatus := legacyMTBFMetricStatuses(0, "بدون خرابی", "بدون خرابی", baseline, hasDailyHours)
		if mttrStatus != "بدون خرابی" || mtbfStatus != "بدون خرابی" {
			t.Fatalf("no-failure statuses with hasDailyHours=%v = %q, %q; want neutral", hasDailyHours, mttrStatus, mtbfStatus)
		}
	}
}

func TestLegacyMTBFMetricStatusesCompareOnlyWhenFailuresExist(t *testing.T) {
	baseline := legacyMTBFBaseline{averageMTTR: 8, averageMTBF: 120, mttrMonths: 3, mtbfMonths: 3}
	mttrStatus, mtbfStatus := legacyMTBFMetricStatuses(2, 20.0, 40.0, baseline, true)
	if mttrStatus != "بالاتر از پذیرش" || mtbfStatus != "پایین‌تر از پذیرش" {
		t.Fatalf("unexpected breach statuses: %q, %q", mttrStatus, mtbfStatus)
	}
}
