package repair

import "testing"

func TestAppendPreventiveInspectionProblemIncludesOnlyFollowUpStatuses(t *testing.T) {
	for _, status := range []string{"نیاز به بررسی", "نیاز به تعمیر", "خرابی بحرانی"} {
		got := appendPreventiveInspectionProblem(nil, "یاتاقان موتور", status)
		if len(got) != 1 || got[0] != "یاتاقان موتور" {
			t.Errorf("status %q should be listed as a follow-up, got %#v", status, got)
		}
	}
}

func TestAppendPreventiveInspectionProblemOmitsHealthyAndUnknownStatuses(t *testing.T) {
	for _, status := range []string{"سالم", "متوقف", "مشروط", "", "نامشخص"} {
		got := appendPreventiveInspectionProblem(nil, "یاتاقان موتور", status)
		if len(got) != 0 {
			t.Errorf("status %q should not be listed as a follow-up, got %#v", status, got)
		}
	}
}

func TestAppendPreventiveInspectionProblemIgnoresEmptyNames(t *testing.T) {
	got := appendPreventiveInspectionProblem(nil, "  ", "نیاز به تعمیر")
	if len(got) != 0 {
		t.Fatalf("empty component name should be ignored, got %#v", got)
	}
}
