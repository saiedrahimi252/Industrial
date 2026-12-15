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

	rows, err := db.QueryContext(r.Context(), "SELECT d.cod,d.name,ISNULL(mp.source_cod,''),ISNULL(mp.manufacturer_company,''),ISNULL(mp.useful_life,''),ISNULL(mp.manufacture_date,''),ISNULL(mp.serial_number,''),ISNULL(mp.commissioning_date,''),ISNULL(mp.technical_info,''),ISNULL(mp.energy_consumption,''),ISNULL(mp.other_energy,''),ISNULL(mp.cooling_system,''),ISNULL(mp.dimensions_length,''),ISNULL(mp.dimensions_width,''),ISNULL(mp.dimensions_height,''),ISNULL(mp.accessories,''),ISNULL(mp.notes,'') FROM dastgahjadid d LEFT JOIN machine_passport mp ON mp.device_cod=d.cod ORDER BY d.cod")
	if err != nil {
		http.Error(w, "passport list query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	headers := []string{
		"ردیف", "نام دستگاه", "کد دستگاه", "کد کالای مرکزی", "شرکت سازنده",
		"عمر مفید", "تاریخ ساخت", "سریال دستگاه", "تاریخ راه‌اندازی",
		"کاتالوگ و اطلاعات فنی", "برق", "سایر", "برشی", "هیدرولیک",
		"روغن مصرفی", "سیستم خنک‌کننده تابلو برق", "طول", "عرض", "ارتفاع",
		"تجهیزات جانبی", "توضیحات",
	}
	data := make([][]string, 0)
	for rows.Next() {
		var values [17]string
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			http.Error(w, "passport list read failed", http.StatusInternalServerError)
			return
		}
		data = append(data, []string{
			strconv.Itoa(len(data) + 1), values[1], values[0], values[2],
			values[3], values[4], values[5], values[6], values[7], values[8],
			values[9], values[10], "", "", "", values[11],
			values[12], values[13], values[14], values[15], values[16],
		})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "passport list read failed", http.StatusInternalServerError)
		return
	}

	xlsx, err := buildFM107XLSX(data)
	if err != nil {
		http.Error(w, "excel generation failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=FM107_all_devices.xlsx")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(xlsx)))
	_, _ = w.Write(xlsx)
}


