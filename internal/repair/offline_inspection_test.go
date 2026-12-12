package repair

import (
	"strings"
	"testing"
)

func TestBuildOfflineInspectionItemsWithoutRelatedHistoryReturnsNoGenericItems(t *testing.T) {
	got := buildOfflineInspectionItems("دستگاه فرز CNC با موتور، هیدرولیک و تابلو برق", nil, nil)
	if len(got) != 0 {
		t.Fatalf("expected no generic items without failure/repair history, got %v", got)
	}
}

func TestBuildOfflineInspectionItemsConvertsFailuresToPreventiveControls(t *testing.T) {
	got := buildOfflineInspectionItems(
		"دستگاه فرز CNC با موتور و سیستم هیدرولیک",
		[]string{
			"خرابی کلاچ اسپیندل",
			"فالت درایو اسپیندل ۲",
			"عدم چرخش میز",
			"نشتی روغن داخل جک‌ها و کلمپ ابزار",
			"قطع شدن آبصابون",
			"خرابی پلیسه‌کش",
		},
		nil,
	)
	joined := strings.Join(got, "\n")
	for _, want := range []string{"اسپیندل", "درایو", "میز یا پالت", "کلمپ و آنکلمپ", "مایع خنک‌کاری", "پلیسه‌گیری"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected generated preventive control containing %q; got %v", want, got)
		}
	}
	for _, forbidden := range []string{"پیگیری مجدد", "خرابی کلاچ اسپیندل", "فالت درایو اسپیندل", "قطع شدن آبصابون"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("raw repair follow-up was copied into checklist: %q; got %v", forbidden, got)
		}
	}
}

func TestBuildOfflineInspectionItemsIsLimitedToFifteen(t *testing.T) {
	profile := "CNC فرز موتور تابلو برق هیدرولیک پنوماتیک پمپ گیربکس نقاله روانکاری اسپیندل"
	failures := []string{
		"خرابی اسپیندل", "فالت درایو", "عدم چرخش میز", "فالت کلمپ ابزار",
		"نشتی آبصابون", "خرابی پلیسه کش", "نشتی باد", "نشتی روغن هیدرولیک",
		"گرفتگی گریس خور", "خرابی لامپ", "خرابی پمپ", "خرابی گیربکس",
		"خرابی نقاله", "خرابی موتور",
	}
	got := buildOfflineInspectionItems(profile, failures, nil)
	if len(got) > 15 {
		t.Fatalf("checklist must contain at most 15 items, got %d", len(got))
	}
}

func TestBuildOfflineInspectionItemsDoesNotRepeatExistingOrGeneratedItems(t *testing.T) {
	existing := []string{
		"بازدید ظاهری بدنه و اجزای قابل مشاهده از نظر ترک، شکستگی، خوردگی یا شل‌شدگی",
		"بررسی اسپیندل از نظر صدا، لرزش و افزایش دمای غیرعادی",
	}
	got := buildOfflineInspectionItems("دستگاه CNC", []string{"خرابی اسپیندل", "فالت اسپیندل"}, existing)
	for _, item := range got {
		if item == existing[0] || item == existing[1] {
			t.Fatalf("existing item was duplicated: %q", item)
		}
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
