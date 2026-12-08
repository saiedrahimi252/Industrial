package repair

import "testing"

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