// buildFM107XLSX creates the two-level, right-to-left FM107 sheet header.
func buildFM107XLSX(rows [][]string) ([]byte, error) {
	var sheet strings.Builder
	sheet.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><worksheet xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\"><sheetViews><sheetView workbookViewId=\"0\" rightToLeft=\"1\" showGridLines=\"0\"/></sheetViews><sheetFormatPr defaultRowHeight=\"24\"/><cols>")
	widths := []int{7, 24, 12, 16, 20, 11, 14, 16, 15, 28, 12, 12, 10, 10, 12, 20, 11, 11, 11, 22, 24}
	for i, width := range widths {
		sheet.WriteString("<col min=\"" + strconv.Itoa(i+1) + "\" max=\"" + strconv.Itoa(i+1) + "\" width=\"" + strconv.Itoa(width) + "\" customWidth=\"1\"/>")
	}
	sheet.WriteString("</cols><sheetData>")

	writeRow := func(row int, height int, cells map[int]string, style int) {
		sheet.WriteString("<row r=\"" + strconv.Itoa(row) + "\" ht=\"" + strconv.Itoa(height) + "\" customHeight=\"1\">")
		for col, value := range cells {
			ref := excelColumn(col) + strconv.Itoa(row)
			sheet.WriteString("<c r=\"" + ref + "\" s=\"" + strconv.Itoa(style) + "\" t=\"inlineStr\"><is><t xml:space=\"preserve\">" + xmlEscape(value) + "</t></is></c>")
		}
		sheet.WriteString("</row>")
	}

	writeRow(1, 36, map[int]string{1: "لیست دستگاه ها / پرونده ی دستگاه ها (شناسنامه و مشخصات فني ماشين آلات)", 18: "كد سند : FM107"}, 1)
	writeRow(2, 25, map[int]string{1: "شماره بازنگری : 01"}, 2)
	writeRow(3, 25, map[int]string{1: "تاریخ تهیه : 1401.07.15", 15: "تاریخ بروز رسانی :"}, 2)
	writeRow(4, 10, nil, 0)
	writeRow(5, 34, map[int]string{
		1: "ردیف", 2: "نام دستگاه", 3: "کد دستگاه", 4: "کد کالای مرکزی",
		5: "شرکت سازنده", 6: "عمر مفید", 7: "تاریخ ساخت", 8: "سریال دستگاه",
		9: "تاریخ راه اندازی", 10: "کاتالوگ و اطلاعات فنی",
		11: "انرژی مصرفی", 15: "روغن مصرفی", 16: "سیستم خنک کننده تابلو برق",
		17: "ابعاد", 20: "تجهیزات جانبی", 21: "توضیحات",
	}, 3)
	writeRow(6, 30, map[int]string{11: "برق", 12: "سایر", 13: "برشی", 14: "هیدرولیک", 17: "طول", 18: "عرض", 19: "ارتفاع"}, 3)
	for i, values := range rows {
		cells := make(map[int]string, len(values))
		for col, value := range values {
			cells[col+1] = value
		}
		writeRow(i+7, 34, cells, 4)
	}
	sheet.WriteString("</sheetData><mergeCells count=\"21\"><mergeCell ref=\"A1:Q1\"/><mergeCell ref=\"R1:U1\"/><mergeCell ref=\"A2:U2\"/><mergeCell ref=\"A3:N3\"/><mergeCell ref=\"O3:U3\"/>")
	for _, col := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "O", "P", "T", "U"} {
		sheet.WriteString("<mergeCell ref=\"" + col + "5:" + col + "6\"/>")
	}
	sheet.WriteString("<mergeCell ref=\"K5:N5\"/><mergeCell ref=\"Q5:S5\"/></mergeCells><pageMargins left=\"0.2\" right=\"0.2\" top=\"0.4\" bottom=\"0.4\" header=\"0.2\" footer=\"0.2\"/><pageSetup orientation=\"landscape\" paperSize=\"9\" fitToWidth=\"1\" fitToHeight=\"0\"/></worksheet>")

	files := map[string]string{
		"[Content_Types].xml": "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><Types xmlns=\"http://schemas.openxmlformats.org/package/2006/content-types\"><Default Extension=\"rels\" ContentType=\"application/vnd.openxmlformats-package.relationships+xml\"/><Default Extension=\"xml\" ContentType=\"application/xml\"/><Override PartName=\"/xl/workbook.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml\"/><Override PartName=\"/xl/worksheets/sheet1.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml\"/><Override PartName=\"/xl/styles.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml\"/></Types>",
		"_rels/.rels": "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><Relationships xmlns=\"http://schemas.openxmlformats.org/package/2006/relationships\"><Relationship Id=\"rId1\" Type=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument\" Target=\"xl/workbook.xml\"/></Relationships>",
		"xl/workbook.xml": "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><workbook xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\" xmlns:r=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships\"><sheets><sheet name=\"FM107\" sheetId=\"1\" r:id=\"rId1\"/></sheets></workbook>",
		"xl/_rels/workbook.xml.rels": "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><Relationships xmlns=\"http://schemas.openxmlformats.org/package/2006/relationships\"><Relationship Id=\"rId1\" Type=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet\" Target=\"worksheets/sheet1.xml\"/><Relationship Id=\"rId2\" Type=\"http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles\" Target=\"styles.xml\"/></Relationships>",
		"xl/styles.xml": "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?><styleSheet xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\"><fonts count=\"3\"><font><sz val=\"10\"/><name val=\"Tahoma\"/></font><font><b/><sz val=\"14\"/><name val=\"Tahoma\"/></font><font><b/><sz val=\"10\"/><name val=\"Tahoma\"/></font></fonts><fills count=\"3\"><fill><patternFill patternType=\"none\"/></fill><fill><patternFill patternType=\"gray125\"/></fill><fill><patternFill patternType=\"solid\"><fgColor rgb=\"FFD9E2F3\"/><bgColor indexed=\"64\"/></patternFill></fill></fills><borders count=\"2\"><border><left/><right/><top/><bottom/><diagonal/></border><border><left style=\"thin\"><color rgb=\"FF808080\"/></left><right style=\"thin\"><color rgb=\"FF808080\"/></right><top style=\"thin\"><color rgb=\"FF808080\"/></top><bottom style=\"thin\"><color rgb=\"FF808080\"/></bottom><diagonal/></border></borders><cellStyleXfs count=\"1\"><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\"/></cellStyleXfs><cellXfs count=\"5\"><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\" xfId=\"0\"/><xf numFmtId=\"0\" fontId=\"1\" fillId=\"0\" borderId=\"1\" xfId=\"0\" applyAlignment=\"1\"><alignment horizontal=\"center\" vertical=\"center\" wrapText=\"1\"/></xf><xf numFmtId=\"0\" fontId=\"2\" fillId=\"0\" borderId=\"1\" xfId=\"0\" applyAlignment=\"1\"><alignment horizontal=\"center\" vertical=\"center\" wrapText=\"1\"/></xf><xf numFmtId=\"0\" fontId=\"2\" fillId=\"2\" borderId=\"1\" xfId=\"0\" applyAlignment=\"1\"><alignment horizontal=\"center\" vertical=\"center\" wrapText=\"1\"/></xf><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"1\" xfId=\"0\" applyAlignment=\"1\"><alignment horizontal=\"center\" vertical=\"center\" wrapText=\"1\"/></xf></cellXfs></styleSheet>",
		"xl/worksheets/sheet1.xml": sheet.String(),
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
