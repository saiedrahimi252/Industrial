package repair

import (
	"reflect"
	"testing"
)

func TestParseAIInspectionContent(t *testing.T) {
	got, err := parseAIInspectionContent("{\"items\":[\"کنترل فشار روغن\",\"بررسی نشتی هیدرولیک\",\"کنترل فشار روغن\"]}")
	if err != nil {
		t.Fatalf("parseAIInspectionContent returned error: %v", err)
	}
	want := []string{"کنترل فشار روغن", "بررسی نشتی هیدرولیک"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected items: got %#v want %#v", got, want)
	}
}

func TestFilterUniqueAIInspectionItemsNormalizesPersianDigitsAndLetters(t *testing.T) {
	got := filterUniqueAIInspectionItems(
		[]string{"کنترل بلبرینگ ۶۰۰۲", "بررسی موتور"},
		[]string{"كنترل بلبرينگ 6002"},
	)
	want := []string{"بررسی موتور"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected unique items: got %#v want %#v", got, want)
	}
}
