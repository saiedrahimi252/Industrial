package repair

import (
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestWarehouseFM040ReferenceTemplateCanBeOpenedAndMapped(t *testing.T) {
	path, err := findWarehouseFM040Template()
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("open reference workbook: %v", err)
	}
	defer book.Close()

	sheets := book.GetSheetList()
	if len(sheets) == 0 {
		t.Fatal("reference workbook has no worksheets")
	}
	columns, err := findWarehouseFM040Columns(book, sheets[0])
	if err != nil {
		t.Fatalf("map reference workbook headers: %v", err)
	}
	rows, err := book.GetRows(sheets[0])
	if err != nil {
		t.Fatalf("read reference worksheet: %v", err)
	}
	if len(rows) < columns.headerRow+6 {
		t.Fatalf("reference worksheet has %d rows; six request rows after header row %d are required", len(rows), columns.headerRow)
	}
}
