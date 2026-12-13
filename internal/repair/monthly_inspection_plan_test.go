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

func TestValidFM111Hours(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", true}, {"2.5", true}, {"۲.۵", true}, {"0", true}, {"1000", false}, {"-1", false}, {"abc", false},
	}
	for _, tt := range tests {
		if got := validFM111Hours(tt.value); got != tt.want {
			t.Errorf("validFM111Hours(%q) = %t, want %t", tt.value, got, tt.want)
		}
	}
}

func TestValidFM111MachineState(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  bool
	}{{"", true}, {"متوقف", true}, {"در حال کار", true}, {"خراب", false}} {
		if got := validFM111MachineState(tt.value); got != tt.want {
			t.Errorf("validFM111MachineState(%q) = %t, want %t", tt.value, got, tt.want)
		}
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


func TestCanAccessFM111(t *testing.T) {
	tests := []struct {
		name        string
		role        string
		permissions []string
		want        bool
	}{
		{name: "admin always allowed", role: "admin", want: true},
		{name: "explicit permission allowed", role: "user", permissions: []string{"repair.fm111"}, want: true},
		{name: "preventive permission alone is not enough", role: "user", permissions: []string{"repair.preventive"}, want: false},
		{name: "maintenance permission alone is not enough", role: "user", permissions: []string{"repair.maintenance"}, want: false},
		{name: "no permission denied", role: "user", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canAccessFM111(tt.role, tt.permissions); got != tt.want {
				t.Fatalf("canAccessFM111(%q, %v) = %t, want %t", tt.role, tt.permissions, got, tt.want)
			}
		})
	}
}
