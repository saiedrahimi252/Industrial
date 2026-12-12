package repair

import "testing"

func TestMonthlyInspectionPlanPrefix(t *testing.T) {
	got, err := monthlyInspectionPlanPrefix(1405, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "1405/03/%" {
		t.Fatalf("unexpected prefix: %q", got)
	}
	if _, err := monthlyInspectionPlanPrefix(1405, 13); err == nil {
		t.Fatal("expected invalid month to be rejected")
	}
}
