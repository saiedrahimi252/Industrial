package repair

import (
	"fmt"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestWarehouseFM040TemplateIsBlankMaster(t *testing.T) {
	path, err := warehouseFM040TemplatePath()
	if err != nil { t.Fatal(err) }
	f, err := excelize.OpenFile(path)
	if err != nil { t.Fatal(err) }
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 { t.Fatal("FM040 master workbook has no worksheets") }
	sheet := sheets[0]

	// The master has fixed labels and headers in rows 7-10 and fixed row
	// numbers in column C. Only the item-entry cells must be blank.
	for row := warehouseFM040FirstDataRow; row < warehouseFM040FirstDataRow+warehouseFM040RowsPerSheet; row++ {
		for _, col := range []string{"D", "F", "G", "H", "I"} {
			cell := col + excelize.ToAlphaString(row)
			value, err := f.GetCellValue(sheet, cell)
			if err != nil { t.Fatal(err) }
			if value != "" { t.Errorf("master template data cell %s must be blank, got %q", cell, value) }
		}
		wantNumber := row - warehouseFM040FirstDataRow + 1
		gotNumber, err := f.GetCellValue(sheet, "C"+excelize.ToAlphaString(row))
		if err != nil { t.Fatal(err) }
		if gotNumber != fmt.Sprint(wantNumber) { t.Errorf("fixed row number at C%d: got %q, want %d", row, gotNumber, wantNumber) }
	}

	for _, cell := range []string{"A1", "B1", "H1", "C7", "C8", "C9", "C10", "D11", "F11", "I16", "C17"} {
		style, err := f.GetCellStyle(sheet, cell)
		if err != nil { t.Fatal(err) }
		if style == 0 { t.Errorf("expected source template formatting at %s", cell) }
	}
	pictureCells, err := f.GetPictureCells(sheet)
	if err != nil { t.Fatal(err) }
	if len(pictureCells) == 0 { t.Fatal("FM040 master template must retain its embedded logo/image") }
}

func TestFillWarehouseFM040SheetPreservesSourceFormatting(t *testing.T) {
	path, err := warehouseFM040TemplatePath()
	if err != nil { t.Fatal(err) }
	f, err := excelize.OpenFile(path)
	if err != nil { t.Fatal(err) }
	defer f.Close()

	sheet := f.GetSheetList()[0]
	beforeDataStyle, err := f.GetCellStyle(sheet, "D11")
	if err != nil { t.Fatal(err) }
	beforeHeader, err := f.GetCellValue(sheet, "D9")
	if err != nil { t.Fatal(err) }
	beforeSignatureStyle, err := f.GetCellStyle(sheet, "A13")
	if err != nil { t.Fatal(err) }

	page := warehouseFM040Line{
		request: warehouseRequestView{ID: 42, Requester: "درخواست‌کننده آزمایشی"},
		item: warehouseRequestItem{
			Code: "1181", Name: "قطعه آزمایشی", Unit: "عدد",
			RequestedQty: 2, DeviceCode: "DR003", DeviceName: "دستگاه آزمایشی",
			Availability: "available", IssuedQty: 2,
		},
	}
	if err := fillWarehouseFM040Sheet(f, sheet, "1405/09/23", []warehouseFM040Line{page}); err != nil { t.Fatal(err) }

	assertCell := func(cell, want string) {
		t.Helper()
		got, err := f.GetCellValue(sheet, cell)
		if err != nil { t.Fatal(err) }
		if got != want { t.Errorf("%s: got %q, want %q", cell, got, want) }
	}
	assertCell("H1", "شماره سند: FM040\\nشماره بازنگری: 00\\nتاریخ درخواست: 1405/09/23")
	assertCell("C11", "1")
	assertCell("D11", "قطعه آزمایشی\\nدرخواست #42 - درخواست‌کننده آزمایشی")
	assertCell("F11", "2")
	assertCell("G11", "عدد")
	assertCell("H11", "DR003 - دستگاه آزمایشی")
	assertCell("I11", "2")
	assertCell("D12", "")
	afterHeader, err := f.GetCellValue(sheet, "D9")
	if err != nil { t.Fatal(err) }
	if afterHeader != beforeHeader { t.Errorf("header changed: before %q, after %q", beforeHeader, afterHeader) }
	afterDataStyle, err := f.GetCellStyle(sheet, "D11")
	if err != nil { t.Fatal(err) }
	afterSignatureStyle, err := f.GetCellStyle(sheet, "A13")
	if err != nil { t.Fatal(err) }
	if afterDataStyle != beforeDataStyle { t.Errorf("data-cell style changed: before %d, after %d", beforeDataStyle, afterDataStyle) }
	if afterSignatureStyle != beforeSignatureStyle { t.Errorf("signature-cell style changed: before %d, after %d", beforeSignatureStyle, afterSignatureStyle) }
}

func TestWarehouseFM040PagesSplitBySixItems(t *testing.T) {
	requests := []warehouseRequestView{{ID: 1, Items: make([]warehouseRequestItem, 7)}}
	pages := warehouseFM040Pages(requests, "1405/09/23")
	if len(pages) != 2 { t.Fatalf("got %d pages, want 2", len(pages)) }
	if len(pages[0].Lines) != 6 || len(pages[1].Lines) != 1 {
		t.Fatalf("page sizes = %d and %d, want 6 and 1", len(pages[0].Lines), len(pages[1].Lines))
	}
}
