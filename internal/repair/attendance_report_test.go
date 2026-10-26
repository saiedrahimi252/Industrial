package repair

import "testing"

func TestClassifyAttendanceMinutesSeparatesSpecialDays(t *testing.T) {
	tests := []struct {
		name                                      string
		minutes                                   int
		dayType                                   string
		weeklyKind                                string
		required                                  int
		holiday                                   bool
		regular, overtime, friday, holidayMinutes int
	}{
		{"normal shift plus overtime", 600, "normal", "normal", 480, false, 480, 120, 0, 0},
		{"friday is not counted as regular or overtime", 480, "normal", "friday", 480, false, 0, 0, 480, 0},
		{"special holiday overrides weekday", 480, "normal", "friday", 480, true, 0, 0, 0, 480},
		{"explicit holiday is separated", 360, "holiday", "normal", 480, false, 0, 0, 0, 360},
		{"weekly overtime day is all overtime", 300, "normal", "overtime", 480, false, 0, 300, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, o, f, h := classifyAttendanceMinutes(tt.minutes, tt.dayType, tt.weeklyKind, tt.required, tt.holiday)
			if r != tt.regular || o != tt.overtime || f != tt.friday || h != tt.holidayMinutes {
				t.Fatalf("got regular=%d overtime=%d friday=%d holiday=%d; want %d/%d/%d/%d", r, o, f, h, tt.regular, tt.overtime, tt.friday, tt.holidayMinutes)
			}
			if r+o+f+h != tt.minutes {
				t.Fatalf("classified minutes sum to %d, want %d", r+o+f+h, tt.minutes)
			}
		})
	}
}

func TestAttendanceMinutesDeductsBreakAndSupportsOvernight(t *testing.T) {
	if got := attendanceMinutes("08:00", "17:00", 60); got != 480 {
		t.Fatalf("normal shift: got %d minutes, want 480", got)
	}
	if got := attendanceMinutes("22:00", "06:00", 30); got != 450 {
		t.Fatalf("overnight shift: got %d minutes, want 450", got)
	}
	if got := attendanceMinutes("08:00", "17:00", 600); got != 0 {
		t.Fatalf("break longer than span: got %d, want 0", got)
	}
}
