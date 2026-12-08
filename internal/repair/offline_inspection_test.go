package repair

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildOfflineInspectionItemsUsesDeviceProfileAndHistory(t *testing.T) {
	got := buildOfflineInspectionItems(
		"دستگاه فرز CNC با موتور و سیستم هیدرولیک",
		[]string{"نشتی روغن هیدرولیک"},
		[]string{"کنترل صدا و لرزش غیرعادی دستگاه در شرایط کار عادی و ایمن"},
	)
	joined := ""
	for _, item := range got {
		joined += item + "\n"
	}
	for _, want := range []string{"اسپیندل", "موتور", "هیدرولیک", "پیگیری مجدد"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected generated checklist to include %q; got %v", want, got)
		}
	}
	if len(got) > 50 {
		t.Fatalf("too many checklist items: %d", len(got))
	}
}

func TestBuildOfflineInspectionItemsDoesNotDuplicateExistingItems(t *testing.T) {
	got := buildOfflineInspectionItems("دستگاه عمومی", nil, []string{
		"بازدید ظاهری بدنه و اجزای قابل مشاهده از نظر ترک، شکستگی، خوردگی یا شل‌شدگی",
	})
	if len(got) == 0 {
		t.Fatal("expected other generic checklist items")
	}
	for _, item := range got {
		if item == "بازدید ظاهری بدنه و اجزای قابل مشاهده از نظر ترک، شکستگی، خوردگی یا شل‌شدگی" {
			t.Fatal("existing checklist item was duplicated")
		}
	}
}

func TestOfflineChecklistFilteringIsStable(t *testing.T) {
	got := filterUniqueAIInspectionItems([]string{"بررسی موتور", "بررسی موتور", "کنترل پمپ"}, nil)
	want := []string{"بررسی موتور", "کنترل پمپ"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestSafetyInspectionItemsAreMarkedCritical(t *testing.T) {
	if !isCriticalInspectionItem("بررسی سلامت حفاظ‌ها و توقف اضطراری") {
		t.Fatal("safety inspection item should be critical")
	}
	if isCriticalInspectionItem("کنترل سطح روغن گیربکس") {
		t.Fatal("ordinary maintenance item should not be critical")
	}
}
