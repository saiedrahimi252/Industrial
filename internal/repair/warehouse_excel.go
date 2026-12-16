package repair

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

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

	templateName := "درخواست کالا از انبارFM040.xlsx"
	if _, statErr := os.Stat(templateName); statErr != nil {
		if executable, exeErr := os.Executable(); exeErr == nil {
			templateName = filepath.Join(filepath.Dir(executable), templateName)
		}
	}
	f, err := excelize.OpenFile(templateName)
	if err != nil {
		http.Error(w, "قالب اصلی FM040 در کنار برنامه پیدا نشد یا قابل خواندن نیست.", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	// Start from the checked-in FM040 workbook itself. This keeps its real
	// cell styles, merged ranges, dimensions, images, print settings and layout.
	templateSheets := f.GetSheetList()
	if len(templateSheets) == 0 {
		http.Error(w, "قالب اصلی FM040 هیچ برگه‌ای ندارد.", http.StatusInternalServerError)
		return
	}
	for pageIndex, page := range pages {
		var sheet string
		if pageIndex < len(templateSheets) {
			sheet = templateSheets[pageIndex]
		} else {
			sheet = fmt.Sprintf("FM040-%d", pageIndex+1)
			sourceID, indexErr := f.GetSheetIndex(templateSheets[0])
			if indexErr != nil {
				http.Error(w, "برگه الگوی FM040 قابل شناسایی نیست.", http.StatusInternalServerError)
				return
			}
			targetID, newErr := f.NewSheet(sheet)
			if newErr != nil {
				http.Error(w, "ساخت برگه جدید اکسل انجام نشد.", http.StatusInternalServerError)
				return
			}
			if copyErr := f.CopySheet(sourceID, targetID); copyErr != nil {
				http.Error(w, "تکثیر برگه الگوی FM040 انجام نشد.", http.StatusInternalServerError)
				return
			}
		}
		if err := buildWarehouseExcelPage(f, sheet, page); err != nil {
			http.Error(w, "ثبت اطلاعات در قالب اصلی FM040 انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	// Remove unused template pages so the workbook contains only the pages
	// required for the selected date.
	for i := len(pages); i < len(templateSheets); i++ {
		if err := f.DeleteSheet(templateSheets[i]); err != nil {
			http.Error(w, "حذف برگه خالی اکسل انجام نشد.", http.StatusInternalServerError)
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
func buildWarehouseExcelPage(f *excelize.File, sheet string, page warehousePrintPage) error {
	// Only data cells are changed. All formatting and layout come directly
	// from the original FM040 workbook and are deliberately left untouched.
	if err := f.SetCellValue(sheet, "H1", "شماره سند: FM040\nشماره بازنگری: 00\nتاریخ درخواست: "+page.Date); err != nil {
		return err
	}
	for row := 7; row <= 12; row++ {
		for col := 1; col <= 9; col++ {
			cell, err := excelize.CoordinatesToCellName(col, row)
			if err != nil {
				return err
			}
			if err := f.SetCellValue(sheet, cell, ""); err != nil {
				return err
			}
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
			cell, err := excelize.CoordinatesToCellName(col+1, row)
			if err != nil {
				return err
			}
			if err := f.SetCellValue(sheet, cell, value); err != nil {
				return err
			}
		}
	}
	return nil
}

