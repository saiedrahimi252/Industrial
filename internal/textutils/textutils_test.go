package textutils

import "testing"

func TestNormalizeTimeText(t *testing.T) {
	cases := map[string]string{"4": "04:00", "04": "04:00", "4.0": "04:00", "0:30": "00:30", "4:5": "04:05", "04:00": "04:00", "۴": "04:00", "۰:۳۰": "00:30", "1.5": "1.5", "4:60": "4:60", "abc": "abc"}
	for in, want := range cases {
		if got := NormalizeTimeText(in); got != want {
			t.Errorf("%q=>%q want %q", in, got, want)
		}
	}
}
func TestNormalizeFA(t *testing.T) {
	if got := NormalizeFA("  ي ك  آ  "); got != "ی ک ا" {
		t.Fatalf("%q", got)
	}
}
