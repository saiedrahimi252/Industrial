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

func TestParseJalaliDateWithoutSeparators(t *testing.T) {
	for _, input := range []string{"14050719", "1405/07/19", "1405-07-19", "۱۴۰۵۰۷۱۹", "١٤٠٥٠٧١٩"} {
		got, ok := ParseJalaliDate(input)
		if !ok || got == nil {
			t.Fatalf("ParseJalaliDate(%q) should be valid", input)
		}
		y, m, d := GregorianToJalali(got.Year(), int(got.Month()), got.Day())
		if y != 1405 || m != 7 || d != 19 {
			t.Fatalf("ParseJalaliDate(%q) produced %04d/%02d/%02d", input, y, m, d)
		}
	}
}

func TestParseJalaliDateRejectsInvalidDate(t *testing.T) {
	for _, input := range []string{"14051301", "14050732", "14051230", "abc", "1405/7/19"} {
		if _, ok := ParseJalaliDate(input); ok {
			t.Fatalf("ParseJalaliDate(%q) should be invalid", input)
		}
	}
}
