package apphelpers

import "testing"

func TestParseHours(t *testing.T) {
	cases := []struct {
		v    any
		want float64
	}{{nil, 0}, {"", 0}, {"2", 2}, {"1.5", 1.5}, {3, 3}, {"03:00", 3}, {"00:30", .5}, {"47:00", 47}, {"abc", 0}, {"1:x", 0}, {"nan", 0}, {"inf", 0}}
	for _, c := range cases {
		if got := ParseHours(c.v); got != c.want {
			t.Errorf("%v=>%v want %v", c.v, got, c.want)
		}
	}
}
