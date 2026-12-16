package repair

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

const warehouseFM040TemplateName = "درخواست کالا از انبارFM040.xlsx"

const warehouseFM040FirstDataRow = 11
const warehouseFM040RowsPerSheet = 6

type warehouseFM040Line struct { request warehouseRequestView; item warehouseRequestItem }

type warehouseTemplatePicture struct {
	cell    string
	picture excelize.Picture
}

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

// warehouseFM040TemplatePath locates the untouched FM040 workbook committed at
// the repository root. The executable directory is checked first so the
// Windows service does not depend on its process working directory.
func warehouseFM040TemplatePath() (string, error) {
	var candidates []string
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), warehouseFM040TemplateName))
	}
	if workingDir, err := os.Getwd(); err == nil {
		for dir := workingDir; ; dir = filepath.Dir(dir) {
			candidates = append(candidates, filepath.Join(dir, warehouseFM040TemplateName))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}

	seen := make(map[string]bool)
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("FM040 template %q was not found beside the executable or in its parent directories", warehouseFM040TemplateName)
}

func warehouseTemplatePictures(f *excelize.File, sheet string) ([]warehouseTemplatePicture, error) {
	cells, err := f.GetPictureCells(sheet)
	if err != nil {
		return nil, err
	}
	var pictures []warehouseTemplatePicture
	for _, cell := range cells {
		items, err := f.GetPictures(sheet, cell)
		if err != nil {
			return nil, err
		}
		for _, picture := range items {
			pictures = append(pictures, warehouseTemplatePicture{cell: cell, picture: picture})
		}
	}
	return pictures, nil
}

// copyWarehouseTemplatePictures duplicates the original workbook's embedded
// logo/images because excelize.CopySheet intentionally does not copy drawings.
func copyWarehouseTemplatePictures(f *excelize.File, targetSheet string, pictures []warehouseTemplatePicture) error {
	for _, item := range pictures {
		picture := item.picture
		if err := f.AddPictureFromBytes(targetSheet, item.cell, &picture); err != nil {
			return err
		}
	}
	return nil
}

