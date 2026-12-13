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

func TestValidFM111Time(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", true},
		{"08:30", true},
		{"23:59", true},
		{"۰۸:۳۰", true},
		{"٢٣:٥٩", true},
		{"24:00", false},
		{"12:60", false},
		{"8:30", false},
		{"abcde", false},
	}
	for _, tt := range tests {
		if got := validFM111Time(tt.value); got != tt.want {
			t.Errorf("validFM111Time(%q) = %t, want %t", tt.value, got, tt.want)
		}
	}
}
