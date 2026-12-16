package repair

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestWarehouseFM040ExportUsesReferenceTemplate(t *testing.T) {
	data, err := buildWarehouseFM040Excel([]warehousePrintPage{{Date: "1405/09/25"}})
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
}

func TestWarehousePrintPagesShareNumberForSameRequesterAndDay(t *testing.T) {
	requests := []warehouseRequestView{
		{ID: 42, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/25"},
		{ID: 39, RequesterUserID: 7, Requester: "علی رضا بیاتی", Date: "1405/09/25"},
		{ID: 55, RequesterUserID: 8, Requester: "کاربر دیگر", Date: "1405/09/25"},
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