// ExportDaily fills the committed, untouched FM040 workbook for one request date.
// It deliberately does not recreate styles, merges, dimensions, or print setup.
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
	requestPages := warehousePrintPages(requests, date)
	if len(requestPages) == 0 {
		http.Error(w, "برای این تاریخ درخواستی ثبت نشده است.", http.StatusNotFound)
		return
	}
	var dayRequests []warehouseRequestView
	for _, requestPage := range requestPages { dayRequests = append(dayRequests, requestPage.Requests...) }
	pages := warehouseFM040Pages(dayRequests, date)

	templatePath, err := warehouseFM040TemplatePath()
	if err != nil {
		http.Error(w, "فایل قالب اصلی FM040 در کنار برنامه پیدا نشد.", http.StatusInternalServerError)
		return
	}
	f, err := excelize.OpenFile(templatePath)
	if err != nil {
		http.Error(w, "باز کردن قالب اصلی FM040 انجام نشد.", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	sheetNames := f.GetSheetList()
	if len(sheetNames) == 0 {
		http.Error(w, "قالب اصلی FM040 فاقد برگه است.", http.StatusInternalServerError)
		return
	}
	templateSheet := sheetNames[0]
	templateIndex, indexErr := f.GetSheetIndex(templateSheet)
	if indexErr != nil || templateIndex < 0 {
		http.Error(w, "برگه اصلی قالب FM040 پیدا نشد.", http.StatusInternalServerError)
		return
	}
	pictures, err := warehouseTemplatePictures(f, templateSheet)
	if err != nil {
		http.Error(w, "خواندن تصویرهای قالب اصلی FM040 انجام نشد.", http.StatusInternalServerError)
		return
	}

	// Keep only the first master worksheet. Save its images, then temporarily
	// remove them while copying: Excelize CopySheet does not support sheets
	// containing drawing objects. The original images are restored on every
	// generated worksheet after all copies have been made.
	for _, name := range sheetNames[1:] {
		if err := f.DeleteSheet(name); err != nil {
			http.Error(w, "آماده‌سازی برگه‌های فایل اکسل انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	pictureCells := make(map[string]bool)
	for _, item := range pictures {
		pictureCells[item.cell] = true
	}
	for cell := range pictureCells {
		if err := f.DeletePicture(templateSheet, cell); err != nil {
			http.Error(w, "آماده‌سازی تصویرهای قالب FM040 انجام نشد.", http.StatusInternalServerError)
			return
		}
	}

	pageSheets := make([]string, 0, len(pages))
	pageSheets = append(pageSheets, templateSheet)
	for pageIndex := 1; pageIndex < len(pages); pageIndex++ {
		sheet := fmt.Sprintf("FM040-%d", pageIndex+1)
		newIndex, err := f.NewSheet(sheet)
		if err != nil {
			http.Error(w, "ساخت برگه جدید در فایل اکسل انجام نشد.", http.StatusInternalServerError)
			return
		}
		if err := f.CopySheet(templateIndex, newIndex); err != nil {
			http.Error(w, "کپی قالب اصلی FM040 انجام نشد.", http.StatusInternalServerError)
			return
		}
		pageSheets = append(pageSheets, sheet)
	}

	for _, sheet := range pageSheets {
		if err := copyWarehouseTemplatePictures(f, sheet, pictures); err != nil {
			http.Error(w, "کپی تصویرهای قالب FM040 انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	for pageIndex, page := range pages {
		if err := fillWarehouseFM040Sheet(f, pageSheets[pageIndex], page.Date, page.Lines); err != nil {
			http.Error(w, "تکمیل اطلاعات فرم FM040 انجام نشد.", http.StatusInternalServerError)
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

type warehouseFM040Page struct { Date string; Lines []warehouseFM040Line }

func warehouseFM040Pages(requests []warehouseRequestView, date string) []warehouseFM040Page {
 var lines []warehouseFM040Line
 for _, request := range requests { for _, item := range request.Items { lines = append(lines, warehouseFM040Line{request: request, item: item}) } }
 var pages []warehouseFM040Page
 for start := 0; start < len(lines); start += warehouseFM040RowsPerSheet { end := start + warehouseFM040RowsPerSheet; if end > len(lines) { end = len(lines) }; pages = append(pages, warehouseFM040Page{Date: date, Lines: lines[start:end]}) }
 return pages
}

// Fill only the six item rows. Rows 7-10 are fixed labels and headers.
func fillWarehouseFM040Sheet(f *excelize.File, sheet, date string, lines []warehouseFM040Line) error {
 if err := f.SetCellValue(sheet, "H1", "شماره سند: FM040\\nشماره بازنگری: 00\\nتاریخ درخواست: "+date); err != nil { return err }
 for offset := 0; offset < warehouseFM040RowsPerSheet; offset++ { row := warehouseFM040FirstDataRow + offset; for _, col := range []string{"D","F","G","H","I"} { if err := f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, row), ""); err != nil { return err } } }
 for i, line := range lines {
  row := warehouseFM040FirstDataRow + i; item := line.item; description := item.Name
  if item.Deleted { description += " (حذف‌شده)" }; if item.ReviewerNote != "" { description += "\\nتوضیح: "+item.ReviewerNote }; if item.Availability == "unavailable" { description += "\\nناموجود" } else if item.Availability == "pending" { description += "\\nدر انتظار بررسی" }
  description += fmt.Sprintf("\\nدرخواست #%d - %s", line.request.ID, line.request.Requester)
  issued := "—"; if item.Availability == "available" { issued = fmt.Sprintf("%g", item.IssuedQty) } else if item.Availability == "unavailable" { issued = "ناموجود" }
  values := []struct{ cell string; value any }{{fmt.Sprintf("C%d",row),i+1},{fmt.Sprintf("D%d",row),description},{fmt.Sprintf("F%d",row),fmt.Sprintf("%g",item.RequestedQty)},{fmt.Sprintf("G%d",row),item.Unit},{fmt.Sprintf("H%d",row),strings.TrimSpace(item.DeviceCode+" - "+item.DeviceName)},{fmt.Sprintf("I%d",row),issued}}
  for _, value := range values { if err := f.SetCellValue(sheet,value.cell,value.value); err != nil { return err } }
 }
 return nil
}
