package repair

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/tenant"
)

type DeviceComponent struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Code           string `json:"code"`
	Location       string `json:"location"`
	Checklist      string `json:"checklist"`
	InspectionType string `json:"inspection_type"`
	Discipline     string `json:"discipline"`
	IntervalMonths int    `json:"interval_months"`
	Critical       bool   `json:"critical"`
}

type DeviceComponentTemplate struct {
	ID    int64             `json:"id"`
	Name  string            `json:"name"`
	Items []DeviceComponent `json:"items"`
}

// ensureDeviceInspectionEligibility enables both inspection types for existing and
// newly registered devices by default. A one-time migration initializes legacy rows;
// later user opt-outs are preserved across requests.
func ensureDeviceInspectionEligibility(r *http.Request, db *sql.DB) error {
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		return err
	}
	stmts := []string{
		`IF COL_LENGTH(N'dbo.dastgahjadid', N'inspection_preventive_enabled') IS NULL
 ALTER TABLE dbo.dastgahjadid ADD inspection_preventive_enabled BIT NOT NULL CONSTRAINT DF_dastgahjadid_inspection_preventive_enabled DEFAULT (1) WITH VALUES
 ELSE IF NOT EXISTS (
   SELECT 1 FROM sys.default_constraints
   WHERE parent_object_id=OBJECT_ID(N'dbo.dastgahjadid')
     AND name=N'DF_dastgahjadid_inspection_preventive_enabled'
     AND REPLACE(definition, ' ', '') IN (N'(1)', N'((1))')
 )
 BEGIN
   IF OBJECT_ID(N'dbo.DF_dastgahjadid_inspection_preventive_enabled', N'D') IS NOT NULL
     ALTER TABLE dbo.dastgahjadid DROP CONSTRAINT DF_dastgahjadid_inspection_preventive_enabled;
   ALTER TABLE dbo.dastgahjadid ADD CONSTRAINT DF_dastgahjadid_inspection_preventive_enabled DEFAULT (1) FOR inspection_preventive_enabled;
 END`,
		`IF COL_LENGTH(N'dbo.dastgahjadid', N'inspection_predictive_enabled') IS NULL
 ALTER TABLE dbo.dastgahjadid ADD inspection_predictive_enabled BIT NOT NULL CONSTRAINT DF_dastgahjadid_inspection_predictive_enabled DEFAULT (1) WITH VALUES
 ELSE IF NOT EXISTS (
   SELECT 1 FROM sys.default_constraints
   WHERE parent_object_id=OBJECT_ID(N'dbo.dastgahjadid')
     AND name=N'DF_dastgahjadid_inspection_predictive_enabled'
     AND REPLACE(definition, ' ', '') IN (N'(1)', N'((1))')
 )
 BEGIN
   IF OBJECT_ID(N'dbo.DF_dastgahjadid_inspection_predictive_enabled', N'D') IS NOT NULL
     ALTER TABLE dbo.dastgahjadid DROP CONSTRAINT DF_dastgahjadid_inspection_predictive_enabled;
   ALTER TABLE dbo.dastgahjadid ADD CONSTRAINT DF_dastgahjadid_inspection_predictive_enabled DEFAULT (1) FOR inspection_predictive_enabled;
 END`,
		`IF OBJECT_ID(N'dbo.device_inspection_eligibility_migrations', N'U') IS NULL
 CREATE TABLE dbo.device_inspection_eligibility_migrations (
   migration_key NVARCHAR(100) NOT NULL PRIMARY KEY,
   applied_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
 )`,
		`BEGIN TRANSACTION;
 IF NOT EXISTS (SELECT 1 FROM dbo.device_inspection_eligibility_migrations WITH (UPDLOCK, HOLDLOCK) WHERE migration_key=N'enable-existing-devices-v1')
 BEGIN
   UPDATE dbo.dastgahjadid
     SET inspection_preventive_enabled=1, inspection_predictive_enabled=1;
   INSERT INTO dbo.device_inspection_eligibility_migrations(migration_key)
     VALUES(N'enable-existing-devices-v1');
 END
 COMMIT TRANSACTION`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(r.Context(), stmt); err != nil {
			return err
		}
	}
	return nil
}

