package repair

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/branding"
	"github.com/xuri/excelize/v2"
)

func warehouseExcelStatus(status string) string {
	switch status {
	case "deleted":
		return "حذف‌شده"
	case "pending":
		return "در انتظار بررسی"
	case "partially_reviewed":
		return "بررسی ناقص"
	case "fulfilled":
		return "تحویل کامل"
	case "partially_fulfilled":
		return "تحویل ناقص"
	case "unavailable":
		return "کالا موجود نیست"
	default:
		return status
	}
}

// ExportDaily produces the FM040 workbook for one warehouse request date.
func (h WarehouseRequestHandler) ExportDaily(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.database(r)
	if err != nil || !allowed(s, "warehouse.review") {
		http.Error(w, "فقط کاربران مجاز به بررسی درخواست‌های انبار می‌توانند خروجی اکسل بگیرند.", http.StatusForbidden)
		return
	}
	if err := ensureWarehouseRequestSchema(db); err != nil {
		http.Error(w, "ساختار اطلاعات درخواست انبار آماده نیست.", http.StatusInternalServerError)
		return
	}
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if len(date) != 10 || date[4] != '/' || date[7] != '/' {
		http.Error(w, "تاریخ انتخاب‌شده معتبر نیست.", http.StatusBadRequest)
		return
	}
	requests, err := loadWarehouseRequests(r, db, s, true)
	if err != nil {
		http.Error(w, "بارگذاری درخواست‌های روزانه انجام نشد.", http.StatusInternalServerError)
		return
	}
	pages := warehousePrintPages(requests, date)
	if len(pages) == 0 {
		http.Error(w, "برای این تاریخ درخواستی ثبت نشده است.", http.StatusNotFound)
		return
	}

	f := excelize.NewFile()
	defer f.Close()
	defaultSheet := f.GetSheetName(0)
	for pageIndex, page := range pages {
		sheet := fmt.Sprintf("FM040-%d", pageIndex+1)
		if pageIndex == 0 {
			if err := f.SetSheetName(defaultSheet, sheet); err != nil {
				http.Error(w, "ساخت فایل اکسل انجام نشد.", http.StatusInternalServerError)
				return
			}
		} else if _, err := f.NewSheet(sheet); err != nil {
			http.Error(w, "ساخت فایل اکسل انجام نشد.", http.StatusInternalServerError)
			return
		}
		if err := buildWarehouseExcelPage(f, sheet, page, r); err != nil {
			http.Error(w, "ساخت فرم اکسل انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	f.SetActiveSheet(0)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=FM040-%s.xlsx", strings.ReplaceAll(date, "/", "-")))
	w.Header().Set("Cache-Control", "no-store")
	if err := f.Write(w); err != nil {
		return
	}
}

// buildWarehouseExcelPage keeps the FM040 source layout: fixed six request rows,
// fixed signature area at rows 13-14, and the original nine-column structure.
func buildWarehouseExcelPage(f *excelize.File, sheet string, page warehousePrintPage, r *http.Request) error {
	widths := map[string]float64{"A": 11, "B": 16, "C": 28, "D": 13, "E": 14, "F": 10, "G": 25, "H": 14, "I": 17}
	for col, width := range widths {
		if err := f.SetColWidth(sheet, col, col, width); err != nil {
			return err
		}
	}
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 16, Family: "Tahoma"}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", ReadingOrder: 2}})
	metaStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Size: 9, Family: "Tahoma"}, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center", ReadingOrder: 2}, Border: []excelize.Border{{Type: "bottom", Color: "777777", Style: 1}}})
	groupStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 10, Family: "Tahoma"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"D6D6D6"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true, ReadingOrder: 2}, Border: []excelize.Border{{Type: "left", Color: "222222", Style: 1}, {Type: "right", Color: "222222", Style: 1}, {Type: "top", Color: "222222", Style: 1}, {Type: "bottom", Color: "222222", Style: 1}}})
	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 9, Family: "Tahoma"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"E5E5E5"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true, ReadingOrder: 2}, Border: []excelize.Border{{Type: "left", Color: "222222", Style: 1}, {Type: "right", Color: "222222", Style: 1}, {Type: "top", Color: "222222", Style: 1}, {Type: "bottom", Color: "222222", Style: 1}}})
	cellStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Size: 8, Family: "Tahoma"}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true, ReadingOrder: 2}, Border: []excelize.Border{{Type: "left", Color: "222222", Style: 1}, {Type: "right", Color: "222222", Style: 1}, {Type: "top", Color: "222222", Style: 1}, {Type: "bottom", Color: "222222", Style: 1}}})
	signStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 9, Family: "Tahoma"}, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "top", WrapText: true, ReadingOrder: 2}, Border: []excelize.Border{{Type: "left", Color: "222222", Style: 1}, {Type: "right", Color: "222222", Style: 1}, {Type: "top", Color: "222222", Style: 1}, {Type: "bottom", Color: "222222", Style: 1}}})

	_ = f.MergeCell(sheet, "A1", "A3")
	_ = f.MergeCell(sheet, "B1", "G1")
	_ = f.MergeCell(sheet, "H1", "I3")
	_ = f.SetCellValue(sheet, "H1", "شماره سند: FM040\nشماره بازنگری: 00\nتاریخ درخواست: "+page.Date)
	_ = f.SetCellValue(sheet, "B1", "درخواست کالا از انبار")
	_ = f.SetCellStyle(sheet, "H1", "I3", metaStyle)
	_ = f.SetCellStyle(sheet, "B1", "G1", titleStyle)
	_ = f.SetRowHeight(sheet, 1, 25)
	_ = f.SetRowHeight(sheet, 2, 8)
	_ = f.SetRowHeight(sheet, 3, 8)
	_ = f.MergeCell(sheet, "A4", "I4")
	_ = f.SetCellValue(sheet, "A4", "واحد درخواست‌کننده: تعمیرات")
	_ = f.SetCellStyle(sheet, "A4", "I4", metaStyle)
	_ = f.MergeCell(sheet, "A5", "B5")
	_ = f.MergeCell(sheet, "C5", "H5")
	_ = f.SetCellValue(sheet, "A5", "مشخصات درخواست")
	_ = f.SetCellValue(sheet, "C5", "مشخصات اقلام درخواست و تحویل انبار")
	_ = f.SetCellValue(sheet, "I5", "وضعیت درخواست")
	_ = f.SetCellStyle(sheet, "A5", "I5", groupStyle)
	_ = f.SetRowHeight(sheet, 5, 22)
	headers := []string{"شماره درخواست", "درخواست‌کننده", "شرح کالا", "کد کالا", "مقدار درخواستی", "واحد", "محل مصرف", "مقدار تحویلی", "وضعیت"}
	for i, value := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 6)
		_ = f.SetCellValue(sheet, cell, value)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}
	_ = f.SetRowHeight(sheet, 6, 32)

	// Style all six rows, including unused rows, so the grid stays identical
	// when a day has fewer than six requests.
	for row := 7; row <= 12; row++ {
		_ = f.SetRowHeight(sheet, row, 58)
		for col := 1; col <= 9; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			_ = f.SetCellValue(sheet, cell, "")
			_ = f.SetCellStyle(sheet, cell, cell, cellStyle)
		}
	}
	for i, request := range page.Requests {
		row := i + 7
		descriptions, codes, quantities, units, devices, issued := make([]string, 0), make([]string, 0), make([]string, 0), make([]string, 0), make([]string, 0), make([]string, 0)
		for _, item := range request.Items {
			name := item.Name
			if item.Deleted {
				name += " (حذف‌شده)"
			}
			if item.ReviewerNote != "" {
				name += "\nتوضیح: " + item.ReviewerNote
			}
			if item.Availability == "unavailable" {
				name += "\nناموجود"
			}
			if item.Availability == "pending" {
				name += "\nدر انتظار بررسی"
			}
			descriptions = append(descriptions, name)
			codes = append(codes, item.Code)
			quantities = append(quantities, fmt.Sprintf("%g", item.RequestedQty))
			units = append(units, item.Unit)
			devices = append(devices, strings.TrimSpace(item.DeviceCode+" - "+item.DeviceName))
			if item.Availability == "available" {
				issued = append(issued, fmt.Sprintf("%g", item.IssuedQty))
			} else {
				issued = append(issued, "—")
			}
		}
		values := []any{fmt.Sprintf("#%d", request.ID), request.Requester, strings.Join(descriptions, "\n────────\n"), strings.Join(codes, "\n"), strings.Join(quantities, "\n"), strings.Join(units, "\n"), strings.Join(devices, "\n"), strings.Join(issued, "\n"), warehouseExcelStatus(request.Status)}
		for col, value := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)
			_ = f.SetCellValue(sheet, cell, value)
		}
	}

	// The source FM040 form reserves rows 13-14 for signatures regardless
	// of the number of requests in the sheet.
	for col, label := range []string{"نام و امضاء درخواست‌کننده:", "نام و امضاء تأییدکننده:", "نام و امضاء تحویل‌گیرنده:", "نام و امضاء انباردار:"} {
		startCol := col*2 + 1
		endCol := startCol + 1
		if col == 3 {
			endCol = 9
		}
		start, _ := excelize.CoordinatesToCellName(startCol, 13)
		end, _ := excelize.CoordinatesToCellName(endCol, 14)
		_ = f.MergeCell(sheet, start, end)
		_ = f.SetCellValue(sheet, start, label)
		_ = f.SetCellStyle(sheet, start, end, signStyle)
	}
	_ = f.SetRowHeight(sheet, 13, 38)
	_ = f.SetRowHeight(sheet, 14, 18)
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{Size: warehouseIntPtr(11), Orientation: warehouseStringPtr("portrait"), FitToWidth: warehouseIntPtr(1), FitToHeight: warehouseIntPtr(1)})
	_ = f.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{Left: warehouseFloatPtr(0.16), Right: warehouseFloatPtr(0.16), Top: warehouseFloatPtr(0.16), Bottom: warehouseFloatPtr(0.16), Header: warehouseFloatPtr(0), Footer: warehouseFloatPtr(0)})
	_ = f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: warehouseBoolPtr(true)})
	if data, ext, err := branding.ReadLogoForRequest(r); err == nil && (ext == ".png" || ext == ".jpg") {
		pictureExt := strings.TrimPrefix(ext, ".")
		_ = f.AddPictureFromBytes(sheet, "A1", &excelize.Picture{Extension: "." + pictureExt, File: data, Format: &excelize.GraphicOptions{ScaleX: 0.55, ScaleY: 0.55, LockAspectRatio: true}})
	}
	return nil
}

func warehouseBoolPtr(v bool) *bool {
	return &v
}

func warehouseIntPtr(v int) *int {
	return &v
}

func warehouseFloatPtr(v float64) *float64 {
	return &v
}

func warehouseStringPtr(v string) *string {
	return &v
}
