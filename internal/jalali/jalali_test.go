package jalali

import "testing"

func TestKnownDates(t *testing.T) {
	cases := []struct{ gy, gm, gd, jy, jm, jd int }{{2025, 8, 25, 1404, 6, 3}, {2026, 3, 21, 1405, 1, 1}, {2024, 3, 20, 1403, 1, 1}}
	for _, c := range cases {
		y, m, d := GregorianToJalali(c.gy, c.gm, c.gd)
		if y != c.jy || m != c.jm || d != c.jd {
			t.Fatalf("%d-%d-%d => %d-%d-%d", c.gy, c.gm, c.gd, y, m, d)
		}
		gy, gm, gd := JalaliToGregorian(y, m, d)
		if gy != c.gy || gm != c.gm || gd != c.gd {
			t.Fatalf("roundtrip %d-%d-%d => %d-%d-%d", y, m, d, gy, gm, gd)
		}
	}
}
