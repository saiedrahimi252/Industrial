package repair

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

const warehouseFM040Template = "درخواست کالا از انبارFM040.xlsx"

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

// findWarehouseFM040Template locates the untouched reference workbook next to
// the application executable, in the working directory, or in a parent folder.
func findWarehouseFM040Template() (string, error) {
	roots := make([]string, 0, 2)
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	seen := make(map[string]bool)
	for _, root := range roots {
		for i := 0; i < 6 && root != ""; i++ {
			candidate := filepath.Join(root, warehouseFM040Template)
			if !seen[candidate] {
				seen[candidate] = true
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
					return candidate, nil
				}
			}
			parent := filepath.Dir(root)
			if parent == root {
				break
			}
			root = parent
		}
	}
	return "", fmt.Errorf("قالب اصلی %q در کنار برنامه یا پوشه‌های والد پیدا نشد", warehouseFM040Template)
}

type warehouseFM040Columns struct {
	requestNo    int
	requester    int
	description  int
	code         int
	requestedQty int
	unit         int
	device       int
	issuedQty    int
	status       int
	headerRow    int
}

func fm040HeaderMatch(value string, aliases ...string) bool {
	value = strings.NewReplacer(" ", "", "‌", "", "\n", "", "\r", "", ":", "").Replace(strings.TrimSpace(value))
	for _, alias := range aliases {
		alias = strings.NewReplacer(" ", "", "‌", "", "\n", "", "\r", "", ":", "").Replace(alias)
		if value != "" && strings.Contains(value, alias) {
			return true
		}
	}
	return false
}

func findWarehouseFM040Columns(f *excelize.File, sheet string) (warehouseFM040Columns, error) {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return warehouseFM040Columns{}, err
	}
	best := warehouseFM040Columns{}
	bestMatches := 0
	for rowIndex, row := range rows {
		candidate := warehouseFM040Columns{
			requestNo: -1, requester: -1, description: -1, code: -1,
			requestedQty: -1, unit: -1, device: -1, issuedQty: -1, status: -1,
			headerRow: rowIndex + 1,
		}
		for colIndex, value := range row {
			col := colIndex + 1
			switch {
			case fm040HeaderMatch(value, "شماره درخواست"):
				candidate.requestNo = col
			case fm040HeaderMatch(value, "درخواست‌کننده", "نام درخواست کننده", "نام درخواست‌کننده"):
				candidate.requester = col
			case fm040HeaderMatch(value, "شرح کالا", "شرح قلم"):
				candidate.description = col
			case fm040HeaderMatch(value, "کد کالا"):
				candidate.code = col
			case fm040HeaderMatch(value, "مقدار درخواستی", "تعداد درخواستی"):
				candidate.requestedQty = col
			case fm040HeaderMatch(value, "واحد"):
				candidate.unit = col
			case fm040HeaderMatch(value, "محل مصرف", "دستگاه مصرف‌کننده"):
				candidate.device = col
			case fm040HeaderMatch(value, "مقدار تحویلی", "مقدار تحویل"):
				candidate.issuedQty = col
			case fm040HeaderMatch(value, "وضعیت درخواست", "وضعیت"):
				candidate.status = col
			}
		}
		matches := 0
		for _, col := range []int{candidate.requestNo, candidate.requester, candidate.description, candidate.code, candidate.requestedQty, candidate.unit, candidate.device, candidate.issuedQty, candidate.status} {
			if col > 0 {
				matches++
			}
		}
		if matches > bestMatches {
			best, bestMatches = candidate, matches
		}
	}
	if bestMatches < 8 || best.requestNo < 0 || best.requester < 0 || best.description < 0 || best.code < 0 || best.requestedQty < 0 || best.unit < 0 || best.device < 0 || best.issuedQty < 0 || best.status < 0 {
		return warehouseFM040Columns{}, fmt.Errorf("سرستون‌های موردنیاز در قالب اصلی FM040 پیدا نشدند (تطبیق %d از ۹)", bestMatches)
	}
	return best, nil
}

