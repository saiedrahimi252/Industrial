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
