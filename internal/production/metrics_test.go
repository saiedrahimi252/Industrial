package production

import (
	"math"
	"testing"
	"time"
)

func TestQuality(t *testing.T) {
	got, err := Quality(100, 10, 5)
	if err != nil || got != 85 {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestPerformanceCap(t *testing.T) {
	got, err := Performance(100, 120, 10)
	if err != nil || got != 100 {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestOEE(t *testing.T) {
	got, err := OEE(90, 80, 95)
	if err != nil || math.Abs(got-68.4) > 1e-9 {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestShiftWindowCrossMidnight(t *testing.T) {
	d := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	from, to := ShiftWindow(d, 22*time.Hour, 6*time.Hour, true)
	if from.Hour() != 22 || to.Day() != 7 || to.Hour() != 6 {
		t.Fatalf("from=%v to=%v", from, to)
	}
}
