package repair

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type WarehouseRequestHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type warehouseRequestItem struct {
	ID           int64
	RowNumber    int
	Code         string
	Name         string
	Unit         string
	RequestedQty float64
	DeviceCode   string
	DeviceName   string
	Availability string
	IssuedQty    float64
	ReviewerNote string
	ReviewDate   string
	Deleted      bool
}

type warehouseRequestView struct {
	ID              int64
	DisplayNumber   int64
	RequesterUserID int64
	ExportNumber    int64
	Requester       string
	Date            string
	Status          string
	Items           []warehouseRequestItem
}

type warehouseDayGroup struct {
	Date  string
	Count int
}

type warehousePrintPage struct {
	Date       string
	PageNumber int
	TotalPages int
	Requests   []warehouseRequestView
}

func warehouseDailyGroups(requests []warehouseRequestView) []warehouseDayGroup {
	groups := make([]warehouseDayGroup, 0)
	indexes := make(map[string]int)
	for _, request := range requests {
		idx, ok := indexes[request.Date]
		if !ok {
			idx = len(groups)
			indexes[request.Date] = idx
			groups = append(groups, warehouseDayGroup{Date: request.Date})
		}
		groups[idx].Count++
	}
	return groups
}

func warehousePrintPages(requests []warehouseRequestView, date string) []warehousePrintPage {
	// FM040 is one form per requester and day, not one form per database
	// request row. Several request records can share the same displayed
	// request number; merge their item rows before filling the five-line form.
	type requesterDay struct {
		userID int64
		name   string
		date   string
	}
	groups := make([]warehouseRequestView, 0)
	groupIndexes := make(map[requesterDay]int)
	for _, request := range requests {
		if request.Date != date {
			continue
		}
		key := requesterDay{userID: request.RequesterUserID, name: request.Requester, date: request.Date}
		idx, ok := groupIndexes[key]
		if !ok {
			idx = len(groups)
			groupIndexes[key] = idx
			merged := request
			merged.Items = append([]warehouseRequestItem(nil), request.Items...)
			groups = append(groups, merged)
			continue
		}
		if request.ID < groups[idx].ID {
			groups[idx].ID = request.ID
		}
		groups[idx].Items = append(groups[idx].Items, request.Items...)
	}
	if len(groups) == 0 {
		return nil
	}

	// One FM040 form has five item rows. If a requester has more than five
	// items, continue on another form while keeping the same request number.
	const itemsPerForm = 5
	forms := make([]warehouseRequestView, 0, len(groups))
	for _, group := range groups {
		group.ExportNumber = group.ID
		if len(group.Items) == 0 {
			forms = append(forms, group)
			continue
		}
		for start := 0; start < len(group.Items); start += itemsPerForm {
			end := start + itemsPerForm
			if end > len(group.Items) {
				end = len(group.Items)
			}
			form := group
			form.Items = append([]warehouseRequestItem(nil), group.Items[start:end]...)
			forms = append(forms, form)
		}
	}

	const formsPerPage = 5
	pages := make([]warehousePrintPage, 0)
	current := make([]warehouseRequestView, 0, formsPerPage)
	flush := func() {
		if len(current) == 0 {
			return
		}
		pages = append(pages, warehousePrintPage{Date: date, Requests: current})
		current = make([]warehouseRequestView, 0, formsPerPage)
	}
	for _, form := range forms {
		if len(current) == formsPerPage {
			flush()
		}
		current = append(current, form)
	}
	flush()
	for i := range pages {
		pages[i].PageNumber = i + 1
		pages[i].TotalPages = len(pages)
	}
	return pages
}

