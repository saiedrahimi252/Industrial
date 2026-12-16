package repair

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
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
	dateValue, _ := book.GetCellValue(sheet, "M5")
	numberValue, _ := book.GetCellValue(sheet, "M6")
	if dateValue != "1405/09/25" || numberValue != "12" {
		t.Fatalf("expected date and request number in value cells M5/M6, got M5=%q M6=%q; nearby cells J5=%q K5=%q M5=%q I5=%q J6=%q K6=%q M6=%q I6=%q", dateValue, numberValue, cellValue(t, book, sheet, "J5"), cellValue(t, book, sheet, "L5"), cellValue(t, book, sheet, "M5"), cellValue(t, book, sheet, "I5"), cellValue(t, book, sheet, "J6"), cellValue(t, book, sheet, "L6"), cellValue(t, book, sheet, "M6"), cellValue(t, book, sheet, "I6"))
	}
	name, err := book.GetCellValue(sheet, "C8")
	if err != nil {
		t.Fatalf("read requester name cell: %v", err)
	}
	if name != "نام درخواست کننده: علی رضا بیاتی" {
		t.Fatalf("expected requester name in FM040 form, got %q", name)
	}
}

func TestWarehousePrintPagesShareNumberForSameRequesterAndDay(t *testing.T) {
	requests := []warehouseRequestView{
		{ID: 42, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/25"},
		{ID: 55, RequesterUserID: 8, Requester: "کاربر دیگر", Date: "1405/09/25"},
		{ID: 39, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/25"},
		{ID: 12, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/24"},
	}

	pages := warehousePrintPages(requests, "1405/09/25")
	if len(pages) != 1 || len(pages[0].Requests) != 3 {
		t.Fatalf("expected one page with three requests, got %#v", pages)
	}

	got := pages[0].Requests
	if got[0].ExportNumber != 39 || got[1].ExportNumber != 39 {
		t.Fatalf("same requester/day must share the lowest request number 39; got %d and %d", got[0].ExportNumber, got[1].ExportNumber)
	}
	if got[2].ExportNumber != 55 {
		t.Fatalf("different requester must keep a separate number; got %d", got[2].ExportNumber)
	}
	if got[0].ID != 42 || got[1].ID != 39 {
		t.Fatal("grouping must not change the underlying request IDs")
	}
}

func TestWarehousePrintPagesUseFiveCompleteFM040FormsPerSheet(t *testing.T) {
	requests := []warehouseRequestView{
		{ID: 10, RequesterUserID: 1, Date: "1405/09/25"},
		{ID: 11, RequesterUserID: 1, Date: "1405/09/25"},
		{ID: 12, RequesterUserID: 1, Date: "1405/09/25"},
		{ID: 13, RequesterUserID: 1, Date: "1405/09/25"},
		{ID: 14, RequesterUserID: 1, Date: "1405/09/25"},
	}
	pages := warehousePrintPages(requests, "1405/09/25")
	if len(pages) != 1 || len(pages[0].Requests) != 5 {
		t.Fatalf("expected all five requests from the same requester/day on one sheet, got %#v", pages)
	}
	for _, page := range pages {
		for _, request := range page.Requests {
			if request.ExportNumber != 10 {
				t.Fatalf("all requests by the same user/day must share number 10, got %d", request.ExportNumber)
			}
		}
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
