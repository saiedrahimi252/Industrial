package repair

import "testing"

func TestMonthlyInspectionOperationLabel(t *testing.T) {
	tests := []struct {
		name, inspectionType, discipline, want string
	}{
		{"electrical", "پیشگیرانه", "برق", "پیشگیرانه برق"},
		{"mechanical predictive", "پیش‌بینانه", "مکانیک", "پیش‌بینانه مکانیک"},
		{"both", "پیشگیرانه", "هر دو", "پیشگیرانه برق و مکانیک"},
		{"unknown discipline", "پیشگیرانه", "نیازمند تعیین نوع", "پیشگیرانه (تعیین گروه تخصصی)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := monthlyInspectionOperationLabel(tt.inspectionType, tt.discipline); got != tt.want {
				t.Fatalf("monthlyInspectionOperationLabel(%q, %q) = %q, want %q", tt.inspectionType, tt.discipline, got, tt.want)
			}
		})
	}
}
