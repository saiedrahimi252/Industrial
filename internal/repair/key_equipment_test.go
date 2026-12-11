package repair

import (
	"testing"
	"time"
)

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

func TestKeyEquipmentAutomaticMetricCategories(t *testing.T) {
	cases := []struct{ name, got, want string }{
		{"one similar machine", keyEquipmentMachineCount(1), "1"},
		{"two similar machines", keyEquipmentMachineCount(2), "2"},
		{"more than two similar machines", keyEquipmentMachineCount(3), ">2"},
		{"downtime below fifty", keyEquipmentDowntimeCategory(49.99), "<50"},
		{"downtime exactly fifty", keyEquipmentDowntimeCategory(50), "50-100"},
		{"downtime above one hundred", keyEquipmentDowntimeCategory(100.01), ">100"},
		{"no repeated stops", keyEquipmentRepeatedCategory(0), "<2"},
		{"two repeated stops", keyEquipmentRepeatedCategory(2), "2-3"},
		{"four repeated stops", keyEquipmentRepeatedCategory(4), ">3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

func TestKeyEquipmentMTBFCategoryUsesAverageGapInHours(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := keyEquipmentMTBFCategory([]time.Time{base, base.AddDate(0, 0, 17)}); got != "<430" {
		t.Fatalf("17-day average gap = %q, want <430", got)
	}
	if got := keyEquipmentMTBFCategory([]time.Time{base, base.AddDate(0, 0, 18)}); got != ">=430" {
		t.Fatalf("18-day average gap = %q, want >=430", got)
	}
	if got := keyEquipmentMTBFCategory([]time.Time{base}); got != "" {
		t.Fatalf("single failure date = %q, want blank", got)
	}
}

func TestKeyEquipmentMachineAgePrefersCommissioningDate(t *testing.T) {
	got := keyEquipmentMachineAgeCategory("1390/01/01", "1400/01/01", "1405/01/01")
	if got != "<=10سال" {
		t.Fatalf("age category = %q, want <=10سال", got)
	}
	got = keyEquipmentMachineAgeCategory("1394/01/01", "", "1405/01/02")
	if got != ">10سال" {
		t.Fatalf("manufacture-date fallback = %q, want >10سال", got)
	}
	if got = keyEquipmentMachineAgeCategory("", "", "1405/01/02"); got != "" {
		t.Fatalf("missing passport dates = %q, want blank", got)
	}
}

func TestKeyEquipmentHoursMatchesLegacyDurationFormats(t *testing.T) {
	cases := map[string]float64{"02:30": 2.5, "00:30": 0.5, "2": 2, "1.5": 1.5}
	for raw, want := range cases {
		got, ok := keyEquipmentHours(raw)
		if !ok || got != want {
			t.Fatalf("keyEquipmentHours(%q) = %v, %v; want %v, true", raw, got, ok, want)
		}
	}
}


func TestKeyEquipmentSimilarMachineCountRequiresCodeAndNameMatch(t *testing.T) {
	devices := []keyEquipmentDevice{
		{Cod: "MG001", Name: "ولتی گیج 1"},
		{Cod: "MG002", Name: "مولتی گیج 2"},
		{Cod: "MG003", Name: "ولتی گیج 3"},
		{Cod: "AR001", Name: "ولتی گیج 4"},
		{Cod: "MG004", Name: "دستگاه تراش 4"},
	}
	for _, device := range devices[:3] {
		if got := keyEquipmentSimilarMachineCount(devices, device); got != 3 {
			t.Errorf("%s similar machine count = %d, want 3", device.Cod, got)
		}
	}
	if got := keyEquipmentSimilarMachineCount(devices, devices[3]); got != 1 {
		t.Errorf("different code family count = %d, want 1", got)
	}
	if got := keyEquipmentSimilarMachineCount(devices, devices[4]); got != 1 {
		t.Errorf("different name family count = %d, want 1", got)
	}
}

func TestKeyEquipmentSimilarMachineRequiresSharedCodePrefixAndNameTokens(t *testing.T) {
	base := keyEquipmentDevice{Cod: "MG001", Name: "ولتی گیج 1"}
	if !keyEquipmentSimilarMachine(base, keyEquipmentDevice{Cod: "MG002", Name: "مولتی گیج 2"}) {
		t.Fatal("expected MG devices with shared meaningful name token to match")
	}
	if keyEquipmentSimilarMachine(base, keyEquipmentDevice{Cod: "AR002", Name: "ولتی گیج 2"}) {
		t.Fatal("devices with different code prefixes must not match")
	}
	if keyEquipmentSimilarMachine(base, keyEquipmentDevice{Cod: "MG003", Name: "دستگاه تراش 3"}) {
		t.Fatal("devices with unrelated names must not match")
	}
}
