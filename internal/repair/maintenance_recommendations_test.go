package repair

import (
	"math"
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
		{name: "healthy inspection restores configured baseline", base: 6, healthy: 2, want: 6},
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

func TestAverageFailureIntervalDays(t *testing.T) {
	date := func(day int) time.Time { return time.Date(2026, time.January, day, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name      string
		dates     []time.Time
		want      float64
		has       bool
		worsening bool
	}{
		{name: "average consecutive gaps", dates: []time.Time{date(1), date(31), date(71)}, want: 35, has: true},
		{name: "worsening recurrence", dates: []time.Time{date(1), date(61), date(101), date(126)}, want: 41.6666666667, has: true, worsening: true},
		{name: "one failure has no interval", dates: []time.Time{date(1)}, has: false},
		{name: "duplicate dates do not create zero gap", dates: []time.Time{date(1), date(1), date(31)}, want: 30, has: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, has, worsening := averageFailureIntervalDays(tt.dates)
			if has != tt.has || worsening != tt.worsening {
				t.Fatalf("averageFailureIntervalDays() has=%v worsening=%v, want has=%v worsening=%v", has, worsening, tt.has, tt.worsening)
			}
			if has && math.Abs(got-tt.want) > 0.01 {
				t.Fatalf("averageFailureIntervalDays() = %.3f, want %.3f", got, tt.want)
			}
		})
	}
}

func TestRecommendationRisk(t *testing.T) {
	tests := []struct {
		name      string
		failures  int
		critical  bool
		worsening bool
		want      string
	}{
		{name: "critical component", critical: true, want: "زیاد"},
		{name: "worsening recurrence", failures: 2, worsening: true, want: "زیاد"},
		{name: "three failures", failures: 3, want: "زیاد"},
		{name: "two failures", failures: 2, want: "متوسط"},
		{name: "one failure", failures: 1, want: "کم"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := recommendationRisk(tt.failures, tt.critical, tt.worsening); got != tt.want {
				t.Fatalf("recommendationRisk(...) = %q, want %q", got, tt.want)
			}
		})
	}
}
