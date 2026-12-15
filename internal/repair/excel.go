package repair

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/branding"
	"github.com/xuri/excelize/v2"
)

var passportExportHeaders = []string{
	"کد دستگاه", "نام دستگاه", "کشور سازنده", "شرکت سازنده", "عمر مفید",
	"تاریخ ساخت", "سریال دستگاه", "تاریخ راه‌اندازی", "وضعیت هنگام خرید",
	"اطلاعات فنی", "انرژی مصرفی", "سایر انرژی", "سیستم خنک‌کننده",
	"طول", "عرض", "ارتفاع", "تجهیزات جانبی", "شرح عملیات", "توضیحات",
	"کاربرد محصولات (JSON)",
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&apos;")
	return s
}

func excelColumn(n int) string {
	var out string
	for n > 0 {
		n--
		out = string(rune('A'+n%26)) + out
		n /= 26
	}
	return out
}

func buildPassportXLSX(headers []string, rows [][]string) ([]byte, error) {
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0" rightToLeft="1"/></sheetViews><sheetData>`)
	writeRow := func(rowNum int, values []string) {
		sheet.WriteString(`<row r="` + strconv.Itoa(rowNum) + `">`)
		for i, value := range values {
			ref := excelColumn(i+1) + strconv.Itoa(rowNum)
			sheet.WriteString(`<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">` + xmlEscape(value) + `</t></is></c>`)
		}
		sheet.WriteString(`</row>`)
	}
	writeRow(1, headers)
	for i, row := range rows {
		writeRow(i+2, row)
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	files := map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="FM107" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   sheet.String(),
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (h DeviceHandler) ExportPassport(w http.ResponseWriter, r *http.Request) {
	db, _, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// pooled: do not close company DB
	cod := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/devices/"), "/profile/export"))
	if cod == "" {
		http.NotFound(w, r)
		return
	}

	var name string
	if err := db.QueryRowContext(r.Context(), "SELECT name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&name); err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "device query failed", http.StatusInternalServerError)
		return
	}

	values := make([]string, 17)
	row := make([]string, 0, 20)
	row = append(row, cod, name)
	var cols [17]sql.NullString
	err = db.QueryRowContext(r.Context(),
		"SELECT manufacturer_country,manufacturer_company,useful_life,manufacture_date,serial_number,commissioning_date,purchase_condition,technical_info,energy_consumption,other_energy,cooling_system,dimensions_length,dimensions_width,dimensions_height,accessories,operation_description,notes FROM machine_passport WHERE device_cod=@p1",
		cod,
	).Scan(&cols[0], &cols[1], &cols[2], &cols[3], &cols[4], &cols[5], &cols[6], &cols[7], &cols[8], &cols[9], &cols[10], &cols[11], &cols[12], &cols[13], &cols[14], &cols[15], &cols[16])
	if err != nil && err != sql.ErrNoRows {
		http.Error(w, "passport query failed", http.StatusInternalServerError)
		return
	}
	for i := range cols {
		values[i] = cols[i].String
	}
	row = append(row, values...)

	var product sql.NullString
	if err := db.QueryRowContext(r.Context(), "SELECT product_flags FROM machine_product_usage WHERE device_cod=@p1", cod).Scan(&product); err == nil {
		row = append(row, product.String)
	} else {
		row = append(row, "")
	}

	xlsx, err := buildPassportXLSX(passportExportHeaders, [][]string{row})
	if err != nil {
		http.Error(w, "excel generation failed", http.StatusInternalServerError)
		return
	}
	filename := "FM107_" + cod + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="FM107_device.xlsx"; filename*=UTF-8''`+url.PathEscape(filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(xlsx)))
	_, _ = w.Write(xlsx)
}

// ExportAllPassports exports the passport data for every device in the selected company.
func (h DeviceHandler) ExportAllPassports(w http.ResponseWriter, r *http.Request) {
	db, _, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// pooled: do not close company DB

	rows, err := db.QueryContext(r.Context(), "SELECT d.cod,d.name,ISNULL(mp.central_goods_code,''),ISNULL(mp.manufacturer_company,''),ISNULL(mp.useful_life,''),ISNULL(mp.manufacture_date,''),ISNULL(mp.serial_number,''),ISNULL(mp.commissioning_date,''),ISNULL(mp.technical_info,''),ISNULL(mp.energy_consumption,''),ISNULL(mp.other_energy,''),ISNULL(mp.energy_cutting,''),ISNULL(mp.energy_hydraulic,''),ISNULL(mp.oil_consumption,''),ISNULL(mp.cooling_system,''),ISNULL(mp.dimensions_length,''),ISNULL(mp.dimensions_width,''),ISNULL(mp.dimensions_height,''),ISNULL(mp.accessories,''),ISNULL(mp.notes,'') FROM dastgahjadid d LEFT JOIN machine_passport mp ON mp.device_cod=d.cod ORDER BY CASE WHEN TRY_CONVERT(BIGINT,d.cod) IS NOT NULL THEN 0 ELSE 1 END, TRY_CONVERT(BIGINT,d.cod), d.cod")
	if err != nil {
		http.Error(w, "passport list query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	data := make([][]string, 0)
	for rows.Next() {
		var values [20]string
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			http.Error(w, "passport list read failed", http.StatusInternalServerError)
			return
		}
		data = append(data, mapFM107DeviceRow(len(data)+1, values))
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "passport list read failed", http.StatusInternalServerError)
		return
	}

	var logo *fm107Logo
	if imageData, extension, logoErr := branding.ReadLogoForRequest(r); logoErr == nil {
		if extension == ".png" || extension == ".jpg" || extension == ".jpeg" || extension == ".svg" {
			logo = &fm107Logo{data: imageData, extension: extension}
		}
	}
	xlsx, err := buildFM107XLSX(data, logo)
	if err != nil {
		http.Error(w, "excel generation failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=FM107_all_devices.xlsx")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(xlsx)))
	_, _ = w.Write(xlsx)
}

// mapFM107DeviceRow maps machine_passport values to the 21 FM107 columns.
func mapFM107DeviceRow(rowNumber int, values [20]string) []string {
	return []string{
		strconv.Itoa(rowNumber), values[1], values[0], values[2], values[3],
		values[4], values[5], values[6], values[7], values[8],
		values[9], values[10], values[11], values[12], values[13], values[14],
		values[15], values[16], values[17], values[18], values[19],
	}
}

// fm107Logo contains the current tenant logo in a spreadsheet-supported image format.
type fm107Logo struct {
	data      []byte
	extension string
}

// buildFM107XLSX creates the FM107 form as a self-contained workbook. It does not
// depend on an external template file, so the server only needs the compiled program.
func buildFM107XLSX(rows [][]string, logos ...*fm107Logo) ([]byte, error) {
	const sheetName = "FM107"
	book := excelize.NewFile()
	defer book.Close()
	defaultSheet := book.GetSheetName(0)
	if err := book.SetSheetName(defaultSheet, sheetName); err != nil {
		return nil, err
	}

	rtl, showGrid := true, false
	if err := book.SetSheetView(sheetName, 0, &excelize.ViewOptions{RightToLeft: &rtl, ShowGridLines: &showGrid}); err != nil {
		return nil, err
	}

	titleStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Family: "Tahoma", Size: 12, Bold: true},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{{Type: "left", Style: 1}, {Type: "right", Style: 1}, {Type: "top", Style: 1}, {Type: "bottom", Style: 1}},
	})
	if err != nil {
	\treturn nil, err
	}
	metaStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Family: "Tahoma", Size: 9, Bold: true},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center", WrapText: true},
		Border: []excelize.Border{{Type: "left", Style: 1}, {Type: "right", Style: 1}, {Type: "top", Style: 1}, {Type: "bottom", Style: 1}},
	})
	if err != nil {
	\treturn nil, err
	}
	headerStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Family: "Tahoma", Size: 9, Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9E2F3"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{{Type: "left", Style: 1}, {Type: "right", Style: 1}, {Type: "top", Style: 1}, {Type: "bottom", Style: 1}},
	})
	if err != nil {
	\treturn nil, err
	}
	dataStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Family: "Tahoma", Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{{Type: "left", Style: 1}, {Type: "right", Style: 1}, {Type: "top", Style: 1}, {Type: "bottom", Style: 1}},
	})
	if err != nil {
	\treturn nil, err
	}

	widths := []float64{7, 24, 12, 16, 20, 11, 14, 16, 15, 28, 12, 12, 10, 10, 12, 20, 11, 11, 11, 22, 24}
	for i, width := range widths {
		col := excelColumn(i + 1)
		if err := book.SetColWidth(sheetName, col, col, width); err != nil {
		return nil, err
	}
	}

	merges := [][2]string{
		{"A1:B3", "A1:B3"}, // reserved for the tenant logo
		{"C1", "Q1"}, {"R1", "U1"}, {"C2", "U2"},
		{"C3", "N3"}, {"O3", "U3"},
		{"A5", "A6"}, {"B5", "B6"}, {"C5", "C6"}, {"D5", "D6"},
		{"E5", "E6"}, {"F5", "F6"}, {"G5", "G6"}, {"H5", "H6"},
		{"I5", "I6"}, {"J5", "J6"}, {"O5", "O6"}, {"P5", "P6"},
		{"T5", "T6"}, {"U5", "U6"}, {"K5", "N5"}, {"Q5", "S5"},
	}
	for _, merge := range merges {
		if err := book.MergeCell(sheetName, merge[0], merge[1]); err != nil {
		return nil, err
	}
	}

	values := map[string]string{
		"C1": "لیست دستگاه ها / پرونده ی دستگاه ها (شناسنامه و مشخصات فني ماشين آلات)",
		"R1": "كد سند : FM107",
		"C2": "شماره بازنگری : 01",
		"C3": "تاریخ تهیه : 1401.07.15",
		"O3": "تاریخ بروز رسانی :",
		"A5": "ردیف", "B5": "نام دستگاه", "C5": "کد دستگاه", "D5": "کد کالای مرکزی",
		"E5": "شرکت سازنده", "F5": "عمر مفید", "G5": "تاریخ ساخت", "H5": "سریال دستگاه",
		"I5": "تاریخ راه اندازی", "J5": "کاتالوگ و اطلاعات فنی", "K5": "انرژی مصرفی",
		"O5": "روغن مصرفی", "P5": "سیستم خنک کننده تابلو برق", "Q5": "ابعاد",
		"T5": "تجهیزات جانبی", "U5": "توضیحات",
		"K6": "برق", "L6": "سایر", "M6": "برشی", "N6": "هیدرولیک",
		"Q6": "طول", "R6": "عرض", "S6": "ارتفاع",
	}
	for cell, value := range values {
		if err := book.SetCellStr(sheetName, cell, value); err != nil {
		return nil, err
	}
	}
	if err := book.SetCellStyle(sheetName, "A1", "B3", titleStyle); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(sheetName, "C1", "U1", titleStyle); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(sheetName, "C2", "U3", metaStyle); err != nil {
		return nil, err
	}
	if err := book.SetCellStyle(sheetName, "A5", "U6", headerStyle); err != nil {
		return nil, err
	}
	for rowIndex, row := range rows {
		rowNumber := rowIndex + 7
		for col := 0; col < 21; col++ {
			value := ""
			if col < len(row) {
	\t\t\tvalue = row[col]
	\t\t}
			if err := book.SetCellStr(sheetName, excelColumn(col+1)+strconv.Itoa(rowNumber), value); err != nil {
		return nil, err
	}
		}
		if err := book.SetCellStyle(sheetName, "A"+strconv.Itoa(rowNumber), "U"+strconv.Itoa(rowNumber), dataStyle); err != nil {
		return nil, err
	}
		if err := book.SetRowHeight(sheetName, rowNumber, 30); err != nil {
		return nil, err
	}
	}
	for row, height := range map[int]float64{1: 34, 2: 24, 3: 24, 4: 8, 5: 38, 6: 30} {
		if err := book.SetRowHeight(sheetName, row, height); err != nil {
		return nil, err
	}
	}

	if len(logos) > 0 && logos[0] != nil && len(logos[0].data) > 0 {
		ext := logos[0].extension
		if ext == ".jpeg" {
	\t\text = ".jpg"
	\t}
		if ext == ".png" || ext == ".jpg" || ext == ".svg" {
			if err := book.AddPictureFromBytes(sheetName, "A1", &excelize.Picture{
				Extension: ext, File: logos[0].data,
				Format: &excelize.GraphicOptions{AltText: "لوگوی شرکت", LockAspectRatio: true, ScaleX: 0.75, ScaleY: 0.75},
			}); err != nil { return nil, err }
		}
	}

	lastRow := 6 + len(rows)
	orientation, paperSize, fitWidth, fitHeight := "landscape", 9, 1, 0
	if err := book.SetPageLayout(sheetName, &excelize.PageLayoutOptions{
		Orientation: &orientation, Size: &paperSize, FitToWidth: &fitWidth, FitToHeight: &fitHeight,
	}); err != nil { return nil, err }
	fitToPage := true
	if err := book.SetSheetProps(sheetName, &excelize.SheetPropsOptions{FitToPage: &fitToPage}); err != nil {
		return nil, err
	}
	left, right, top, bottom, header, footer := 0.2, 0.2, 0.4, 0.4, 0.2, 0.2
	if err := book.SetPageMargins(sheetName, &excelize.PageLayoutMarginsOptions{
		Left: &left, Right: &right, Top: &top, Bottom: &bottom, Header: &header, Footer: &footer,
	}); err != nil { return nil, err }
	if err := book.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Area", RefersTo: fmt.Sprintf("%s!$A$1:$U$%d", sheetName, lastRow), Scope: sheetName,
	}); err != nil { return nil, err }
	if err := book.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Titles", RefersTo: sheetName + "!$5:$6", Scope: sheetName,
	}); err != nil { return nil, err }

	buf, err := book.WriteToBuffer()
	if err != nil {
	\treturn nil, err
	}
	return buf.Bytes(), nil
}
