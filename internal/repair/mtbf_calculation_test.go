package repair

import (
	"database/sql"
	"math"
	"testing"
)

func TestLegacyMTBFHistoricalBaselineUsesFailureWeightedMTTR(t *testing.T) {
	monthly := map[string]legacyMTBFMonthlyValue{
		"1404/01": {count: 2, downtime: 10},
		"1403/02": {count: 1, downtime: 9},
		"1402/03": {count: 0, downtime: 100},
	}

	got := legacyMTBFHistoricalBaseline(monthly, 8, true)
	if got.mttrMonths != 2 {
		t.Fatalf("MTTR months = %d, want 2", got.mttrMonths)
	}
	if math.Abs(got.averageMTTR-(19.0/3.0)) > 0.001 {
		t.Fatalf("average MTTR = %.3f, want %.3f (19 total downtime hours / 3 failures)", got.averageMTTR, 19.0/3.0)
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

func TestLegacyMTTRPassportTargets(t *testing.T) {
	target, acceptance, ok := legacyMTTRPassportTargets(
		sql.NullFloat64{Float64: 1, Valid: true},
		sql.NullFloat64{Float64: 2, Valid: true},
		sql.NullFloat64{Float64: 2, Valid: true},
		sql.NullFloat64{Float64: 5, Valid: true},
	)
	if !ok || target != float64(2) || acceptance != float64(2.5) {
		t.Fatalf("passport MTTR targets = %v, %v, %v; want 2, 2.5, true", target, acceptance, ok)
	}
}

func TestLegacyMTTRPassportTargetsRejectMissingOrZeroDivisors(t *testing.T) {
	tests := []struct {
		name                                                               string
		targetFailures, acceptedFailures, targetDowntime, acceptedDowntime sql.NullFloat64
	}{
		{name: "zero target failures", targetFailures: sql.NullFloat64{Float64: 0, Valid: true}, targetDowntime: sql.NullFloat64{Float64: 2, Valid: true}, acceptedFailures: sql.NullFloat64{Float64: 2, Valid: true}, acceptedDowntime: sql.NullFloat64{Float64: 5, Valid: true}},
		{name: "missing acceptance downtime", targetFailures: sql.NullFloat64{Float64: 1, Valid: true}, targetDowntime: sql.NullFloat64{Float64: 2, Valid: true}, acceptedFailures: sql.NullFloat64{Float64: 2, Valid: true}},
		{name: "all missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, acceptance, ok := legacyMTTRPassportTargets(tt.targetFailures, tt.acceptedFailures, tt.targetDowntime, tt.acceptedDowntime)
			if tt.name == "zero target failures" {
				if target != "—" || acceptance != float64(2.5) || !ok {
					t.Fatalf("got %v, %v, %v", target, acceptance, ok)
				}
				return
			}
			if tt.name == "missing acceptance downtime" {
				if target != float64(2) || acceptance != "—" || !ok {
					t.Fatalf("got %v, %v, %v", target, acceptance, ok)
				}
				return
			}
			if target != "—" || acceptance != "—" || ok {
				t.Fatalf("got %v, %v, %v", target, acceptance, ok)
			}
		})
	}
}

func TestLegacyMTTRStatusFromPassportTargets(t *testing.T) {
	tests := []struct {
		name                     string
		count                    int64
		mttr, target, acceptance any
		want                     string
	}{
		{"target", 2, 2.0, 2.0, 2.5, "در هدف"},
		{"acceptance", 2, 2.3, 2.0, 2.5, "در محدوده پذیرش"},
		{"over acceptance", 2, 2.6, 2.0, 2.5, "بالاتر از پذیرش"},
		{"no failures", 0, "بدون خرابی", 2.0, 2.5, "بدون خرابی"},
		{"missing threshold", 2, 2.0, "—", 2.5, "سابقه تاریخی کافی نیست"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := legacyMTTRStatusFromTargets(tt.count, tt.mttr, tt.target, tt.acceptance); got != tt.want {
				t.Fatalf("status = %q, want %q", got, tt.want)
			}
		})
	}
}


func TestLegacyMTBFHistoricalBaselineUsesOneMinuteForZeroDowntimeFailures(t *testing.T) {
	monthly := map[string]legacyMTBFMonthlyValue{
		"1404/01": {count: 2, downtime: 0},
		"1404/02": {count: 0, downtime: 100},
	}

	got := legacyMTBFHistoricalBaseline(monthly, 8, true)
	if got.mttrMonths != 1 {
		t.Fatalf("MTTR months = %d, want 1", got.mttrMonths)
	}
	if math.Abs(got.averageMTTR-(1.0/60.0)) > 0.000001 {
		t.Fatalf("average MTTR = %.6f hours, want one minute (%.6f hours)", got.averageMTTR, 1.0/60.0)
	}
	if got.mtbfMonths != 1 {
		t.Fatalf("MTBF months = %d, want 1", got.mtbfMonths)
	}
	wantMTBF := float64(31*8) / 2.0
	if math.Abs(got.averageMTBF-wantMTBF) > 0.001 {
		t.Fatalf("average MTBF = %.3f, want %.3f; MTBF must use the original zero downtime", got.averageMTBF, wantMTBF)
	}
}
