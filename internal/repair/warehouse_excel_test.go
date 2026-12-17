package repair

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestWarehouseFM040ExportUsesReferenceTemplate(t *testing.T) {
	data, err := buildWarehouseFM040Excel([]warehousePrintPage{{Date: "1405/09/25", Requests: []warehouseRequestView{{Requester: "علی رضا بیاتی", ExportNumber: 12}}}})
	if err != nil {
		t.Fatalf("build FM040 workbook from reference template: %v", err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open generated FM040 workbook: %v", err)
	}
	defer book.Close()
	if len(book.GetSheetList()) == 0 {
		t.Fatal("generated FM040 workbook has no worksheets")
	}
	sheet := book.GetSheetList()[0]
	dateLabel, _ := book.GetCellValue(sheet, "J5")
	numberLabel, _ := book.GetCellValue(sheet, "J6")
	if dateLabel == "1405/09/25" || numberLabel == "12" || dateLabel == "" || numberLabel == "" {
		t.Fatalf("FM040 labels must remain intact; J5=%q J6=%q", dateLabel, numberLabel)
	}
	dateValue, _ := book.GetCellValue(sheet, "J5")
	numberValue, _ := book.GetCellValue(sheet, "J6")
	if dateValue != "تاریخ درخواست: 1405/09/25" || numberValue != "شماره درخواست: 12" {
		t.Fatalf("expected labeled date and request number in J5/J6, got %q/%q", dateValue, numberValue)
	}
	name, err := book.GetCellValue(sheet, "C8")
	if err != nil {
		t.Fatalf("read requester name cell: %v", err)
	}
	if name != "نام درخواست کننده: علی رضا بیاتی" {
		t.Fatalf("expected requester name in FM040 form, got %q", name)
	}
}

func TestWarehousePrintPagesMergeAllItemsForRequesterAndDay(t *testing.T) {
	requests := []warehouseRequestView{
		{ID: 42, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/25", Items: []warehouseRequestItem{{Name: "صفحه استیل بر مینی"}}},
		{ID: 55, RequesterUserID: 8, Requester: "کاربر دیگر", Date: "1405/09/25", Items: []warehouseRequestItem{{Name: "قلم دیگر"}}},
		{ID: 39, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/25", Items: []warehouseRequestItem{{Name: "بلبرینگ 6206"}}},
		{ID: 12, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/24", Items: []warehouseRequestItem{{Name: "روز دیگر"}}},
	}
	pages := warehousePrintPages(requests, "1405/09/25")
	if len(pages) != 1 || len(pages[0].Requests) != 2 {
		t.Fatalf("expected two requester forms on one page, got %#v", pages)
	}
	got := pages[0].Requests
	if got[0].ExportNumber != 39 || got[0].ID != 39 || len(got[0].Items) != 2 {
		t.Fatalf("same requester/day items were not merged under lowest request number: %#v", got[0])
	}
	if got[0].Items[0].Name != "صفحه استیل بر مینی" || got[0].Items[1].Name != "بلبرینگ 6206" {
		t.Fatalf("merged item order changed: %#v", got[0].Items)
	}
	if got[1].ExportNumber != 55 || len(got[1].Items) != 1 {
		t.Fatalf("different requester must remain separate: %#v", got[1])
	}
}

func TestWarehousePrintPagesSplitLongRequesterIntoFiveLineForms(t *testing.T) {
	first := warehouseRequestView{ID: 36, RequesterUserID: 1, Requester: "علی رضا بیاتی", Date: "1405/09/25"}
	second := first
	second.ID = 37
	for i := 0; i < 2; i++ {
		first.Items = append(first.Items, warehouseRequestItem{Name: "قلم"})
	}
	for i := 0; i < 9; i++ {
		second.Items = append(second.Items, warehouseRequestItem{Name: "قلم"})
	}
	pages := warehousePrintPages([]warehouseRequestView{first, second}, "1405/09/25")
	if len(pages) != 1 || len(pages[0].Requests) != 3 {
		t.Fatalf("eleven items should fill three forms, got %#v", pages)
	}
	want := []int{5, 5, 1}
	for i, form := range pages[0].Requests {
		if len(form.Items) != want[i] {
			t.Errorf("form %d has %d item rows, want %d", i+1, len(form.Items), want[i])
		}
		if form.ExportNumber != 36 {
			t.Errorf("form %d has request number %d, want 36", i+1, form.ExportNumber)
		}
	}
}

func TestWarehousePrintPagesKeepFiveFormsPerSheet(t *testing.T) {
	requests := make([]warehouseRequestView, 11)
	for i := range requests {
		requests[i] = warehouseRequestView{ID: int64(i + 1), RequesterUserID: int64(i + 1), Requester: string(rune('A' + i)), Date: "1405/09/25"}
	}
	pages := warehousePrintPages(requests, "1405/09/25")
	if len(pages) != 3 || len(pages[0].Requests) != 5 || len(pages[1].Requests) != 5 || len(pages[2].Requests) != 1 {
		t.Fatalf("expected sheets with 5, 5, and 1 forms, got %#v", pages)
	}
}

func cellValue(t *testing.T, book *excelize.File, sheet, cell string) string {
	t.Helper()
	value, err := book.GetCellValue(sheet, cell)
	if err != nil {
		t.Fatalf("read %s: %v", cell, err)
	}
	return value
}

func TestWarehouseFM040CentersTextAndKeepsDateAndNumber(t *testing.T) {
	data, err := buildWarehouseFM040Excel([]warehousePrintPage{{Date: "1405/09/26", Requests: []warehouseRequestView{{Requester: "کاربر آزمایشی", ExportNumber: 123, Items: []warehouseRequestItem{{Name: "کالای ناموجود", Availability: "unavailable"}, {Name: "کالای موجود", Availability: "available", IssuedQty: 2}}}}}})
	if err != nil {
		t.Fatalf("build FM040 workbook: %v", err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open generated workbook: %v", err)
	}
	defer book.Close()
	sheet := book.GetSheetList()[0]
	if got := cellValue(t, book, sheet, "I11"); got != "موجود نیست" {
		t.Fatalf("unavailable item must show موجود نیست in issued quantity, got %q", got)
	}
	if got := cellValue(t, book, sheet, "I12"); got != "2" {
		t.Fatalf("available item must retain issued quantity, got %q", got)
	}
	for cell, want := range map[string]string{"J5": "تاریخ درخواست: 1405/09/26", "J6": "شماره درخواست: 123"} {
		got, err := book.GetCellValue(sheet, cell)
		if err != nil || got != want {
			t.Fatalf("%s: got %q, want %q (err=%v)", cell, got, want, err)
		}
		styleID, err := book.GetCellStyle(sheet, cell)
		if err != nil {
			t.Fatalf("read style %s: %v", cell, err)
		}
		style, err := book.GetStyle(styleID)
		if err != nil {
			t.Fatalf("read style definition %s: %v", cell, err)
		}
		if style.Alignment == nil || style.Alignment.Horizontal != "center" || style.Alignment.Vertical != "center" {
			t.Errorf("%s is not centered: %#v", cell, style.Alignment)
		}
	}
}
