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
		rows, err := db.QueryContext(r.Context(), `SELECT id,item_name,quantity,consumption_location,registered_by,purchase_date
			FROM dbo.warehouse_purchase_list ORDER BY id DESC`)
		if err != nil {
			log.Printf("warehouse purchase list load failed: %v", err)
			http.Error(w, "بارگذاری فهرست خرید انجام نشد.", http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		items := make([]PurchaseListItem, 0)
		for rows.Next() {
			var item PurchaseListItem
			if err := rows.Scan(&item.ID, &item.ItemName, &item.Quantity, &item.ConsumptionLocation, &item.RegisteredBy, &item.Date); err != nil {
				http.Error(w, "خواندن اطلاعات فهرست خرید انجام نشد.", http.StatusInternalServerError)
				return
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "خواندن اطلاعات فهرست خرید انجام نشد.", http.StatusInternalServerError)
			return
		}
		web.Render(w, "warehouse_purchase_list.html", map[string]any{
			"PageTitle": "لیست خریدها",
			"CSRFToken": s.CSRFToken,
			"Today":     jalali.TodayString(),
			"Items":     items,
			"CanCreate": hasWarehouseWritePermission(s, "warehouse.request_create"),
			"Created":   r.URL.Query().Get("created") == "1",
		})
	case http.MethodPost:
		if !hasWarehouseWritePermission(s, "warehouse.request_create") {
			http.Error(w, "شما مجوز ثبت در فهرست خرید را ندارید.", http.StatusForbidden)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "اطلاعات ثبت معتبر نیست.", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(r.FormValue("item_name"))
		location := strings.TrimSpace(r.FormValue("consumption_location"))
		qty, err := strconv.ParseFloat(normalizeQuantityDigits(strings.TrimSpace(r.FormValue("quantity"))), 64)
		if name == "" || location == "" || len([]rune(name)) > 500 || len([]rune(location)) > 500 ||
			err != nil || qty <= 0 || qty > 1000000000 || math.IsNaN(qty) || math.IsInf(qty, 0) {
			http.Error(w, "نام کالا، تعداد مثبت و محل مصرف معتبر الزامی است.", http.StatusBadRequest)
			return
		}
		registeredBy := strings.TrimSpace(s.FullName)
		if registeredBy == "" {
			registeredBy = s.Username
		}
		// Ignore client-supplied date and registrant values; both are assigned
		// from trusted server time and the authenticated session.
		date := jalali.TodayString()
		if _, err := db.ExecContext(r.Context(), `INSERT INTO dbo.warehouse_purchase_list
			(item_name,quantity,consumption_location,registered_by,purchase_date)
			VALUES (@p1,@p2,@p3,@p4,@p5)`, name, qty, location, registeredBy, date); err != nil {
			log.Printf("warehouse purchase list insert failed: %v", err)
			http.Error(w, "ثبت کالا در فهرست خرید انجام نشد.", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/inventory/purchase-list?created=1", http.StatusSeeOther)
	default:
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
	}
}
