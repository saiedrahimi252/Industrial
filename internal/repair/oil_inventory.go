package repair

import (
	"database/sql"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type OilInventoryHandler struct {
	Tenants         tenant.Repository
	Sessions        *auth.SessionManager
	ConsumptionOnly bool
}

type oilItem struct {
	ID                   int64
	Name, Category, Unit string
	Stock                float64
	Active               bool
	HasMovements         bool
}
type oilSupplier struct {
	ID     int64
	Name   string
	Active bool
}
type oilDevice struct{ Code, Name string }
type oilMovement struct {
	ID, ItemID, SupplierID                                            int64
	Date, Type, Kind, Item, Supplier, Qty, Unit, Device, Reason, User string
}

func (h OilInventoryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	requiredPermission := "oil.manage"
	if h.ConsumptionOnly {
		requiredPermission = "oil.consume"
	}
	if s.Role != "admin" && !containsPermission(s.Permissions, requiredPermission) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if err := ensureOilInventorySchema(r, db); err != nil {
		log.Printf("oil inventory schema failed: %v", err)
		http.Error(w, "آماده‌سازی بخش روغن و سیالات ناموفق بود", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "اطلاعات فرم معتبر نیست", http.StatusBadRequest)
			return
		}
		action := strings.TrimSpace(r.FormValue("action"))
		if h.ConsumptionOnly && action != "consume" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !h.ConsumptionOnly && action == "consume" {
			http.Error(w, "ثبت مصرف از صفحه مستقل انجام می‌شود", http.StatusForbidden)
			return
		}
		if (action == "delete_item" || action == "delete_movement") && s.Role != "admin" {
			http.Error(w, "حذف فقط برای مدیر مجاز است", http.StatusForbidden)
			return
		}
		if s.Role != "admin" && s.PermissionModes[requiredPermission] == "view" {
			http.Error(w, "این دسترسی فقط مشاهده است", http.StatusForbidden)
			return
		}
		switch action {
		case "add_item":
			name := strings.TrimSpace(r.FormValue("name"))
			category := strings.TrimSpace(r.FormValue("category"))
			unit := strings.TrimSpace(r.FormValue("unit"))
			if name == "" || unit == "" {
				http.Error(w, "نام روغن و واحد اندازه‌گیری الزامی است", http.StatusBadRequest)
				return
			}
			if category == "" {
				category = "سایر"
			}
			if _, err := db.ExecContext(r.Context(), "INSERT INTO dbo.oil_items(name,category,unit,is_active,created_at) VALUES(@p1,@p2,@p3,1,SYSUTCDATETIME())", name, category, unit); err != nil {
				if isDeviceDuplicateError(err) {
					http.Error(w, "این نام روغن قبلاً ثبت شده است", http.StatusConflict)
					return
				}
				log.Printf("oil item insert failed: %v", err)
				http.Error(w, "ثبت روغن ناموفق بود؛ نام تکراری نباشد", http.StatusInternalServerError)
				return
			}
		case "add_supplier":
			name := strings.TrimSpace(r.FormValue("supplier_name"))
			if name == "" {
				http.Error(w, "نام شرکت تأمین‌کننده الزامی است", http.StatusBadRequest)
				return
			}
			if _, err := db.ExecContext(r.Context(), "INSERT INTO dbo.oil_suppliers(name,is_active,created_at) VALUES(@p1,1,SYSUTCDATETIME())", name); err != nil {
				if isDeviceDuplicateError(err) {
					http.Error(w, "این شرکت قبلاً ثبت شده است", http.StatusConflict)
					return
				}
				log.Printf("oil supplier insert failed: %v", err)
				http.Error(w, "ثبت شرکت تأمین‌کننده ناموفق بود", http.StatusInternalServerError)
				return
			}
		case "delete_item":
			id, err := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
			if err != nil || id <= 0 {
				http.Error(w, "شناسه روغن معتبر نیست", http.StatusBadRequest)
				return
			}
			var movementCount int
			if err := db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM dbo.oil_movements WHERE item_id=@p1", id).Scan(&movementCount); err != nil {
				http.Error(w, "بررسی سوابق روغن ناموفق بود", http.StatusInternalServerError)
				return
			}
			if movementCount > 0 {
				if _, err := db.ExecContext(r.Context(), "UPDATE dbo.oil_items SET is_active=0 WHERE id=@p1", id); err != nil {
					http.Error(w, "غیرفعال‌کردن روغن دارای سابقه ناموفق بود", http.StatusInternalServerError)
					return
				}
				http.Redirect(w, r, "/oil-inventory?section=items&oil_action=inactive", http.StatusSeeOther)
				return
			}
			if _, err := db.ExecContext(r.Context(), "DELETE FROM dbo.oil_items WHERE id=@p1", id); err != nil {
				log.Printf("oil item delete failed: %v", err)
				http.Error(w, "حذف روغن ناموفق بود", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/oil-inventory?section=items&oil_action=deleted", http.StatusSeeOther)
			return
		case "edit_item":
			id, e1 := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
			name := strings.TrimSpace(r.FormValue("name"))
			category := strings.TrimSpace(r.FormValue("category"))
			unit := strings.TrimSpace(r.FormValue("unit"))
			if e1 != nil || id <= 0 || name == "" || category == "" || unit == "" {
				http.Error(w, "مشخصات روغن معتبر نیست", http.StatusBadRequest)
				return
			}
			if _, err := db.ExecContext(r.Context(), "UPDATE dbo.oil_items SET name=@p1,category=@p2,unit=@p3 WHERE id=@p4", name, category, unit, id); err != nil {
				if isDeviceDuplicateError(err) {
					http.Error(w, "این نام روغن قبلاً ثبت شده است", http.StatusConflict)
					return
				}
				log.Printf("oil item update failed: %v", err)
				http.Error(w, "ویرایش روغن ناموفق بود", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/oil-inventory?section=items&oil_action=item_updated", http.StatusSeeOther)
			return
		case "delete_movement":
			id, err := strconv.ParseInt(r.FormValue("movement_id"), 10, 64)
			if err != nil || id <= 0 {
				http.Error(w, "شناسه گردش معتبر نیست", http.StatusBadRequest)
				return
			}
			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				http.Error(w, "شروع عملیات حذف گردش ناموفق بود", http.StatusInternalServerError)
				return
			}
			defer tx.Rollback()
			var itemID int64
			if err := tx.QueryRowContext(r.Context(), "SELECT item_id FROM dbo.oil_movements WITH (UPDLOCK,HOLDLOCK) WHERE id=@p1", id).Scan(&itemID); err != nil {
				http.Error(w, "گردش انبار پیدا نشد", http.StatusNotFound)
				return
			}
			var stock float64
			if err := tx.QueryRowContext(r.Context(), "SELECT ISNULL(SUM(CASE WHEN movement_type=@p3 THEN qty ELSE -qty END),0) FROM dbo.oil_movements WITH (UPDLOCK,HOLDLOCK) WHERE item_id=@p1 AND id<>@p2", itemID, id, "in").Scan(&stock); err != nil {
				http.Error(w, "بررسی موجودی پس از حذف ناموفق بود", http.StatusInternalServerError)
				return
			}
			if stock < -0.000001 {
				http.Error(w, "حذف این گردش موجودی را منفی می‌کند؛ ابتدا گردش‌های مرتبط را اصلاح کنید", http.StatusConflict)
				return
			}
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM dbo.oil_movements WHERE id=@p1", id); err != nil {
				http.Error(w, "حذف گردش انبار ناموفق بود", http.StatusInternalServerError)
				return
			}
			if err := tx.Commit(); err != nil {
				http.Error(w, "نهایی‌سازی حذف گردش ناموفق بود", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/oil-inventory?section=history&oil_action=movement_deleted", http.StatusSeeOther)
			return
		case "edit_movement":
			id, e1 := strconv.ParseInt(r.FormValue("movement_id"), 10, 64)
			itemID, e2 := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
			supplierID, _ := strconv.ParseInt(r.FormValue("supplier_id"), 10, 64)
			kind := strings.TrimSpace(r.FormValue("movement_type"))
			qty, e3 := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(r.FormValue("qty")), ",", "."), 64)
			date := strings.TrimSpace(r.FormValue("date"))
			deviceCode := strings.TrimSpace(r.FormValue("device_code"))
			reason := strings.TrimSpace(r.FormValue("reason"))
			if e1 != nil || id <= 0 || e2 != nil || itemID <= 0 || (kind != "in" && kind != "out") || e3 != nil || qty <= 0 || math.IsNaN(qty) || math.IsInf(qty, 0) || date == "" {
				http.Error(w, "اطلاعات گردش انبار معتبر نیست", http.StatusBadRequest)
				return
			}
			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				http.Error(w, "شروع ویرایش گردش ناموفق بود", http.StatusInternalServerError)
				return
			}
			defer tx.Rollback()
			var oldItemID int64
			if err := tx.QueryRowContext(r.Context(), "SELECT item_id FROM dbo.oil_movements WITH (UPDLOCK,HOLDLOCK) WHERE id=@p1", id).Scan(&oldItemID); err != nil {
				http.Error(w, "گردش انبار پیدا نشد", http.StatusNotFound)
				return
			}
			var oldStock float64
			if err := tx.QueryRowContext(r.Context(), "SELECT ISNULL(SUM(CASE WHEN movement_type=@p3 THEN qty ELSE -qty END),0) FROM dbo.oil_movements WITH (UPDLOCK,HOLDLOCK) WHERE item_id=@p1 AND id<>@p2", oldItemID, id, "in").Scan(&oldStock); err != nil {
				http.Error(w, "بررسی موجودی قبلی ناموفق بود", http.StatusInternalServerError)
				return
			}
			if oldStock < -0.000001 {
				http.Error(w, "ویرایش این گردش موجودی روغن قبلی را منفی می‌کند", http.StatusConflict)
				return
			}
			newBase := oldStock
			if itemID != oldItemID {
				if err := tx.QueryRowContext(r.Context(), "SELECT ISNULL(SUM(CASE WHEN movement_type=@p2 THEN qty ELSE -qty END),0) FROM dbo.oil_movements WITH (UPDLOCK,HOLDLOCK) WHERE item_id=@p1", itemID, "in").Scan(&newBase); err != nil {
					http.Error(w, "بررسی موجودی روغن جدید ناموفق بود", http.StatusInternalServerError)
					return
				}
			}
			signedQty := qty
			if kind == "out" {
				signedQty = -qty
			}
			if newBase+signedQty < -0.000001 {
				http.Error(w, "این ویرایش موجودی روغن را منفی می‌کند", http.StatusConflict)
				return
			}
			var supplier any
			if supplierID > 0 {
				supplier = supplierID
			}
			var device any
			if deviceCode != "" {
				device = deviceCode
			}
			if _, err := tx.ExecContext(r.Context(), "UPDATE dbo.oil_movements SET item_id=@p1,supplier_id=@p2,movement_type=@p3,qty=@p4,device_code=@p5,reason=@p6,movement_date=@p7 WHERE id=@p8", itemID, supplier, kind, qty, device, reason, date, id); err != nil {
				log.Printf("oil movement update failed: %v", err)
				http.Error(w, "ویرایش گردش انبار ناموفق بود", http.StatusInternalServerError)
				return
			}
			if err := tx.Commit(); err != nil {
				http.Error(w, "نهایی‌سازی ویرایش گردش ناموفق بود", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/oil-inventory?section=history&oil_action=movement_updated", http.StatusSeeOther)
			return
		case "deactivate_item":
			id, err := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
			if err != nil || id <= 0 {
				http.Error(w, "شناسه روغن معتبر نیست", http.StatusBadRequest)
				return
			}
			if _, err := db.ExecContext(r.Context(), "UPDATE dbo.oil_items SET is_active=0 WHERE id=@p1", id); err != nil {
				http.Error(w, "غیرفعال‌کردن روغن ناموفق بود", http.StatusInternalServerError)
				return
			}
		case "stock_in", "consume":
			itemID, e1 := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
			qty, e2 := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(r.FormValue("qty")), ",", "."), 64)
			date := strings.TrimSpace(r.FormValue("date"))
			supplierID, _ := strconv.ParseInt(r.FormValue("supplier_id"), 10, 64)
			deviceCode := strings.TrimSpace(r.FormValue("device_code"))
			reason := strings.TrimSpace(r.FormValue("reason"))
			if e1 != nil || itemID <= 0 || e2 != nil || qty <= 0 || math.IsNaN(qty) || math.IsInf(qty, 0) || date == "" {
				http.Error(w, "روغن، مقدار مثبت و تاریخ معتبر الزامی است", http.StatusBadRequest)
				return
			}
			if action == "stock_in" && supplierID <= 0 {
				http.Error(w, "انتخاب شرکت تأمین‌کننده برای ورود کالا الزامی است", http.StatusBadRequest)
				return
			}
			if action == "consume" && deviceCode == "" {
				http.Error(w, "انتخاب دستگاه مصرف‌کننده الزامی است", http.StatusBadRequest)
				return
			}
			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				http.Error(w, "شروع عملیات انبار ناموفق بود", http.StatusInternalServerError)
				return
			}
			defer tx.Rollback()
			var active bool
			if err := tx.QueryRowContext(r.Context(), "SELECT is_active FROM dbo.oil_items WITH (UPDLOCK,HOLDLOCK) WHERE id=@p1", itemID).Scan(&active); err != nil || !active {
				http.Error(w, "روغن انتخاب‌شده فعال نیست", http.StatusBadRequest)
				return
			}
			movementType := "in"
			if action == "consume" {
				movementType = "out"
				var stock float64
				err = tx.QueryRowContext(r.Context(), "SELECT ISNULL(SUM(CASE WHEN movement_type='in' THEN qty ELSE -qty END),0) FROM dbo.oil_movements WITH (UPDLOCK,HOLDLOCK) WHERE item_id=@p1", itemID).Scan(&stock)
				if err != nil {
					http.Error(w, "خواندن موجودی ناموفق بود", http.StatusInternalServerError)
					return
				}
				if qty > stock+0.000001 {
					http.Error(w, fmt.Sprintf("موجودی کافی نیست؛ موجودی فعلی %.3f است", stock), http.StatusConflict)
					return
				}
			}
			var supplier any
			if action == "stock_in" {
				supplier = supplierID
			}
			var device any
			if action == "consume" {
				device = deviceCode
			}
			user := strings.TrimSpace(s.FullName)
			if user == "" {
				user = s.Username
			}
			_, err = tx.ExecContext(r.Context(), "INSERT INTO dbo.oil_movements(item_id,supplier_id,movement_type,qty,device_code,reason,movement_date,user_id,username,created_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,SYSUTCDATETIME())", itemID, supplier, movementType, qty, device, reason, date, s.UserID, user)
			if err != nil {
				log.Printf("oil movement insert failed: %v", err)
				http.Error(w, "ثبت گردش انبار ناموفق بود", http.StatusInternalServerError)
				return
			}
			if err := tx.Commit(); err != nil {
				http.Error(w, "نهایی‌سازی عملیات انبار ناموفق بود", http.StatusInternalServerError)
				return
			}
		default:
			http.Error(w, "عملیات ناشناخته است", http.StatusBadRequest)
			return
		}
		target := "/oil-inventory?section=items"
		if action == "add_supplier" {
			target = "/oil-inventory?section=suppliers"
		} else if action == "stock_in" {
			target = "/oil-inventory?section=stock"
		}
		if h.ConsumptionOnly {
			target = "/oil-consumption"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}

	items := []oilItem{}
	itemRows, err := db.QueryContext(r.Context(), "SELECT i.id,i.name,i.category,i.unit,i.is_active,ISNULL(SUM(CASE WHEN m.movement_type='in' THEN m.qty WHEN m.movement_type='out' THEN -m.qty ELSE 0 END),0) AS stock,CASE WHEN COUNT(m.id)>0 THEN 1 ELSE 0 END AS has_movements FROM dbo.oil_items i LEFT JOIN dbo.oil_movements m ON m.item_id=i.id GROUP BY i.id,i.name,i.category,i.unit,i.is_active ORDER BY i.is_active DESC,i.name")
	if err != nil {
		http.Error(w, "خواندن فهرست روغن‌ها ناموفق بود", 500)
		return
	}
	for itemRows.Next() {
		var x oilItem
		var active bool
		if err := itemRows.Scan(&x.ID, &x.Name, &x.Category, &x.Unit, &active, &x.Stock, &x.HasMovements); err != nil {
			itemRows.Close()
			http.Error(w, "خواندن موجودی ناموفق بود", 500)
			return
		}
		x.Active = active
		items = append(items, x)
	}
	if err := itemRows.Err(); err != nil {
		itemRows.Close()
		http.Error(w, "خواندن موجودی ناموفق بود", 500)
		return
	}
	itemRows.Close()

	suppliers := []oilSupplier{}
	supplierRows, err := db.QueryContext(r.Context(), "SELECT id,name,is_active FROM dbo.oil_suppliers ORDER BY is_active DESC,name")
	if err != nil {
		http.Error(w, "خواندن شرکت‌های تأمین‌کننده ناموفق بود", 500)
		return
	}
	for supplierRows.Next() {
		var x oilSupplier
		var active bool
		if err := supplierRows.Scan(&x.ID, &x.Name, &active); err != nil {
			supplierRows.Close()
			http.Error(w, "خواندن شرکت‌ها ناموفق بود", 500)
			return
		}
		x.Active = active
		suppliers = append(suppliers, x)
	}
	if err := supplierRows.Err(); err != nil {
		supplierRows.Close()
		http.Error(w, "خواندن شرکت‌ها ناموفق بود", 500)
		return
	}
	supplierRows.Close()

	devices := []oilDevice{}
	deviceRows, err := db.QueryContext(r.Context(), "SELECT cod,name FROM dbo.dastgahjadid ORDER BY cod")
	if err == nil {
		for deviceRows.Next() {
			var d oilDevice
			if deviceRows.Scan(&d.Code, &d.Name) == nil {
				devices = append(devices, d)
			}
		}
		deviceRows.Close()
	}
	movements := []oilMovement{}
	movementRows, err := db.QueryContext(r.Context(), "SELECT TOP 100 m.id,m.item_id,ISNULL(m.supplier_id,0),m.movement_date,m.movement_type,i.name,ISNULL(s.name,''),m.qty,i.unit,ISNULL(m.device_code,''),ISNULL(m.reason,''),ISNULL(m.username,'') FROM dbo.oil_movements m INNER JOIN dbo.oil_items i ON i.id=m.item_id LEFT JOIN dbo.oil_suppliers s ON s.id=m.supplier_id ORDER BY m.id DESC")
	if err != nil {
		http.Error(w, "خواندن گردش انبار ناموفق بود", 500)
		return
	}
	for movementRows.Next() {
		var x oilMovement
		var qty float64
		if err := movementRows.Scan(&x.ID, &x.ItemID, &x.SupplierID, &x.Date, &x.Kind, &x.Item, &x.Supplier, &qty, &x.Unit, &x.Device, &x.Reason, &x.User); err != nil {
			movementRows.Close()
			http.Error(w, "خواندن گردش انبار ناموفق بود", 500)
			return
		}
		x.Qty = strconv.FormatFloat(qty, 'f', -1, 64)
		if x.Kind == "in" {
			x.Type = "ورود"
		} else {
			x.Type = "مصرف"
		}
		movements = append(movements, x)
	}
	if err := movementRows.Err(); err != nil {
		movementRows.Close()
		http.Error(w, "خواندن گردش انبار ناموفق بود", 500)
		return
	}
	movementRows.Close()

	templateName := "oil_inventory.html"
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if section != "items" && section != "suppliers" && section != "stock" && section != "history" {
		section = "items"
	}
	pageTitles := map[string]string{
		"items":     "تعریف انواع روغن و سیالات",
		"suppliers": "مدیریت تأمین‌کنندگان",
		"stock":     "ورود به انبار و موجودی روغن",
		"history":   "گردش انبار روغن و سیالات",
	}
	pageDescriptions := map[string]string{
		"items":     "تعریف و ویرایش روغن‌ها؛ سوابق مصرف و انبار برای حفظ تاریخچه نگهداری می‌شوند.",
		"suppliers": "ثبت و مشاهده شرکت‌های تأمین‌کننده روغن و سیالات.",
		"stock":     "ثبت ورود خریداری‌شده و مشاهده موجودی فعلی انبار مرکزی.",
		"history":   "مشاهده، ویرایش و حذف گردش‌های انبار؛ موجودی از روی سوابق محاسبه می‌شود.",
	}
	if h.ConsumptionOnly {
		templateName = "oil_consumption.html"
	}
	notice := ""
	if r.URL.Query().Get("oil_action") == "deleted" {
		notice = "نوع روغن حذف شد."
	} else if r.URL.Query().Get("oil_action") == "inactive" {
		notice = "این روغن سابقه گردش دارد؛ برای حفظ گزارش‌ها غیرفعال شد و حذف فیزیکی نشد."
	} else if r.URL.Query().Get("oil_action") == "movement_deleted" {
		notice = "گردش انبار حذف شد و موجودی بر اساس گردش‌های باقی‌مانده محاسبه شد."
	} else if r.URL.Query().Get("oil_action") == "movement_updated" {
		notice = "گردش انبار و موجودی بر اساس اطلاعات جدید به‌روزرسانی شد."
	} else if r.URL.Query().Get("oil_action") == "item_updated" {
		notice = "مشخصات روغن ویرایش شد."
	}
	web.Render(w, templateName, map[string]any{
		"Notice": notice, "CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken,
		"Today": jalali.TodayString(), "Items": items, "Suppliers": suppliers, "Devices": devices, "Movements": movements, "IsAdmin": s.Role == "admin", "CanEdit": !h.ConsumptionOnly && (s.Role == "admin" || (containsPermission(s.Permissions, requiredPermission) && s.PermissionModes[requiredPermission] != "view")),
		"Section": section, "PageTitle": pageTitles[section], "PageDescription": pageDescriptions[section],
	})
}