func ensureDeviceComponents(r *http.Request, db *sql.DB) error {
	_, err := db.ExecContext(r.Context(), `IF OBJECT_ID(N'dbo.device_components', N'U') IS NULL
 CREATE TABLE dbo.device_components (
 id BIGINT IDENTITY(1,1) PRIMARY KEY,
 device_cod NVARCHAR(100) NOT NULL,
 name NVARCHAR(200) NOT NULL,
 code NVARCHAR(100) NOT NULL DEFAULT '',
 location NVARCHAR(200) NOT NULL DEFAULT '',
 checklist NVARCHAR(MAX) NOT NULL DEFAULT '',
 inspection_type NVARCHAR(30) NOT NULL DEFAULT N'هر دو',
 discipline NVARCHAR(20) NOT NULL CONSTRAINT DF_device_components_discipline DEFAULT N'هر دو',
 interval_months INT NOT NULL CONSTRAINT DF_device_components_interval_months DEFAULT (6),
 is_critical BIT NOT NULL CONSTRAINT DF_device_components_is_critical DEFAULT (0),
 created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
 )`)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(r.Context(), `IF COL_LENGTH(N'dbo.device_components', N'discipline') IS NULL
 ALTER TABLE dbo.device_components ADD discipline NVARCHAR(20) NOT NULL CONSTRAINT DF_device_components_discipline DEFAULT N'هر دو' WITH VALUES;
 IF COL_LENGTH(N'dbo.device_components', N'interval_months') IS NULL
 ALTER TABLE dbo.device_components ADD interval_months INT NOT NULL CONSTRAINT DF_device_components_interval_months DEFAULT (6) WITH VALUES;
 IF COL_LENGTH(N'dbo.device_components', N'is_critical') IS NULL
 ALTER TABLE dbo.device_components ADD is_critical BIT NOT NULL CONSTRAINT DF_device_components_is_critical DEFAULT (0) WITH VALUES;
 UPDATE dbo.device_components SET is_critical=1 WHERE ISNULL(is_critical,0)=0 AND (name LIKE N'%ایمنی%' OR name LIKE N'%حفاظ%' OR name LIKE N'%توقف اضطراری%' OR name LIKE N'%قفل درب%' OR name LIKE N'%ایزوله%');`)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(r.Context(), `IF OBJECT_ID(N'dbo.device_component_inspections', N'U') IS NULL
 CREATE TABLE dbo.device_component_inspections (
 id BIGINT IDENTITY(1,1) PRIMARY KEY,
 inspection_id BIGINT NOT NULL,
 component_id BIGINT NOT NULL,
 component_name NVARCHAR(200) NOT NULL,
 status NVARCHAR(30) NOT NULL,
 notes NVARCHAR(1000) NOT NULL DEFAULT '',
 checklist_results NVARCHAR(MAX) NOT NULL DEFAULT '',
 recorded_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
 )`)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(r.Context(), `IF OBJECT_ID(N'dbo.device_component_templates', N'U') IS NULL
 CREATE TABLE dbo.device_component_templates (
 id BIGINT IDENTITY(1,1) PRIMARY KEY,
 name NVARCHAR(200) NOT NULL,
 items_json NVARCHAR(MAX) NOT NULL,
 created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
 )`)
	return err
}

