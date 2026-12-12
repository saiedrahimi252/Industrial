package repair

import "testing"

func TestSplitInspectionTargetResults(t *testing.T) {
	input := "بازدید پیگیری خرابی‌های تکراری: خرابي بلبرنگ\nنتیجه بازدید مورد «خرابي بلبرنگ»: سالم"
	description, results := splitInspectionTargetResults(input)
	if description != "بازدید پیگیری خرابی‌های تکراری: خرابي بلبرنگ" {
		t.Fatalf("unexpected description: %q", description)
	}
	if len(results) != 1 || results[0].Target != "خرابي بلبرنگ" || results[0].Status != "سالم" {
		t.Fatalf("unexpected target results: %#v", results)
	}
}

func TestSplitInspectionTargetResultsPreservesOrdinaryNotes(t *testing.T) {
	input := "بازدید عمومی\nنتیجه بازدید مورد «یاتاقان»: سالم نیست"
	description, results := splitInspectionTargetResults(input)
	if description != input {
		t.Fatalf("ordinary notes changed: %q", description)
	}
	if len(results) != 0 {
		t.Fatalf("unexpected parsed results: %#v", results)
	}
}
