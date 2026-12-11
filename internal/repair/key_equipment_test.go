package repair

import "testing"

func TestKeyEquipmentScoreAndClassification(t *testing.T) {
	values := map[string]string{
		"machine_count": "1", "bottleneck": "بله", "product_count": "بله",
		"mtbf": "<430", "external_parts": "خیر", "downtime_hours": ">100",
		"machine_age": "<=10سال", "spare_parts": "خیر", "repeated_stops": ">3",
		"customer_impact": "زیاد", "quality_impact": "زیاد",
	}
	if got := keyEquipmentScore(values); got != 200 {
		t.Fatalf("score = %d, want 200", got)
	}
	if got := keyEquipmentClass(200); got != "کلیدی" {
		t.Fatalf("classification = %q, want کلیدی", got)
	}
	if got := keyEquipmentClass(79); got != "عادی" {
		t.Fatalf("classification = %q, want عادی", got)
	}
	if got := keyEquipmentClass(80); got != "نیمه کلیدی" {
		t.Fatalf("classification = %q, want نیمه کلیدی", got)
	}
}

func TestKeyEquipmentCodeNormalization(t *testing.T) {
	if got := keyEquipmentCode("ar001"); got != "AR001" {
		t.Fatalf("normalized code = %q, want AR001", got)
	}
	if got := keyEquipmentCode("CNC7"); got != "CNC007" {
		t.Fatalf("normalized code = %q, want CNC007", got)
	}
	if got := keyEquipmentCode("AR0001"); got != "AR001" {
		t.Fatalf("normalized code = %q, want AR001", got)
	}
}

func TestKeyEquipmentSubstitutesPreferFunctionalMatches(t *testing.T) {
	devices := []keyEquipmentDevice{
		{Cod: "A01", Name: "دستگاه فرز نشیمنگاه پیچ"},
		{Cod: "A02", Name: "فرز نشیمنگاه پیچ مدل دوم"},
		{Cod: "A03", Name: "دستگاه تراش عمومی"},
	}
	got := keyEquipmentSubstitutes(devices, "A01", devices[0].Name)
	if len(got) != 1 || got[0].Cod != "A02" {
		t.Fatalf("substitutes = %#v, want only A02", got)
	}
}