func listDeviceComponents(r *http.Request, db *sql.DB, cod string) ([]DeviceComponent, error) {
	rows, err := db.QueryContext(r.Context(), `SELECT id,name,code,location,checklist,inspection_type,ISNULL(discipline,N'هر دو'),ISNULL(interval_months,6),ISNULL(is_critical,0) FROM dbo.device_components WHERE device_cod=@p1 ORDER BY id`, cod)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []DeviceComponent{}
	for rows.Next() {
		var c DeviceComponent
		if err := rows.Scan(&c.ID, &c.Name, &c.Code, &c.Location, &c.Checklist, &c.InspectionType, &c.Discipline, &c.IntervalMonths, &c.Critical); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

// ComponentHandler keeps all component records inside the selected company's database.
type ComponentHandler struct {
	Config   config.Config
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

func (h ComponentHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Error(w, "ورود الزامی است", 401)
		return
	}
	allowed := s.Role == "admin"
	for _, p := range s.Permissions {
		if p == "repair.machine_passports" || p == "repair.devices" || p == "repair.preventive" {
			allowed = true
		}
	}
	if !allowed {
		http.Error(w, "دسترسی غیرمجاز", 403)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "خطای پایگاه داده", 500)
		return
	}
	if err = ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
		return
	}
	if err = ensureDeviceComponents(r, db); err != nil {
		http.Error(w, "خطای آماده سازی قطعات", 500)
		return
	}
	if r.Method == http.MethodGet && r.URL.Query().Get("templates") == "1" {
		rows, err := db.QueryContext(r.Context(), "SELECT id,name,items_json FROM dbo.device_component_templates ORDER BY name")
		if err != nil {
			http.Error(w, "خطای خواندن الگوها", 500)
			return
		}
		defer rows.Close()
		templates := []DeviceComponentTemplate{}
		for rows.Next() {
			var t DeviceComponentTemplate
			var raw string
			if err := rows.Scan(&t.ID, &t.Name, &raw); err != nil {
				http.Error(w, "خطای خواندن الگوها", 500)
				return
			}
			if err := json.Unmarshal([]byte(raw), &t.Items); err != nil {
				continue
			}
			templates = append(templates, t)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(templates)
		return
	}
	cod := strings.TrimSpace(r.URL.Query().Get("cod"))
	if cod == "" && r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "فرم نامعتبر", 400)
			return
		}
		cod = strings.TrimSpace(r.FormValue("cod"))
	}
	if cod == "" {
		http.Error(w, "کد دستگاه الزامی است", 400)
		return
	}
	var exists int
	if err = db.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM dastgahjadid WHERE cod=@p1 AND ISNULL(is_machine,1)=1", cod).Scan(&exists); err != nil || exists == 0 {
		http.Error(w, "دستگاه یافت نشد", 404)
		return
	}
	if r.Method == http.MethodGet {
		items, err := listDeviceComponents(r, db, cod)
		if err != nil {
			http.Error(w, "خطای خواندن قطعات", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(items)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "روش نامعتبر", 405)
		return
	}
	// Mutations are restricted to device/passport editors, not inspection-only users.
	canEdit := s.Role == "admin"
	for _, p := range s.Permissions {
		if p == "repair.machine_passports" || p == "repair.devices" {
			canEdit = true
		}
	}
	if !canEdit {
		http.Error(w, "مجوز ویرایش ندارید", 403)
		return
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]))
	if contentType == "multipart/form-data" {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			http.Error(w, "فرم نامعتبر", 400)
			return
		}
	} else if err = r.ParseForm(); err != nil {
		http.Error(w, "فرم نامعتبر", 400)
		return
	}
	action := r.FormValue("action")
	if action == "" {
		action = strings.TrimSpace(r.URL.Query().Get("action"))
	}
	if action == "ai_generate" || action == "offline_generate" {
		items, generateErr := generateOfflineDeviceInspection(r, db, cod)
		if generateErr != nil {
			http.Error(w, generateErr.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		return
	}
	if action == "ai_apply" {
		rawItems := strings.TrimSpace(r.FormValue("items"))
		if rawItems == "" || len(rawItems) > 128*1024 {
			http.Error(w, "فهرست موارد هوشمند نامعتبر است.", http.StatusBadRequest)
			return
		}
		var submitted []string
		if err := json.Unmarshal([]byte(rawItems), &submitted); err != nil || len(submitted) == 0 || len(submitted) > 50 {
			http.Error(w, "حداقل یک و حداکثر ۵۰ مورد معتبر لازم است.", http.StatusBadRequest)
			return
		}
		proposed, skipped := normalizeAIApplyItems(submitted)
		if len(proposed) == 0 {
			http.Error(w, "حداقل یک مورد معتبر برای ثبت لازم است.", http.StatusBadRequest)
			return
		}
		mode := strings.TrimSpace(r.FormValue("mode"))
		if mode == "" {
			mode = "append"
		}
		if mode != "append" && mode != "replace" {
			http.Error(w, "حالت اعمال فهرست نامعتبر است.", http.StatusBadRequest)
			return
		}
		seen := make(map[string]bool, len(proposed))
		if mode == "append" {
			existing, err := listDeviceComponents(r, db, cod)
			if err != nil {
				http.Error(w, "خواندن چک‌لیست فعلی ناموفق بود.", http.StatusInternalServerError)
				return
			}
			for _, item := range existing {
				seen[normalizeAIInspectionName(item.Name)] = true
			}
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "شروع ذخیره موارد هوشمند ناموفق بود.", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback()
		if mode == "replace" {
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM dbo.device_components WHERE device_cod=@p1", cod); err != nil {
				http.Error(w, "جایگزینی موارد فعلی ناموفق بود؛ سوابق بازدید تغییر نکردند.", http.StatusInternalServerError)
				return
			}
		}
		added := 0
		for _, name := range proposed {
			key := normalizeAIInspectionName(name)
			if mode == "append" && seen[key] {
				skipped++
				continue
			}
			var id int64
			if err := tx.QueryRowContext(r.Context(), "INSERT INTO dbo.device_components(device_cod,name,code,location,checklist,inspection_type,discipline,interval_months,is_critical) OUTPUT INSERTED.id VALUES(@p1,@p2,N'',N'',N'',N'هر دو',N'هر دو',6,@p3)", cod, name, isCriticalInspectionItem(name)).Scan(&id); err != nil {
				http.Error(w, "ذخیره یکی از موارد هوشمند ناموفق بود؛ هیچ تغییری ثبت نشد.", http.StatusInternalServerError)
				return
			}
			if _, err := tx.ExecContext(r.Context(), "UPDATE dbo.device_components SET code=CONCAT('CHK-', RIGHT(CONCAT('000000',CONVERT(VARCHAR(20),id)),6)) WHERE id=@p1 AND device_cod=@p2", id, cod); err != nil {
				http.Error(w, "تکمیل شناسه موارد هوشمند ناموفق بود؛ هیچ تغییری ثبت نشد.", http.StatusInternalServerError)
				return
			}
			seen[key] = true
			added++
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "ثبت نهایی موارد هوشمند ناموفق بود.", http.StatusInternalServerError)
			return
		}
		log.Printf("AI inspection checklist approved: device=%q user_id=%d mode=%s added=%d skipped=%d", cod, s.UserID, mode, added, skipped)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"added": added, "skipped": skipped, "mode": mode})
		return
	}
	if action == "save_template" {
		name := strings.TrimSpace(r.FormValue("template_name"))
		if name == "" || len([]rune(name)) > 200 {
			http.Error(w, "نام الگو نامعتبر است", 400)
			return
		}
		var items []DeviceComponent
		if rawItems := strings.TrimSpace(r.FormValue("items")); rawItems != "" {
			if err := json.Unmarshal([]byte(rawItems), &items); err != nil || len(items) == 0 || len(items) > 200 {
				http.Error(w, "فهرست موارد الگو نامعتبر است؛ حداقل یک مورد و حداکثر ۲۰۰ مورد لازم است", 400)
				return
			}
			for i := range items {
				items[i].ID = 0
				items[i].Code = ""
				items[i].Name = strings.TrimSpace(items[i].Name)
				if items[i].Name == "" || len([]rune(items[i].Name)) > 200 {
					http.Error(w, "عنوان یکی از موارد الگو نامعتبر است", 400)
					return
				}
				if items[i].InspectionType != "پیشگیرانه" && items[i].InspectionType != "پیش‌بینانه" && items[i].InspectionType != "هر دو" {
					items[i].InspectionType = "هر دو"
				}
				items[i].Discipline = validComponentDiscipline(items[i].Discipline)
				if items[i].IntervalMonths < 1 || items[i].IntervalMonths > 12 {
					items[i].IntervalMonths = 6
				}
				if isCriticalInspectionItem(items[i].Name) {
					items[i].Critical = true
				}
			}
		} else {
			var err error
			items, err = listDeviceComponents(r, db, cod)
			if err != nil {
				http.Error(w, "خواندن موارد دستگاه ناموفق بود", 500)
				return
			}
			for i := range items {
				items[i].ID = 0
				items[i].Code = ""
			}
		}
		raw, err := json.Marshal(items)
		if err != nil {
			http.Error(w, "ساخت الگو ناموفق بود", 500)
			return
		}
		_, err = db.ExecContext(r.Context(), "INSERT INTO dbo.device_component_templates(name,items_json) VALUES(@p1,@p2)", name, string(raw))
		if err != nil {
			http.Error(w, "ذخیره الگو ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/devices/"+cod+"/profile?components=1&saved_template=1", http.StatusSeeOther)
		return
	}
	if action == "delete_template" {
		if _, err := db.ExecContext(r.Context(), "DELETE FROM dbo.device_component_templates WHERE id=@p1", r.FormValue("template_id")); err != nil {
			http.Error(w, "حذف الگو ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/devices/"+cod+"/profile?components=1", http.StatusSeeOther)
		return
	}
	if action == "update" {
		name := strings.TrimSpace(r.FormValue("name"))
		typ := r.FormValue("inspection_type")
		if name == "" || len([]rune(name)) > 200 {
			http.Error(w, "عنوان مورد نامعتبر است", 400)
			return
		}
		if typ != "پیشگیرانه" && typ != "پیش‌بینانه" && typ != "هر دو" {
			http.Error(w, "نوع بازدید نامعتبر", 400)
			return
		}
		intervalMonths, parseErr := strconv.Atoi(strings.TrimSpace(r.FormValue("interval_months")))
		if parseErr != nil || intervalMonths < 1 || intervalMonths > 12 {
			http.Error(w, "فاصله بازدید باید بین ۱ تا ۱۲ ماه باشد", 400)
			return
		}
		critical := r.FormValue("is_critical") == "1" || isCriticalInspectionItem(name)
		_, err = db.ExecContext(r.Context(), "UPDATE dbo.device_components SET name=@p1,location=@p2,checklist=@p3,inspection_type=@p4,discipline=@p5,interval_months=@p6,is_critical=@p7 WHERE id=@p8 AND device_cod=@p9", name, strings.TrimSpace(r.FormValue("location")), strings.TrimSpace(r.FormValue("checklist")), typ, validComponentDiscipline(r.FormValue("discipline")), intervalMonths, critical, r.FormValue("id"), cod)
		if err != nil {
			http.Error(w, "ویرایش مورد ناموفق بود", 500)
			return
		}
	} else if action == "bulk_add" {
		var items []DeviceComponent
		if err := json.Unmarshal([]byte(r.FormValue("items")), &items); err != nil || len(items) == 0 || len(items) > 200 {
			http.Error(w, "فهرست موارد الگو نامعتبر است", 400)
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "ذخیره الگو ناموفق بود", 500)
			return
		}
		defer tx.Rollback()
		if r.FormValue("mode") == "replace" {
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM dbo.device_components WHERE device_cod=@p1", cod); err != nil {
				http.Error(w, "جایگزینی موارد ناموفق بود", 500)
				return
			}
		}
		for _, item := range items {
			name := strings.TrimSpace(item.Name)
			typ := item.InspectionType
			if name == "" || len([]rune(name)) > 200 {
				continue
			}
			if typ != "پیشگیرانه" && typ != "پیش‌بینانه" && typ != "هر دو" {
				typ = "هر دو"
			}
			discipline := validComponentDiscipline(item.Discipline)
			var id int64
			err = tx.QueryRowContext(r.Context(), "INSERT INTO dbo.device_components(device_cod,name,code,location,checklist,inspection_type,discipline,interval_months,is_critical) OUTPUT INSERTED.id VALUES(@p1,@p2,N'',@p3,@p4,@p5,@p6,@p7,@p8)", cod, name, strings.TrimSpace(item.Location), strings.TrimSpace(item.Checklist), typ, discipline, validComponentInterval(item.IntervalMonths), item.Critical || isCriticalInspectionItem(name)).Scan(&id)
			if err == nil {
				_, err = tx.ExecContext(r.Context(), "UPDATE dbo.device_components SET code=CONCAT('CHK-', RIGHT(CONCAT('000000',CONVERT(VARCHAR(20),id)),6)) WHERE id=@p1", id)
			}
			if err != nil {
				http.Error(w, "افزودن موارد الگو ناموفق بود", 500)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "ذخیره موارد الگو ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/devices/"+cod+"/profile?components=1", http.StatusSeeOther)
		return
	} else if action == "delete" {
		id := strings.TrimSpace(r.FormValue("id"))
		if id == "" {
			id = strings.TrimSpace(r.URL.Query().Get("id"))
		}
		if id == "" {
			http.Error(w, "شناسه مورد برای حذف ارسال نشده است", http.StatusBadRequest)
			return
		}
		result, execErr := db.ExecContext(r.Context(), "DELETE FROM dbo.device_components WHERE id=@p1 AND device_cod=@p2", id, cod)
		if execErr != nil {
			http.Error(w, "خطای حذف", http.StatusInternalServerError)
			return
		}
		deleted, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			http.Error(w, "بررسی نتیجه حذف ناموفق بود", http.StatusInternalServerError)
			return
		}
		if deleted == 0 {
			http.Error(w, "موردی با این شناسه برای دستگاه انتخاب‌شده پیدا نشد؛ فهرست را تازه‌سازی کنید", http.StatusNotFound)
			return
		}
	} else if action == "add" {
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" || len([]rune(name)) > 200 {
			http.Error(w, "نام قطعه نامعتبر", 400)
			return
		}
		typ := r.FormValue("inspection_type")
		if typ != "پیشگیرانه" && typ != "پیش‌بینانه" && typ != "هر دو" {
			http.Error(w, "نوع بازدید نامعتبر", 400)
			return
		}
		discipline := strings.TrimSpace(r.FormValue("discipline"))
		if discipline != "برق" && discipline != "مکانیک" && discipline != "هر دو" {
			http.Error(w, "واحد تخصصی بازدید نامعتبر است", 400)
			return
		}
		var newID int64
		intervalMonths, parseErr := strconv.Atoi(strings.TrimSpace(r.FormValue("interval_months")))
		if parseErr != nil || intervalMonths < 1 || intervalMonths > 12 {
			intervalMonths = 6
		}
		critical := r.FormValue("is_critical") == "1" || isCriticalInspectionItem(name)
		err = db.QueryRowContext(r.Context(), `INSERT INTO dbo.device_components(device_cod,name,code,location,checklist,inspection_type,discipline,interval_months,is_critical) OUTPUT INSERTED.id VALUES(@p1,@p2,N'',@p3,@p4,@p5,@p6,@p7,@p8)`, cod, name, strings.TrimSpace(r.FormValue("location")), strings.TrimSpace(r.FormValue("checklist")), typ, discipline, intervalMonths, critical).Scan(&newID)
		if err == nil {
			_, err = db.ExecContext(r.Context(), `UPDATE dbo.device_components SET code=CONCAT('CHK-', RIGHT(CONCAT('000000',CONVERT(VARCHAR(20),id)),6)) WHERE id=@p1 AND device_cod=@p2`, newID, cod)
		}
		if err != nil {
			http.Error(w, "خطای ذخیره قطعه", 500)
			return
		}
	} else {
		http.Error(w, "عملیات نامعتبر", 400)
		return
	}
	destination := "/devices/" + cod + "/profile"
	if r.FormValue("return_to") == "items" {
		destination += "?components=1"
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func normalizeAIApplyItems(items []string) ([]string, int) {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	skipped := 0
	for _, raw := range items {
		name := strings.TrimSpace(raw)
		if name == "" || len([]rune(name)) > 200 {
			skipped++
			continue
		}
		key := normalizeAIInspectionName(name)
		if key == "" || seen[key] {
			skipped++
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	return out, skipped
}

func validComponentDiscipline(value string) string {
	switch strings.TrimSpace(value) {
	case "برق", "مکانیک", "هر دو":
		return strings.TrimSpace(value)
	default:
		return "هر دو"
	}
}

func validComponentInterval(months int) int {
	if months < 1 || months > 12 {
		return 6
	}
	return months
}