func ensureOilInventorySchema(r *http.Request, db *sql.DB) error {
	statements := []string{
		"IF OBJECT_ID('dbo.oil_items','U') IS NULL BEGIN CREATE TABLE dbo.oil_items (id INT IDENTITY(1,1) PRIMARY KEY,name NVARCHAR(255) NOT NULL UNIQUE,category NVARCHAR(100) NOT NULL,unit NVARCHAR(30) NOT NULL,is_active BIT NOT NULL DEFAULT 1,created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.oil_suppliers','U') IS NULL BEGIN CREATE TABLE dbo.oil_suppliers (id INT IDENTITY(1,1) PRIMARY KEY,name NVARCHAR(255) NOT NULL UNIQUE,is_active BIT NOT NULL DEFAULT 1,created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.oil_movements','U') IS NULL BEGIN CREATE TABLE dbo.oil_movements (id BIGINT IDENTITY(1,1) PRIMARY KEY,item_id INT NOT NULL,supplier_id INT NULL,movement_type NVARCHAR(10) NOT NULL CHECK (movement_type IN ('in','out')),qty FLOAT NOT NULL CHECK(qty>0),device_code NVARCHAR(255) NULL,reason NVARCHAR(500) NULL,movement_date NVARCHAR(30) NOT NULL,user_id INT NULL,username NVARCHAR(255) NULL,created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(),CONSTRAINT FK_oil_movements_item FOREIGN KEY(item_id) REFERENCES dbo.oil_items(id),CONSTRAINT FK_oil_movements_supplier FOREIGN KEY(supplier_id) REFERENCES dbo.oil_suppliers(id)) END",
		"IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_oil_movements_item' AND object_id=OBJECT_ID('dbo.oil_movements')) CREATE INDEX IX_oil_movements_item ON dbo.oil_movements(item_id,id)",
	}
	for _, stmt := range statements {
		if _, err := db.ExecContext(r.Context(), stmt); err != nil {
			return err
		}
	}
	return nil
}
