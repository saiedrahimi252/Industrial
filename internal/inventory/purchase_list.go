package inventory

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

// PurchaseListItem represents one purchase need recorded in the Inventory module.
// Date is a server-generated Jalali date in YYYY/MM/DD format.
type PurchaseListItem struct {
	ID                  int64
	ItemName            string
	Quantity            float64
	ConsumptionLocation string
	RegisteredBy        string
	Date                string
	StorekeeperName     string
	StorekeeperDate     string
	StorekeeperNote     string
	ManagerName         string
	ManagerDate         string
	ManagerNote         string
	Status              string
}

type PurchaseListHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

func hasWarehousePermission(s *auth.Session, permission string) bool {
	if s == nil {
		return false
	}
	if s.Role == "admin" {
		return true
	}
	for _, granted := range s.Permissions {
		if granted == permission {
			return true
		}
	}
	return false
}

func hasWarehouseWritePermission(s *auth.Session, permission string) bool {
	if !hasWarehousePermission(s, permission) {
		return false
	}
	if s.Role == "admin" {
		return true
	}
	mode := s.PermissionModes[permission]
	return mode == "" || mode == "write"
}

func validPurchaseListDate(value string) bool {
	if len(value) != 10 || value[4] != '/' || value[7] != '/' {
		return false
	}
	for i, r := range value {
		if i == 4 || i == 7 {
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func normalizeQuantityDigits(value string) string {
	return strings.NewReplacer(
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
		"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
		"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
		"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	).Replace(value)
}

func (h PurchaseListHandler) database(r *http.Request) (*sql.DB, *auth.Session, error) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		return nil, nil, fmt.Errorf("company session unavailable")
	}
	if db, ok := tenant.CompanyDBFromContext(r.Context()); ok {
		return db, &s, nil
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	return db, &s, err
}

func ensurePurchaseListSchema(db *sql.DB) error {
	statements := []string{
		`IF OBJECT_ID('dbo.warehouse_purchase_list','U') IS NULL
		CREATE TABLE dbo.warehouse_purchase_list (
			id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
			item_name NVARCHAR(500) NOT NULL,
			quantity DECIMAL(18,3) NOT NULL,
			consumption_location NVARCHAR(500) NOT NULL,
			registered_by NVARCHAR(255) NOT NULL,
			purchase_date NVARCHAR(10) NOT NULL,
			created_at DATETIME2 NOT NULL CONSTRAINT DF_warehouse_purchase_list_created_at DEFAULT SYSUTCDATETIME()
		)`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','status') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD status NVARCHAR(40) NOT NULL CONSTRAINT DF_warehouse_purchase_list_status DEFAULT 'pending_storekeeper' WITH VALUES`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','storekeeper_name') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD storekeeper_name NVARCHAR(255) NULL`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','storekeeper_date') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD storekeeper_date NVARCHAR(10) NULL`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','storekeeper_note') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD storekeeper_note NVARCHAR(500) NULL`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','manager_name') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD manager_name NVARCHAR(255) NULL`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','manager_date') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD manager_date NVARCHAR(10) NULL`,
		`IF COL_LENGTH('dbo.warehouse_purchase_list','manager_note') IS NULL ALTER TABLE dbo.warehouse_purchase_list ADD manager_note NVARCHAR(500) NULL`,
		`IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_warehouse_purchase_list_date' AND object_id=OBJECT_ID('dbo.warehouse_purchase_list'))
		CREATE INDEX IX_warehouse_purchase_list_date ON dbo.warehouse_purchase_list(purchase_date DESC, id DESC)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func (h PurchaseListHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.database(r)
	if err != nil {
		http.Error(w, "برای ادامه وارد سامانه شوید.", http.StatusUnauthorized)
		return
	}
	canView := hasWarehousePermission(s, "warehouse.request_create") || hasWarehousePermission(s, "warehouse.review") || hasWarehousePermission(s, "warehouse.storekeeper_review") || hasWarehousePermission(s, "warehouse.manager_decision")
	if !canView {
		http.Error(w, "شما مجوز دسترسی به فهرست خرید انبار را ندارید.", http.StatusForbidden)
		return
	}
	if err := ensurePurchaseListSchema(db); err != nil {
		log.Printf("warehouse purchase list schema initialization failed: %v", err)
		http.Error(w, "ساختار فهرست خرید آماده نیست.", http.StatusInternalServerError)
		return
	}
	switch r.Method {
	case http.MethodGet:
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		location := strings.TrimSpace(r.URL.Query().Get("location"))
		requester := strings.TrimSpace(r.URL.Query().Get("requester"))
		statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
		fromDate := strings.TrimSpace(normalizeQuantityDigits(r.URL.Query().Get("from_date")))
		toDate := strings.TrimSpace(normalizeQuantityDigits(r.URL.Query().Get("to_date")))
		if (fromDate != "" && !validPurchaseListDate(fromDate)) || (toDate != "" && !validPurchaseListDate(toDate)) {
			http.Error(w, "فرمت تاریخ باید به شکل 1405/10/01 باشد.", http.StatusBadRequest)
			return
		}
		if fromDate != "" && toDate != "" && fromDate > toDate {
			http.Error(w, "تاریخ شروع بازه نباید بعد از تاریخ پایان باشد.", http.StatusBadRequest)
			return
		}
		filtered := name != "" || location != "" || requester != "" || statusFilter != "" || fromDate != "" || toDate != ""
		where := make([]string, 0, 8)
		args := make([]any, 0, 8)
		addFilter := func(column, value string) {
			args = append(args, "%"+value+"%")
			where = append(where, fmt.Sprintf("%s LIKE @p%d", column, len(args)))
		}
		if name != "" {
			addFilter("item_name", name)
		}
		if location != "" {
			addFilter("consumption_location", location)
		}
		if requester != "" {
			addFilter("registered_by", requester)
		}
		switch statusFilter {
		case "pending":
			where = append(where, "ISNULL(status,'pending_storekeeper')='pending_storekeeper'")
		case "approved":
			where = append(where, "status IN ('storekeeper_approved','manager_approved')")
		case "rejected":
			where = append(where, "status IN ('storekeeper_rejected','manager_rejected')")
		case "":
		default:
			http.Error(w, "فیلتر وضعیت معتبر نیست.", http.StatusBadRequest)
			return
		}
		if fromDate != "" {
			args = append(args, fromDate)
			where = append(where, fmt.Sprintf("purchase_date >= @p%d", len(args)))
		}
		if toDate != "" {
			args = append(args, toDate)
			where = append(where, fmt.Sprintf("purchase_date <= @p%d", len(args)))
		}
		if !filtered {
			args = append(args, jalali.TodayString())
			where = append(where, fmt.Sprintf("purchase_date = @p%d", len(args)))
		}
		query := `SELECT id,item_name,quantity,consumption_location,registered_by,purchase_date,
			ISNULL(status,'pending_storekeeper'),ISNULL(storekeeper_name,''),ISNULL(storekeeper_date,''),ISNULL(storekeeper_note,''),
			ISNULL(manager_name,''),ISNULL(manager_date,''),ISNULL(manager_note,'')
			FROM dbo.warehouse_purchase_list WHERE ` + strings.Join(where, " AND ") + ` ORDER BY purchase_date DESC,id DESC`
		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			log.Printf("warehouse purchase list load failed: %v", err)
			http.Error(w, "بارگذاری فهرست خرید انجام نشد.", 500)
			return
		}
		defer rows.Close()
		items := make([]PurchaseListItem, 0)
		for rows.Next() {
			var item PurchaseListItem
			var status string
			if err := rows.Scan(&item.ID, &item.ItemName, &item.Quantity, &item.ConsumptionLocation, &item.RegisteredBy, &item.Date, &status, &item.StorekeeperName, &item.StorekeeperDate, &item.StorekeeperNote, &item.ManagerName, &item.ManagerDate, &item.ManagerNote); err != nil {
				http.Error(w, "خواندن اطلاعات فهرست خرید انجام نشد.", 500)
				return
			}
			item.Status = status
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "خواندن اطلاعات فهرست خرید انجام نشد.", 500)
			return
		}
		web.Render(w, "warehouse_purchase_list.html", map[string]any{
			"PageTitle": "لیست خریدها", "CSRFToken": s.CSRFToken, "Today": jalali.TodayString(), "Items": items,
			"CanCreate":      hasWarehouseWritePermission(s, "warehouse.request_create"),
			"CanStorekeeper": hasWarehouseWritePermission(s, "warehouse.storekeeper_review") || hasWarehouseWritePermission(s, "warehouse.review"),
			"CanManager":     hasWarehouseWritePermission(s, "warehouse.manager_decision"), "IsAdmin": s.Role == "admin",
			"Created": r.URL.Query().Get("created") == "1", "Updated": r.URL.Query().Get("updated") == "1",
			"SearchName": name, "SearchLocation": location, "SearchRequester": requester, "SearchStatus": statusFilter,
			"FromDate": fromDate, "ToDate": toDate, "IsSearching": filtered,
		})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "اطلاعات ارسالی معتبر نیست.", 400)
			return
		}
		action := strings.TrimSpace(r.FormValue("action"))
		switch action {
		case "create":
			if !hasWarehouseWritePermission(s, "warehouse.request_create") {
				http.Error(w, "مجوز ثبت ندارید.", 403)
				return
			}
			name := strings.TrimSpace(r.FormValue("item_name"))
			location := strings.TrimSpace(r.FormValue("consumption_location"))
			qty, parseErr := strconv.ParseFloat(normalizeQuantityDigits(strings.TrimSpace(r.FormValue("quantity"))), 64)
			if name == "" || location == "" || len([]rune(name)) > 500 || len([]rune(location)) > 500 || parseErr != nil || qty <= 0 || qty > 1000000000 || math.IsNaN(qty) || math.IsInf(qty, 0) {
				http.Error(w, "نام کالا، تعداد مثبت و محل مصرف معتبر الزامی است.", 400)
				return
			}
			by := strings.TrimSpace(s.FullName)
			if by == "" {
				by = s.Username
			}
			if _, err := db.ExecContext(r.Context(), `INSERT INTO dbo.warehouse_purchase_list(item_name,quantity,consumption_location,registered_by,purchase_date,status) VALUES(@p1,@p2,@p3,@p4,@p5,'pending_storekeeper')`, name, qty, location, by, jalali.TodayString()); err != nil {
				log.Printf("purchase list insert failed: %v", err)
				http.Error(w, "ثبت کالا انجام نشد.", 500)
				return
			}
			http.Redirect(w, r, "/inventory/purchase-list?created=1", http.StatusSeeOther)
			return
		case "edit":
			if s.Role != "admin" {
				http.Error(w, "ویرایش فهرست خرید فقط برای مدیر اصلی مجاز است.", 403)
				return
			}
			id, e := strconv.ParseInt(r.FormValue("id"), 10, 64)
			name := strings.TrimSpace(r.FormValue("item_name"))
			location := strings.TrimSpace(r.FormValue("consumption_location"))
			qty, e2 := strconv.ParseFloat(normalizeQuantityDigits(strings.TrimSpace(r.FormValue("quantity"))), 64)
			if e != nil || id <= 0 || e2 != nil || name == "" || location == "" || len([]rune(name)) > 500 || len([]rune(location)) > 500 || qty <= 0 || qty > 1000000000 || math.IsNaN(qty) || math.IsInf(qty, 0) {
				http.Error(w, "اطلاعات ویرایش معتبر نیست.", 400)
				return
			}
			res, e := db.ExecContext(r.Context(), `UPDATE dbo.warehouse_purchase_list SET item_name=@p1,quantity=@p2,consumption_location=@p3 WHERE id=@p4`, name, qty, location, id)
			if e != nil {
				http.Error(w, "ویرایش انجام نشد.", 500)
				return
			}
			n, _ := res.RowsAffected()
			if n != 1 {
				http.Error(w, "ردیف پیدا نشد.", 404)
				return
			}
			http.Redirect(w, r, "/inventory/purchase-list?updated=1", http.StatusSeeOther)
			return
		case "storekeeper":
			if !(hasWarehouseWritePermission(s, "warehouse.storekeeper_review") || hasWarehouseWritePermission(s, "warehouse.review")) {
				http.Error(w, "مجوز بررسی انباردار ندارید.", 403)
				return
			}
			id, e := strconv.ParseInt(r.FormValue("id"), 10, 64)
			decision := strings.TrimSpace(r.FormValue("decision"))
			note := strings.TrimSpace(r.FormValue("note"))
			if e != nil || id <= 0 || (decision != "approved" && decision != "rejected") || (decision == "rejected" && note == "") || len([]rune(note)) > 500 {
				http.Error(w, "تصمیم نامعتبر است؛ علت رد الزامی است.", 400)
				return
			}
			by := strings.TrimSpace(s.FullName)
			if by == "" {
				by = s.Username
			}
			status := "storekeeper_approved"
			if decision == "rejected" {
				status = "storekeeper_rejected"
			}
			res, e := db.ExecContext(r.Context(), `UPDATE dbo.warehouse_purchase_list SET status=@p1,storekeeper_name=@p2,storekeeper_date=@p3,storekeeper_note=@p4 WHERE id=@p5 AND ISNULL(status,'pending_storekeeper')='pending_storekeeper'`, status, by, jalali.TodayString(), note, id)
			if e != nil {
				http.Error(w, "ثبت بررسی انباردار انجام نشد.", 500)
				return
			}
			n, _ := res.RowsAffected()
			if n != 1 {
				http.Error(w, "این ردیف قبلاً بررسی شده است.", 409)
				return
			}
			http.Redirect(w, r, "/inventory/purchase-list", 303)
			return
		case "manager":
			if !hasWarehouseWritePermission(s, "warehouse.manager_decision") {
				http.Error(w, "مجوز تصمیم نهایی مدیرعامل ندارید.", 403)
				return
			}
			id, e := strconv.ParseInt(r.FormValue("id"), 10, 64)
			decision := strings.TrimSpace(r.FormValue("decision"))
			note := strings.TrimSpace(r.FormValue("note"))
			if e != nil || id <= 0 || (decision != "approved" && decision != "rejected") || (decision == "rejected" && note == "") || len([]rune(note)) > 500 {
				http.Error(w, "تصمیم نامعتبر است؛ علت رد الزامی است.", 400)
				return
			}
			by := strings.TrimSpace(s.FullName)
			if by == "" {
				by = s.Username
			}
			status := "manager_approved"
			if decision == "rejected" {
				status = "manager_rejected"
			}
			res, e := db.ExecContext(r.Context(), `UPDATE dbo.warehouse_purchase_list SET status=@p1,manager_name=@p2,manager_date=@p3,manager_note=@p4 WHERE id=@p5 AND status='storekeeper_approved'`, status, by, jalali.TodayString(), note, id)
			if e != nil {
				http.Error(w, "ثبت تصمیم مدیرعامل انجام نشد.", 500)
				return
			}
			n, _ := res.RowsAffected()
			if n != 1 {
				http.Error(w, "این ردیف هنوز تأیید انباردار نشده یا قبلاً تعیین تکلیف شده است.", 409)
				return
			}
			http.Redirect(w, r, "/inventory/purchase-list", 303)
			return
		default:
			http.Error(w, "عملیات نامعتبر است.", 400)
			return
		}
	default:
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
	}
}
