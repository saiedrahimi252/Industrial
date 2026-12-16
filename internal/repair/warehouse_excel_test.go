package repair

import (
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestWarehouseFM040TemplateIsBlankMaster(t *testing.T) {
	path, err := warehouseFM040TemplatePath()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		t.Fatal("FM040 master workbook has no worksheets")
	}
	sheet := sheets[0]

	for row := 7; row <= 12; row++ {
		for col := 1; col <= 9; col++ {
			cell, err := excelize.CoordinatesToCellName(col, row)
			if err != nil {
				t.Fatal(err)
			}
			value, err := f.GetCellValue(sheet, cell)
			if err != nil {
				t.Fatal(err)
			}
			if value != "" {
				t.Errorf("master template must stay blank at %s, got %q", cell, value)
			}
		}
	}

	for _, cell := range []string{"A1", "B1", "H1", "A4", "A5", "C5", "I5", "A6", "I6", "A13", "C13", "E13", "G13"} {
		style, err := f.GetCellStyle(sheet, cell)
		if err != nil {
			t.Fatal(err)
		}
		if style == 0 {
			t.Errorf("expected the source template formatting to exist at %s", cell)
		}
	}

	pictureCells, err := f.GetPictureCells(sheet)
	if err != nil {
		t.Fatal(err)
	}
	if len(pictureCells) == 0 {
		t.Fatal("FM040 master template must retain its embedded logo/image")
	}
}

func TestFillWarehouseFM040SheetPreservesSourceFormatting(t *testing.T) {
	path, err := warehouseFM040TemplatePath()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	sheet := f.GetSheetList()[0]
	beforeDataStyle, err := f.GetCellStyle(sheet, "A7")
	if err != nil {
		t.Fatal(err)
	}
	beforeSignatureStyle, err := f.GetCellStyle(sheet, "A13")
	if err != nil {
		t.Fatal(err)
	}

	page := warehousePrintPage{
		Date: "1405/09/23",
		Requests: []warehouseRequestView{{
			ID:        42,
			Requester: "درخواست‌کننده آزمایشی",
			Status:    "fulfilled",
			Items: []warehouseRequestItem{{
				Code:         "1181",
				Name:         "قطعه آزمایشی",
				Unit:         "عدد",
				RequestedQty: 2,
				DeviceCode:   "DR003",
				DeviceName:   "دستگاه آزمایشی",
				Availability: "available",
				IssuedQty:    2,
			}},
		}},
	}
	if err := fillWarehouseFM040Sheet(f, sheet, page); err != nil {
		t.Fatal(err)
	}

	assertCell := func(cell, want string) {
		t.Helper()
		got, err := f.GetCellValue(sheet, cell)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", cell, got, want)
		}
	}
	assertCell("H1", "شماره سند: FM040\nشماره بازنگری: 00\nتاریخ درخواست: 1405/09/23")
	assertCell("A7", "#42")
	assertCell("B7", "درخواست‌کننده آزمایشی")
	assertCell("C7", "قطعه آزمایشی")
	assertCell("D7", "1181")
	assertCell("E7", "2")
	assertCell("H7", "2")
	assertCell("A8", "")

	afterDataStyle, err := f.GetCellStyle(sheet, "A7")
	if err != nil {
		t.Fatal(err)
	}
	afterSignatureStyle, err := f.GetCellStyle(sheet, "A13")
	if err != nil {
		t.Fatal(err)
	}
	if afterDataStyle != beforeDataStyle {
		t.Errorf("data-cell style changed: before %d, after %d", beforeDataStyle, afterDataStyle)
	}
	if afterSignatureStyle != beforeSignatureStyle {
		t.Errorf("signature-cell style changed: before %d, after %d", beforeSignatureStyle, afterSignatureStyle)
	}
}