func (h WarehouseRequestHandler) database(r *http.Request) (*sql.DB, *auth.Session, error) {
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

func ensureWarehouseRequestSchema(db *sql.DB) error {
	statements := []string{
		`IF OBJECT_ID('dbo.warehouse_requests','U') IS NULL
		CREATE TABLE dbo.warehouse_requests (
			id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
			requester_user_id BIGINT NOT NULL,
			requester_name NVARCHAR(255) NOT NULL,
			request_date NVARCHAR(10) NOT NULL,
			created_at DATETIME2 NOT NULL CONSTRAINT DF_warehouse_requests_created_at DEFAULT SYSUTCDATETIME(),
			status NVARCHAR(30) NOT NULL CONSTRAINT DF_warehouse_requests_status DEFAULT 'pending',
			reviewed_by_user_id BIGINT NULL,
			reviewed_by_name NVARCHAR(255) NULL,
			reviewed_date NVARCHAR(10) NULL
		)`,
		`IF OBJECT_ID('dbo.warehouse_request_items','U') IS NULL
		CREATE TABLE dbo.warehouse_request_items (
			id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
			request_id BIGINT NOT NULL,
			item_code NVARCHAR(255) NOT NULL,
			item_name NVARCHAR(MAX) NOT NULL,
			unit NVARCHAR(100) NULL,
			requested_qty DECIMAL(18,3) NOT NULL,
			device_code NVARCHAR(255) NOT NULL,
			device_name NVARCHAR(MAX) NOT NULL,
			availability_status NVARCHAR(20) NOT NULL CONSTRAINT DF_warehouse_request_items_status DEFAULT 'pending',
			issued_qty DECIMAL(18,3) NULL,
			reviewer_note NVARCHAR(500) NULL,
			reviewed_by_user_id BIGINT NULL,
			reviewed_by_name NVARCHAR(255) NULL,
			review_date NVARCHAR(10) NULL,
			deleted_at DATETIME2 NULL,
			deleted_by_user_id BIGINT NULL,
			deleted_by_name NVARCHAR(255) NULL,
			CONSTRAINT FK_warehouse_request_items_request FOREIGN KEY (request_id) REFERENCES dbo.warehouse_requests(id)
		)`,
		`IF COL_LENGTH('dbo.warehouse_request_items','deleted_at') IS NULL ALTER TABLE dbo.warehouse_request_items ADD deleted_at DATETIME2 NULL`,
		`IF COL_LENGTH('dbo.warehouse_request_items','deleted_by_user_id') IS NULL ALTER TABLE dbo.warehouse_request_items ADD deleted_by_user_id BIGINT NULL`,
		`IF COL_LENGTH('dbo.warehouse_request_items','deleted_by_name') IS NULL ALTER TABLE dbo.warehouse_request_items ADD deleted_by_name NVARCHAR(255) NULL`,
		`IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_warehouse_requests_requester' AND object_id=OBJECT_ID('dbo.warehouse_requests'))
		CREATE INDEX IX_warehouse_requests_requester ON dbo.warehouse_requests(requester_user_id, created_at DESC)`,
		`IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_warehouse_request_items_request' AND object_id=OBJECT_ID('dbo.warehouse_request_items'))
		CREATE INDEX IX_warehouse_request_items_request ON dbo.warehouse_request_items(request_id, id)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func warehouseRequestStatus(pending, available, unavailable int, issued, requested float64) string {
	if pending > 0 {
		if available+unavailable == 0 {
			return "pending"
		}
		return "partially_reviewed"
	}
	if available > 0 {
		if issued+0.0001 >= requested {
			return "fulfilled"
		}
		return "partially_fulfilled"
	}
	return "unavailable"
}

func (h WarehouseRequestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.database(r)
	if err != nil {
		http.Error(w, "برای ادامه وارد سامانه شوید.", http.StatusUnauthorized)
		return
	}
	canRequest := allowed(s, "warehouse.request_create")
	canReview := allowed(s, "warehouse.review")
	if !canRequest && !canReview {
		http.Error(w, "شما مجوز دسترسی به درخواست کالا از انبار را ندارید.", http.StatusForbidden)
		return
	}
	if err := ensureWarehouseRequestSchema(db); err != nil {
		log.Printf("warehouse request schema initialization failed: %v", err)
		http.Error(w, "ساختار اطلاعات درخواست انبار آماده نیست.", http.StatusInternalServerError)
		return
	}
	if r.Method == http.MethodPost {
		if !canRequest {
			http.Error(w, "شما مجوز ثبت درخواست کالا را ندارید.", http.StatusForbidden)
			return
		}
		h.create(w, r, db, s)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	requests, err := loadWarehouseRequests(r, db, s, canReview)
	if err != nil {
		log.Printf("warehouse requests load failed: %v", err)
		http.Error(w, "بارگذاری درخواست‌های انبار انجام نشد.", http.StatusInternalServerError)
		return
	}
	web.Render(w, "warehouse_requests.html", map[string]any{
		"PageTitle":   "درخواست کالا از انبار",
		"CSRFToken":   s.CSRFToken,
		"Today":       jalali.TodayString(),
		"IsAdmin":     s.Role == "admin",
		"CanRequest":  canRequest,
		"CanReview":   canReview,
		"Requests":    requests,
		"DailyGroups": warehouseDailyGroups(requests),
		"Created":     r.URL.Query().Get("created") == "1",
	})
}

func (h WarehouseRequestHandler) create(w http.ResponseWriter, r *http.Request, db *sql.DB, s *auth.Session) {
	if r.Method != http.MethodPost {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "اطلاعات درخواست معتبر نیست.", http.StatusBadRequest)
		return
	}
	codes := r.Form["item_code"]
	quantities := r.Form["quantity"]
	deviceCodes := r.Form["device_code"]
	if len(codes) == 0 || len(codes) > 20 || len(codes) != len(quantities) || len(codes) != len(deviceCodes) {
		http.Error(w, "حداقل یک ردیف کالا و حداکثر ۲۰ ردیف لازم است.", http.StatusBadRequest)
		return
	}
	type line struct {
		code, name, unit       string
		qty                    float64
		deviceCode, deviceName string
	}
	lines := make([]line, 0, len(codes))
	for i := range codes {
		code := strings.TrimSpace(codes[i])
		deviceCode := strings.TrimSpace(deviceCodes[i])
		qty, err := strconv.ParseFloat(normalizeDigits(quantities[i]), 64)
		if code == "" || deviceCode == "" || err != nil || qty <= 0 || math.IsNaN(qty) || math.IsInf(qty, 0) || qty > 1000000000 {
			http.Error(w, "کالا، دستگاه و تعداد معتبر برای همه ردیف‌ها الزامی است.", http.StatusBadRequest)
			return
		}
		var itemName, unit string
		if err := db.QueryRowContext(r.Context(), `SELECT TOP 1 name, ISNULL(vahed,N'') FROM dbo.kalajadid WHERE CAST(cod AS NVARCHAR(255))=@p1`, code).Scan(&itemName, &unit); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "یکی از کالاهای انتخاب‌شده در فهرست قطعات وجود ندارد.", http.StatusBadRequest)
			} else {
				http.Error(w, "بررسی اطلاعات کالا انجام نشد.", http.StatusInternalServerError)
			}
			return
		}
		var deviceName string
		if err := db.QueryRowContext(r.Context(), `SELECT TOP 1 name FROM dbo.dastgahjadid WHERE CAST(cod AS NVARCHAR(255))=@p1`, deviceCode).Scan(&deviceName); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "یکی از دستگاه‌های انتخاب‌شده در فهرست دستگاه‌ها وجود ندارد.", http.StatusBadRequest)
			} else {
				http.Error(w, "بررسی اطلاعات دستگاه انجام نشد.", http.StatusInternalServerError)
			}
			return
		}
		lines = append(lines, line{code: code, name: itemName, unit: unit, qty: qty, deviceCode: deviceCode, deviceName: deviceName})
	}

	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "ثبت درخواست آغاز نشد.", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	requester := strings.TrimSpace(s.FullName)
	if requester == "" {
		requester = s.Username
	}
	requestDate := jalali.TodayString()
	var requestID int64
	if err := tx.QueryRowContext(r.Context(), `INSERT INTO dbo.warehouse_requests (requester_user_id, requester_name, request_date) OUTPUT INSERTED.id VALUES (@p1,@p2,@p3)`, s.UserID, requester, requestDate).Scan(&requestID); err != nil {
		http.Error(w, "ثبت سربرگ درخواست انجام نشد.", http.StatusInternalServerError)
		return
	}
	for _, item := range lines {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO dbo.warehouse_request_items (request_id,item_code,item_name,unit,requested_qty,device_code,device_name) VALUES (@p1,@p2,@p3,@p4,@p5,@p6,@p7)`,
			requestID, item.code, item.name, item.unit, item.qty, item.deviceCode, item.deviceName); err != nil {
			log.Printf("warehouse request item insert failed: %v", err)
			http.Error(w, "ثبت یکی از ردیف‌های درخواست انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "ثبت نهایی درخواست انجام نشد.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/warehouse/requests?created=1", http.StatusSeeOther)
}

func loadWarehouseRequests(r *http.Request, db *sql.DB, s *auth.Session, canReview bool) ([]warehouseRequestView, error) {
	query := `SELECT r.id,r.requester_user_id,r.requester_name,r.request_date,r.status,
		i.id,i.item_code,i.item_name,ISNULL(i.unit,N''),i.requested_qty,i.device_code,i.device_name,
		i.availability_status,COALESCE(i.issued_qty,0),ISNULL(i.reviewer_note,N''),ISNULL(i.review_date,N''),
		CASE WHEN i.deleted_at IS NULL THEN CAST(0 AS BIT) ELSE CAST(1 AS BIT) END
		FROM dbo.warehouse_requests r
		INNER JOIN dbo.warehouse_request_items i ON i.request_id=r.id`
	args := []any{}
	if !canReview {
		query += ` WHERE r.requester_user_id=@p1`
		args = append(args, s.UserID)
	}
	query += ` ORDER BY r.created_at DESC,r.id DESC,i.id ASC`
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	requests := make([]warehouseRequestView, 0)
	indexes := make(map[int64]int)
	for rows.Next() {
		var requestID, itemID int64
		var requester, date, status string
		var requesterUserID int64
		var item warehouseRequestItem
		if err := rows.Scan(&requestID, &requesterUserID, &requester, &date, &status, &itemID, &item.Code, &item.Name, &item.Unit, &item.RequestedQty, &item.DeviceCode, &item.DeviceName, &item.Availability, &item.IssuedQty, &item.ReviewerNote, &item.ReviewDate, &item.Deleted); err != nil {
			return nil, err
		}
		item.ID = itemID
		idx, ok := indexes[requestID]
		if !ok {
			idx = len(requests)
			indexes[requestID] = idx
			requests = append(requests, warehouseRequestView{ID: requestID, RequesterUserID: requesterUserID, Requester: requester, Date: date, Status: status, Items: make([]warehouseRequestItem, 0, 2)})
		}
		item.RowNumber = len(requests[idx].Items) + 1
		requests[idx].Items = append(requests[idx].Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The application list uses the same daily/user numbering as the FM040 export.
	displayNumbers := make(map[string]int64)
	for _, request := range requests {
		key := fmt.Sprintf("%d|%s", request.RequesterUserID, request.Date)
		number, ok := displayNumbers[key]
		if !ok || request.ID < number {
			displayNumbers[key] = request.ID
		}
	}
	for i := range requests {
		key := fmt.Sprintf("%d|%s", requests[i].RequesterUserID, requests[i].Date)
		requests[i].DisplayNumber = displayNumbers[key]
	}
	return requests, nil
}

func (h WarehouseRequestHandler) SearchItems(w http.ResponseWriter, r *http.Request) {
	h.searchCatalog(w, r, true)
}

func (h WarehouseRequestHandler) SearchDevices(w http.ResponseWriter, r *http.Request) {
	h.searchCatalog(w, r, false)
}

func (h WarehouseRequestHandler) searchCatalog(w http.ResponseWriter, r *http.Request, items bool) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.database(r)
	if err != nil || !allowed(s, "warehouse.request_create") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if len([]rune(q)) < 2 {
		_, _ = w.Write([]byte("[]"))
		return
	}
	var query string
	if items {
		query = `SELECT TOP 25 CAST(cod AS NVARCHAR(255)),name,ISNULL(vahed,N'') FROM dbo.kalajadid
			WHERE CAST(cod AS NVARCHAR(255)) LIKE @p1 OR name LIKE @p2
			ORDER BY CASE WHEN CAST(cod AS NVARCHAR(255))=@p3 THEN 0 WHEN name=@p4 THEN 1 ELSE 2 END,name`
	} else {
		query = `SELECT TOP 25 CAST(cod AS NVARCHAR(255)),name,N'' FROM dbo.dastgahjadid
			WHERE CAST(cod AS NVARCHAR(255)) LIKE @p1 OR name LIKE @p2
			ORDER BY CASE WHEN CAST(cod AS NVARCHAR(255))=@p3 THEN 0 WHEN name=@p4 THEN 1 ELSE 2 END,name`
	}
	rows, err := db.QueryContext(r.Context(), query, "%"+q+"%", "%"+q+"%", q, q)
	if err != nil {
		log.Printf("warehouse catalog search failed: %v", err)
		http.Error(w, "catalog search failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type result struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Unit string `json:"unit,omitempty"`
	}
	results := make([]result, 0, 25)
	for rows.Next() {
		var x result
		if err := rows.Scan(&x.Code, &x.Name, &x.Unit); err != nil {
			http.Error(w, "catalog search failed", http.StatusInternalServerError)
			return
		}
		results = append(results, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "catalog search failed", http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(results)
}

func (h WarehouseRequestHandler) Review(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.database(r)
	if err != nil || !allowed(s, "warehouse.review") {
		http.Error(w, "شما مجوز بررسی درخواست‌های انبار را ندارید.", http.StatusForbidden)
		return
	}
	if err := ensureWarehouseRequestSchema(db); err != nil {
		http.Error(w, "ساختار اطلاعات درخواست انبار آماده نیست.", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "اطلاعات بررسی معتبر نیست.", http.StatusBadRequest)
		return
	}
	itemID, err := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		http.Error(w, "شناسه ردیف درخواست معتبر نیست.", http.StatusBadRequest)
		return
	}
	availability := r.FormValue("availability")
	if availability != "available" && availability != "unavailable" {
		http.Error(w, "وضعیت موجودی معتبر نیست.", http.StatusBadRequest)
		return
	}
	issuedQty := 0.0
	if availability == "available" {
		issuedQty, err = strconv.ParseFloat(normalizeDigits(r.FormValue("issued_qty")), 64)
		if err != nil || issuedQty < 0 || math.IsNaN(issuedQty) || math.IsInf(issuedQty, 0) {
			http.Error(w, "تعداد تحویلی معتبر نیست.", http.StatusBadRequest)
			return
		}
	}
	note := strings.TrimSpace(r.FormValue("reviewer_note"))
	if len([]rune(note)) > 500 {
		http.Error(w, "توضیحات بیش از حد مجاز است.", http.StatusBadRequest)
		return
	}
	var requestID int64
	var requestedQty float64
	var currentStatus string
	if err := db.QueryRowContext(r.Context(), `SELECT request_id,requested_qty,availability_status FROM dbo.warehouse_request_items WHERE id=@p1 AND deleted_at IS NULL`, itemID).Scan(&requestID, &requestedQty, &currentStatus); err != nil {
		http.Error(w, "ردیف درخواست پیدا نشد.", http.StatusNotFound)
		return
	}
	if currentStatus != "pending" {
		http.Error(w, "این ردیف قبلاً توسط انبار بررسی شده است.", http.StatusConflict)
		return
	}
	if issuedQty > requestedQty {
		http.Error(w, "تعداد تحویلی نمی‌تواند بیشتر از تعداد درخواستی باشد.", http.StatusBadRequest)
		return
	}
	reviewer := strings.TrimSpace(s.FullName)
	if reviewer == "" {
		reviewer = s.Username
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "ثبت بررسی آغاز نشد.", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE dbo.warehouse_request_items SET availability_status=@p1,issued_qty=@p2,reviewer_note=@p3,reviewed_by_user_id=@p4,reviewed_by_name=@p5,review_date=@p6 WHERE id=@p7 AND availability_status='pending' AND deleted_at IS NULL`,
		availability, issuedQty, note, s.UserID, reviewer, jalali.TodayString(), itemID)
	if err != nil {
		http.Error(w, "ثبت پاسخ انباردار انجام نشد.", http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		http.Error(w, "این ردیف هم‌زمان توسط انبار بررسی شده است.", http.StatusConflict)
		return
	}
	var pending, available, unavailable int
	var totalIssued, totalRequested float64
	if err := tx.QueryRowContext(r.Context(), `SELECT SUM(CASE WHEN availability_status='pending' THEN 1 ELSE 0 END),SUM(CASE WHEN availability_status='available' THEN 1 ELSE 0 END),SUM(CASE WHEN availability_status='unavailable' THEN 1 ELSE 0 END),SUM(COALESCE(issued_qty,0)),SUM(requested_qty) FROM dbo.warehouse_request_items WHERE request_id=@p1 AND deleted_at IS NULL`, requestID).Scan(&pending, &available, &unavailable, &totalIssued, &totalRequested); err != nil {
		http.Error(w, "به‌روزرسانی وضعیت درخواست انجام نشد.", http.StatusInternalServerError)
		return
	}
	status := warehouseRequestStatus(pending, available, unavailable, totalIssued, totalRequested)
	if _, err := tx.ExecContext(r.Context(), `UPDATE dbo.warehouse_requests SET status=@p1,reviewed_by_user_id=@p2,reviewed_by_name=@p3,reviewed_date=@p4 WHERE id=@p5`, status, s.UserID, reviewer, jalali.TodayString(), requestID); err != nil {
		http.Error(w, "به‌روزرسانی وضعیت درخواست انجام نشد.", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "ثبت نهایی پاسخ انجام نشد.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/warehouse/requests", http.StatusSeeOther)
}

func (h WarehouseRequestHandler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.database(r)
	if err != nil || s.Role != "admin" {
		http.Error(w, "فقط مدیر مجاز به حذف ردیف قطعه است.", http.StatusForbidden)
		return
	}
	if err := ensureWarehouseRequestSchema(db); err != nil {
		http.Error(w, "ساختار اطلاعات درخواست انبار آماده نیست.", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "اطلاعات حذف معتبر نیست.", http.StatusBadRequest)
		return
	}
	itemID, err := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		http.Error(w, "شناسه ردیف درخواست معتبر نیست.", http.StatusBadRequest)
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "عملیات حذف آغاز نشد.", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var requestID int64
	if err := tx.QueryRowContext(r.Context(), `SELECT request_id FROM dbo.warehouse_request_items WITH (UPDLOCK, ROWLOCK) WHERE id=@p1 AND deleted_at IS NULL`, itemID).Scan(&requestID); err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "ردیف قطعه پیدا نشد یا قبلاً حذف شده است.", http.StatusNotFound)
		} else {
			http.Error(w, "خواندن ردیف قطعه انجام نشد.", http.StatusInternalServerError)
		}
		return
	}
	deletedBy := strings.TrimSpace(s.FullName)
	if deletedBy == "" {
		deletedBy = s.Username
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE dbo.warehouse_request_items SET deleted_at=SYSUTCDATETIME(),deleted_by_user_id=@p1,deleted_by_name=@p2 WHERE id=@p3 AND request_id=@p4 AND deleted_at IS NULL`, s.UserID, deletedBy, itemID, requestID)
	if err != nil {
		http.Error(w, "علامت‌گذاری ردیف به‌عنوان حذف‌شده انجام نشد.", http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		http.Error(w, "ردیف قطعه هم‌زمان تغییر کرده است.", http.StatusConflict)
		return
	}

	var remaining int
	if err := tx.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM dbo.warehouse_request_items WHERE request_id=@p1 AND deleted_at IS NULL`, requestID).Scan(&remaining); err != nil {
		http.Error(w, "بررسی ردیف‌های فعال انجام نشد.", http.StatusInternalServerError)
		return
	}
	if remaining == 0 {
		if _, err := tx.ExecContext(r.Context(), `UPDATE dbo.warehouse_requests SET status='deleted' WHERE id=@p1`, requestID); err != nil {
			http.Error(w, "به‌روزرسانی وضعیت درخواست حذف‌شده انجام نشد.", http.StatusInternalServerError)
			return
		}
	} else {
		var pending, available, unavailable int
		var totalIssued, totalRequested float64
		if err := tx.QueryRowContext(r.Context(), `SELECT
			SUM(CASE WHEN availability_status='pending' THEN 1 ELSE 0 END),
			SUM(CASE WHEN availability_status='available' THEN 1 ELSE 0 END),
			SUM(CASE WHEN availability_status='unavailable' THEN 1 ELSE 0 END),
			COALESCE(SUM(COALESCE(issued_qty,0)),0),COALESCE(SUM(requested_qty),0)
			FROM dbo.warehouse_request_items WHERE request_id=@p1 AND deleted_at IS NULL`, requestID).Scan(&pending, &available, &unavailable, &totalIssued, &totalRequested); err != nil {
			http.Error(w, "محاسبه وضعیت درخواست انجام نشد.", http.StatusInternalServerError)
			return
		}
		status := warehouseRequestStatus(pending, available, unavailable, totalIssued, totalRequested)
		if _, err := tx.ExecContext(r.Context(), `UPDATE dbo.warehouse_requests SET status=@p1 WHERE id=@p2`, status, requestID); err != nil {
			http.Error(w, "به‌روزرسانی وضعیت درخواست انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "ثبت نهایی حذف انجام نشد.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/warehouse/requests", http.StatusSeeOther)
}

// ExportDaily generates a daily FM040 Excel export from the repository-root template.
func (h WarehouseRequestHandler) ExportDaily(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.database(r)
	if err != nil || !allowed(s, "warehouse.review") {
		http.Error(w, "شما مجوز دانلود خروجی اکسل انبار را ندارید.", http.StatusForbidden)
		return
	}
	if err := ensureWarehouseRequestSchema(db); err != nil {
		http.Error(w, "ساختار اطلاعات درخواست انبار آماده نیست.", http.StatusInternalServerError)
		return
	}

	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = jalali.TodayString()
	}
	if _, ok := jalali.ParseJalaliDate(date); !ok {
		http.Error(w, "تاریخ درخواست معتبر نیست.", http.StatusBadRequest)
		return
	}

	requests, err := loadWarehouseRequests(r, db, s, true)
	if err != nil {
		log.Printf("warehouse export load failed: %v", err)
		http.Error(w, "بارگذاری درخواست‌های انبار برای خروجی انجام نشد.", http.StatusInternalServerError)
		return
	}

	pages := warehousePrintPages(requests, date)
	if len(pages) == 0 {
		http.Error(w, "برای تاریخ انتخاب‌شده هیچ درخواستی وجود ندارد.", http.StatusNotFound)
		return
	}

	xlsx, err := buildWarehouseFM040Excel(pages)
	if err != nil {
		log.Printf("warehouse FM040 excel build failed: %v", err)
		http.Error(w, "تولید فایل اکسل انجام نشد: "+err.Error(), http.StatusInternalServerError)
		return
	}

	filename := "FM040_" + strings.ReplaceAll(date, "/", "-") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"FM040.xlsx\"; filename*=UTF-8''%s", url.PathEscape(filename)))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(xlsx)))
	_, _ = w.Write(xlsx)
}

func findFM040Template() (string, error) {
	const templateName = "درخواست کالا از انبارFM040.xlsx"

	// The application may be launched from the repository root, from a
	// service directory, or from Go's package test working directory.
	// Search ancestors of the working directory, executable, and source file
	// so the repository-root template is found consistently in each case.
	roots := make([]string, 0, 3)
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, wd)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	if _, sourceFile, _, ok := runtime.Caller(0); ok {
		roots = append(roots, filepath.Dir(sourceFile))
	}

	seen := make(map[string]struct{})
	for _, root := range roots {
		dir, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		for depth := 0; depth < 10; depth++ {
			if _, exists := seen[dir]; !exists {
				seen[dir] = struct{}{}
				candidate := filepath.Join(dir, templateName)
				if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
					return candidate, nil
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("فایل قالب FM040 پیدا نشد؛ مسیرهای کاری، اجرایی و پوشه‌های والد بررسی شدند")
}

func formatCompactQty(v float64) string {
	if v == 0 {
		return ""
	}
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	s := strconv.FormatFloat(v, 'f', 3, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

func copyWarehouseFM040Pictures(book *excelize.File, sourceSheet, targetSheet string) error {
	cells, err := book.GetPictureCells(sourceSheet)
	if err != nil {
		return fmt.Errorf("read FM040 template picture cells: %w", err)
	}
	for _, cell := range cells {
		pictures, err := book.GetPictures(sourceSheet, cell)
		if err != nil {
			return fmt.Errorf("read FM040 template picture at %s: %w", cell, err)
		}
		for _, picture := range pictures {
			copy := &excelize.Picture{
				Extension: picture.Extension,
				File:      picture.File,
				Format:    picture.Format,
			}
			if err := book.AddPictureFromBytes(targetSheet, cell, copy); err != nil {
				return fmt.Errorf("copy FM040 picture at %s: %w", cell, err)
			}
		}
	}
	return nil
}

func warehouseFM040ItemDescription(item warehouseRequestItem) string {
	description := strings.TrimSpace(item.Name)
	if item.Deleted {
		description += " (حذف‌شده)"
	}
	if note := strings.TrimSpace(item.ReviewerNote); note != "" {
		description += "\nتوضیح انبار: " + note
	}
	switch item.Availability {
	case "unavailable":
		description += "\nوضعیت: ناموجود"
	case "pending":
		description += "\nوضعیت: در انتظار بررسی"
	}
	return description
}

func setWarehouseFM040Cell(book *excelize.File, sheet, cell, value string) error {
	if err := book.SetCellStr(sheet, cell, value); err != nil {
		return fmt.Errorf("write FM040 cell %s: %w", cell, err)
	}
	return nil
}

func buildWarehouseFM040Excel(pages []warehousePrintPage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("هیچ درخواستی برای ساخت فایل FM040 وجود ندارد")
	}

	templatePath, err := findFM040Template()
	if err != nil {
		return nil, err
	}

	book, err := excelize.OpenFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("باز کردن قالب FM040: %w", err)
	}
	defer book.Close()

	sheetList := book.GetSheetList()
	if len(sheetList) == 0 {
		return nil, fmt.Errorf("قالب FM040 هیچ شیتی ندارد")
	}
	baseSheet := sheetList[0]

	headerChecks := map[string]string{
		"C9": "ردیف",
		"D9": "شرح کالا",
		"F9": "تعداد/مقدار درخواستی",
		"G9": "واحد کالا",
		"H9": "مورد مصرف",
		"I9": "تعداد/مقدار تحویلی",
		"J9": "کد کالا",
	}
	for cell, want := range headerChecks {
		got, err := book.GetCellValue(baseSheet, cell)
		if err != nil {
			return nil, fmt.Errorf("خواندن سرستون %s در قالب FM040: %w", cell, err)
		}
		if !strings.Contains(got, strings.TrimSpace(want)) && got != want {
			return nil, fmt.Errorf("هدر قالب در سلول %s پیدا نشد", cell)
		}
	}

	const blockStride = 18
	const maxBlocks = 5
	const itemsPerBlock = 5

	for pageIdx, page := range pages {
		sheetName := baseSheet
		if pageIdx > 0 {
			sheetName = fmt.Sprintf("صفحه%d", pageIdx+1)
			fromIdx, err := book.GetSheetIndex(baseSheet)
			if err != nil || fromIdx < 0 {
				return nil, fmt.Errorf("شیت پایه پیدا نشد")
			}
			toIdx, err := book.NewSheet(sheetName)
			if err != nil {
				return nil, fmt.Errorf("ایجاد شیت %s: %w", sheetName, err)
			}
			if err := book.CopySheet(fromIdx, toIdx); err != nil {
				return nil, fmt.Errorf("کپی قالب برای شیت %s: %w", sheetName, err)
			}
			if err := copyWarehouseFM040Pictures(book, baseSheet, sheetName); err != nil {
				return nil, err
			}
		}

		set := func(cell, value string) error {
			return setWarehouseFM040Cell(book, sheetName, cell, value)
		}

		// A copied worksheet may contain values from the first page. Clear
		// every request-specific field, including the requester name in C8.
		for block := 0; block < maxBlocks; block++ {
			base := block * blockStride
			for _, cell := range []string{
				fmt.Sprintf("M%d", 5+base),
				fmt.Sprintf("M%d", 6+base),
				fmt.Sprintf("C%d", 7+base),
				fmt.Sprintf("C%d", 8+base),
			} {
				if err := set(cell, ""); err != nil {
					return nil, err
				}
			}
			for item := 0; item < itemsPerBlock; item++ {
				row := 11 + base + item
				for _, col := range []string{"D", "F", "G", "H", "I", "J"} {
					if err := set(fmt.Sprintf("%s%d", col, row), ""); err != nil {
						return nil, err
					}
				}
			}
		}

		for block, request := range page.Requests {
			if block >= maxBlocks {
				return nil, fmt.Errorf("تعداد فرم‌های صفحه %d از ظرفیت قالب (%d فرم) بیشتر است", pageIdx+1, maxBlocks)
			}
			base := block * blockStride
			if err := set(fmt.Sprintf("M%d", 5+base), page.Date); err != nil {
				return nil, err
			}
			if err := set(fmt.Sprintf("M%d", 6+base), strconv.FormatInt(request.ExportNumber, 10)); err != nil {
				return nil, err
			}
			if err := set(fmt.Sprintf("C%d", 7+base), "واحد درخواست کننده: تعمیرات"); err != nil {
				return nil, err
			}
			if err := set(fmt.Sprintf("C%d", 8+base), "نام درخواست کننده: "+request.Requester); err != nil {
				return nil, err
			}

			for itemIndex, item := range request.Items {
				if itemIndex >= itemsPerBlock {
					break
				}
				row := 11 + base + itemIndex
				if err := set(fmt.Sprintf("D%d", row), warehouseFM040ItemDescription(item)); err != nil {
					return nil, err
				}
				if err := set(fmt.Sprintf("F%d", row), formatCompactQty(item.RequestedQty)); err != nil {
					return nil, err
				}
				if err := set(fmt.Sprintf("G%d", row), item.Unit); err != nil {
					return nil, err
				}
				device := strings.TrimSpace(strings.TrimSpace(item.DeviceCode) + " - " + strings.TrimSpace(item.DeviceName))
				device = strings.Trim(device, "- ")
				if err := set(fmt.Sprintf("H%d", row), device); err != nil {
					return nil, err
				}
				issued := ""
				switch item.Availability {
				case "available":
					issued = formatCompactQty(item.IssuedQty)
				case "unavailable":
					issued = "—"
				}
				if err := set(fmt.Sprintf("I%d", row), issued); err != nil {
					return nil, err
				}
				if err := set(fmt.Sprintf("J%d", row), item.Code); err != nil {
					return nil, err
				}
			}
		}
	}

	buf, err := book.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("ذخیره فایل اکسل FM040: %w", err)
	}
	return buf.Bytes(), nil
}
