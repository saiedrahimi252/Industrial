package repair

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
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
	if !strings.Contains(sheet, `rightToLeft="true"`) && !strings.Contains(sheet, `rightToLeft="1"`) {
		t.Error("FM107 sheet is not right-to-left")
	}
	for _, want := range []string{"لیست دستگاه ها", "كد سند : FM107", "K5:N5", "Q5:S5", "دستگاه اول", "A002", `r="8"`} {
		if !strings.Contains(sheet, want) {
			t.Errorf("FM107 worksheet does not contain %q", want)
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
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open workbook part %s: %v", file.Name, err)
		}
		body, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatalf("read workbook part %s: %v", file.Name, readErr)
		}
		sheet += string(body)
	}
	if !strings.Contains(sheet, `rightToLeft="true"`) && !strings.Contains(sheet, `rightToLeft="1"`) {
		t.Error("FM107 sheet is not right-to-left")
	}
	for _, want := range []string{"لیست دستگاه ها", "كد سند : FM107", "K5:N5", "Q5:S5", "دستگاه اول", "A002", `r="8"`} {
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

func TestMapFM107DeviceRowUsesExactTemplateColumnOrder(t *testing.T) {
	values := [20]string{
		"101", "سالن تولید 1", "C-101", "سازنده", "20", "1401", "SN-1", "1402",
		"کاتالوگ", "برق 220", "سایر", "برشی", "هیدرولیک", "روغن", "آب",
		"250", "140", "210", "فن", "توضیحات",
	}
	got := mapFM107DeviceRow(7, values)
	want := []string{
		"7", "سالن تولید 1", "101", "C-101", "سازنده", "20", "1401", "SN-1",
		"1402", "کاتالوگ", "برق 220", "سایر", "برشی", "هیدرولیک", "روغن",
		"آب", "250", "140", "210", "فن", "توضیحات",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d columns, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("FM107 column %d = %q, want %q", i+1, got[i], want[i])
		}
	}
}

func TestBuildFM107XLSXEmbedsLogoAndPrintLayout(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 20, G: 80, B: 140, A: 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	data, err := buildFM107XLSX([][]string{{"1", "دستگاه", "A001"}}, &fm107Logo{data: pngData.Bytes(), extension: ".png"})
	if err != nil {
		t.Fatalf("buildFM107XLSX() error = %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("xlsx is not a valid zip archive: %v", err)
	}
	files := map[string]string{}
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[file.Name] = string(body)
	}
	if _, ok := files["xl/media/image1.png"]; !ok {
		t.Fatal("tenant logo was not embedded in the workbook")
	}
	for _, want := range []string{"A1:B3", "C1:Q1", "K5:N5", "Q5:S5", "landscape", "fitToWidth"} {
		if !strings.Contains(files["xl/worksheets/sheet1.xml"], want) {
			t.Errorf("worksheet is missing FM107 layout element %q", want)
		}
	}
}
