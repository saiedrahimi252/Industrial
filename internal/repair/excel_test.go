package repair

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBuildPassportXLSXIncludesEveryDeviceRow(t *testing.T) {
	headers := []string{"ردیف", "نام دستگاه", "کد دستگاه"}
	rows := [][]string{
		{"1", "دستگاه اول", "A001"},
		{"2", "دستگاه دوم", "A002"},
	}
	data, err := buildPassportXLSX(headers, rows)
	if err != nil {
		t.Fatalf("buildPassportXLSX() error = %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("xlsx is not a valid zip archive: %v", err)
	}
	var sheet string
	for _, file := range zr.File {
		if file.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open worksheet: %v", err)
		}
		body, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatalf("read worksheet: %v", readErr)
		}
		sheet = string(body)
		break
	}
	for _, want := range []string{"rightToLeft=\"1\"", "دستگاه اول", "A001", "دستگاه دوم", "A002", "r=\"3\""} {
		if !strings.Contains(sheet, want) {
			t.Errorf("worksheet does not contain %q", want)
		}
	}
}

func TestBuildFM107XLSXUsesGroupedHeadersAndDeviceRows(t *testing.T) {
	rows := [][]string{
		{"1", "دستگاه اول", "A001", "C001", "سازنده", "10", "1400", "S1", "1401", "مشخصات", "برق", "سایر", "", "", "", "فن", "100", "80", "70", "پمپ", "توضیح"},
		{"2", "دستگاه دوم", "A002", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", ""},
	}
	data, err := buildFM107XLSX(rows)
	if err != nil {
		t.Fatalf("buildFM107XLSX() error = %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("xlsx is not a valid zip archive: %v", err)
	}
	var sheet string
	for _, file := range zr.File {
		if file.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open worksheet: %v", err)
		}
		body, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatalf("read worksheet: %v", readErr)
		}
		sheet = string(body)
		break
	}
	for _, want := range []string{"rightToLeft=\"1\"", "لیست دستگاه ها", "كد سند : FM107", "K5:N5", "Q5:S5", "دستگاه اول", "A002", "r=\"8\""} {
		if !strings.Contains(sheet, want) {
			t.Errorf("FM107 worksheet does not contain %q", want)
		}
	}
}

func TestBuildFM107XLSXWritesCellsInColumnOrder(t *testing.T) {
	row := make([]string, 21)
	for i := range row {
		row[i] = "x"
	}
	data, err := buildFM107XLSX([][]string{row})
	if err != nil {
		t.Fatalf("buildFM107XLSX() error = %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("xlsx is not a valid zip archive: %v", err)
	}
	var sheet string
	for _, file := range zr.File {
		if file.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open worksheet: %v", err)
		}
		body, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatalf("read worksheet: %v", readErr)
		}
		sheet = string(body)
		break
	}
	last := -1
	for col := 1; col <= 21; col++ {
		cell := `r="` + excelColumn(col) + `7"`
		pos := strings.Index(sheet, cell)
		if pos < 0 {
			t.Fatalf("worksheet is missing cell %s", cell)
		}
		if pos <= last {
			t.Fatalf("cells are not in ascending column order at %s", cell)
		}
		last = pos
	}
}