// CopySheet in excelize does not copy embedded pictures. Reattach each picture
// from the untouched source sheet at its original anchor and with its stored format.
func copyWarehouseFM040Pictures(f *excelize.File, sourceSheet, targetSheet string) error {
	cells, err := f.GetPictureCells(sourceSheet)
	if err != nil {
		return err
	}
	for _, cell := range cells {
		pictures, err := f.GetPictures(sourceSheet, cell)
		if err != nil {
			return err
		}
		for _, picture := range pictures {
			if err := f.AddPictureFromBytes(targetSheet, cell, &excelize.Picture{
				Extension: picture.Extension,
				File:      picture.File,
				Format:    picture.Format,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func warehouseFM040CellValue(f *excelize.File, sheet, needle, replacement string) {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return
	}
	for rowIndex, row := range rows {
		for colIndex, value := range row {
			if strings.Contains(strings.ReplaceAll(value, "‌", ""), strings.ReplaceAll(needle, "‌", "")) {
				if replacement != "" && strings.Contains(value, replacement) {
					return
				}
				cell, err := excelize.CoordinatesToCellName(colIndex+1, rowIndex+1)
				if err == nil {
					_ = f.SetCellValue(sheet, cell, strings.TrimSpace(value+" "+replacement))
				}
				return
			}
		}
	}
}

// ExportDaily fills copies of the repository's original FM040 workbook.
// It deliberately does not recreate styles, dimensions, merges, images or print settings.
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

	templatePath, err := findWarehouseFM040Template()
	if err != nil {
		http.Error(w, "قالب اصلی FM040 در سرور پیدا نشد: "+err.Error(), http.StatusInternalServerError)
		return
	}
	f, err := excelize.OpenFile(templatePath)
	if err != nil {
		http.Error(w, "بازکردن قالب اصلی FM040 انجام نشد.", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		http.Error(w, "قالب اصلی FM040 فاقد برگه است.", http.StatusInternalServerError)
		return
	}
	templateSheet := sheets[0]
	columns, err := findWarehouseFM040Columns(f, templateSheet)
	if err != nil {
		http.Error(w, "ساختار قالب اصلی FM040 قابل تشخیص نیست: "+err.Error(), http.StatusInternalServerError)
		return
	}
	for pageIndex, page := range pages {
		sheet := templateSheet
		if pageIndex > 0 {
			newSheetID, createErr := f.NewSheet(fmt.Sprintf("FM040-%d", pageIndex+1))
			if createErr != nil {
				http.Error(w, "ایجاد برگه جدید در فایل اکسل انجام نشد.", http.StatusInternalServerError)
				return
			}
			templateID, getErr := f.GetSheetIndex(templateSheet)
			if getErr != nil {
				http.Error(w, "خواندن برگه قالب اصلی انجام نشد.", http.StatusInternalServerError)
				return
			}
			if copyErr := f.CopySheet(templateID, newSheetID); copyErr != nil {
				http.Error(w, "کپی قالب اصلی برای برگه بعدی انجام نشد.", http.StatusInternalServerError)
				return
			}
			sheet = f.GetSheetName(newSheetID)
			if pictureErr := copyWarehouseFM040Pictures(f, templateSheet, sheet); pictureErr != nil {
				http.Error(w, "کپی تصاویر قالب اصلی FM040 انجام نشد.", http.StatusInternalServerError)
				return
			}
		}
		if err := fillWarehouseFM040Page(f, sheet, columns, page); err != nil {
			http.Error(w, "پرکردن اطلاعات در قالب اصلی FM040 انجام نشد: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if pageIndex > 0 {
			_ = f.SetSheetName(sheet, fmt.Sprintf("FM040-%d", pageIndex+1))
		} else {
			if renameErr := f.SetSheetName(sheet, "FM040-1"); renameErr != nil {
				http.Error(w, "تغییر نام برگه نخست اکسل انجام نشد.", http.StatusInternalServerError)
				return
			}
			// Keep the renamed first worksheet as the source for subsequent copies.
			templateSheet = "FM040-1"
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

func fillWarehouseFM040Page(f *excelize.File, sheet string, columns warehouseFM040Columns, page warehousePrintPage) error {
	const requestsPerPage = 6
	dataStart := columns.headerRow + 1
	for i := 0; i < requestsPerPage; i++ {
		row := dataStart + i
		values := []any{"", "", "", "", "", "", "", "", ""}
		if i < len(page.Requests) {
			request := page.Requests[i]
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
			values = []any{
				fmt.Sprintf("#%d", request.ID), request.Requester,
				strings.Join(descriptions, "\n────────\n"), strings.Join(codes, "\n"),
				strings.Join(quantities, "\n"), strings.Join(units, "\n"),
				strings.Join(devices, "\n"), strings.Join(issued, "\n"),
				warehouseExcelStatus(request.Status),
			}
		}
		targets := []int{columns.requestNo, columns.requester, columns.description, columns.code, columns.requestedQty, columns.unit, columns.device, columns.issuedQty, columns.status}
		for index, col := range targets {
			cell, err := excelize.CoordinatesToCellName(col, row)
			if err != nil {
				return err
			}
			if err := f.SetCellValue(sheet, cell, values[index]); err != nil {
				return err
			}
		}
	}
	warehouseFM040CellValue(f, sheet, "تاریخ درخواست", page.Date)
	return nil
}
