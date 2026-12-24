package repair

import (
	"context"
	"database/sql"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type ProductUsageItem struct {
	Name  string
	Usage string
}

// isDeviceDuplicateError recognizes SQL Server duplicate-key errors without
// misreporting unrelated insert failures as an already-used device code.
func isDeviceDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "2627") ||
		strings.Contains(message, "2601") ||
		strings.Contains(message, "duplicate key") ||
		strings.Contains(message, "unique key")
}

// ensureDeviceTypeSchema adds a classification flag. Existing records and new records
// default to machines; the checkbox can explicitly mark a record as a non-machine.
func ensureDeviceTypeSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `IF COL_LENGTH(N'dbo.dastgahjadid', N'is_machine') IS NULL
 ALTER TABLE dbo.dastgahjadid ADD is_machine BIT NOT NULL
 CONSTRAINT DF_dastgahjadid_is_machine DEFAULT (1) WITH VALUES;
 ELSE IF NOT EXISTS (
   SELECT 1 FROM sys.default_constraints
   WHERE parent_object_id=OBJECT_ID(N'dbo.dastgahjadid')
     AND parent_column_id=COLUMNPROPERTY(OBJECT_ID(N'dbo.dastgahjadid'),N'is_machine',N'ColumnId')
 )
 ALTER TABLE dbo.dastgahjadid ADD CONSTRAINT DF_dastgahjadid_is_machine DEFAULT (1) FOR is_machine;`)
	return err
}

type DeviceHandler struct {
	Config   config.Config
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

func (h DeviceHandler) db(r *http.Request) (*sql.DB, *auth.Session, error) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		return nil, nil, http.ErrNoCookie
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		return nil, nil, err
	}
	return db, &s, nil
}

func (h DeviceHandler) Devices(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// pooled: do not close company DB
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		log.Printf("device classification schema initialization failed: %v", err)
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		isMachine := r.FormValue("is_machine") == "1"
		cod := strings.TrimSpace(r.FormValue("cod"))
		name := strings.TrimSpace(r.FormValue("name"))
		original := strings.TrimSpace(r.FormValue("original_cod"))

		parseFloat := func(k string) (any, error) {
			v := strings.TrimSpace(r.FormValue(k))
			if v == "" {
				return nil, nil
			}
			x, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return nil, err
			}
			return x, nil
		}
		metricNames := map[string]string{
			"hadaftedadkharabi":     "هدف تعداد خرابی",
			"pazireshtedadkharabi":  "خرابی پذیرفته‌شده",
			"hadafzamantavaghof":    "هدف زمان توقف",
			"pazireshzamantavaghof": "زمان توقف پذیرفته‌شده",
		}
		metrics := make(map[string]any, len(metricNames))
		for key, label := range metricNames {
			if !isMachine {
				metrics[key] = nil
				continue
			}
			value, err := parseFloat(key)
			if err != nil {
				http.Error(w, "مقدار «"+label+"» معتبر نیست.", http.StatusBadRequest)
				return
			}
			metrics[key] = value
		}
		targetFailure := metrics["hadaftedadkharabi"]
		targetAccepted := metrics["pazireshtedadkharabi"]
		targetDown := metrics["hadafzamantavaghof"]
		targetDownAccepted := metrics["pazireshzamantavaghof"]

		if cod == "" || name == "" {
			http.Error(w, "کد و نام دستگاه الزامی است.", http.StatusBadRequest)
			return
		}
		if original != "" && original != cod {
			http.Error(w, "کد دستگاه هنگام ویرایش قابل تغییر نیست.", http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		if original != "" {
			if _, err := db.ExecContext(ctx, "UPDATE dastgahjadid SET name=@p1,hadaftedadkharabi=@p2,pazireshtedadkharabi=@p3,hadafzamantavaghof=@p4,pazireshzamantavaghof=@p5,is_machine=@p6 WHERE cod=@p7", name, targetFailure, targetAccepted, targetDown, targetDownAccepted, isMachine, original); err != nil {
				log.Printf("device update failed for cod %q: %v", cod, err)
				http.Error(w, "ذخیره تغییرات دستگاه ناموفق بود. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
				return
			}
		} else {
			// Keep device creation and passport creation in one transaction. If any
			// step fails, a half-created device is rolled back instead of being left
			// behind and confusing the next registration attempt.
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				log.Printf("begin device registration failed for cod %q: %v", cod, err)
				http.Error(w, "شروع ثبت دستگاه ناموفق بود. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
				return
			}
			defer tx.Rollback()

			var existingName sql.NullString
			err = tx.QueryRowContext(ctx, "SELECT name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&existingName)
			switch {
			case err == nil:
				if !existingName.Valid || !strings.EqualFold(strings.TrimSpace(existingName.String), name) {
					log.Printf("device registration conflict: cod=%q submitted_name=%q existing_name=%q", cod, name, existingName.String)
					http.Error(w, "کد دستگاه «"+cod+"» قبلاً برای دستگاه «"+strings.TrimSpace(existingName.String)+"» ثبت شده است.", http.StatusConflict)
					return
				}
			case err == sql.ErrNoRows:
				if _, err := tx.ExecContext(ctx, "INSERT INTO dastgahjadid(cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof,is_machine) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7)", cod, name, targetFailure, targetAccepted, targetDown, targetDownAccepted, isMachine); err != nil {
					if isDeviceDuplicateError(err) {
						log.Printf("device registration duplicate-key race for cod %q: %v", cod, err)
						http.Error(w, "این کد دستگاه هم‌زمان در درخواست دیگری ثبت شده است. فهرست دستگاه‌ها را تازه‌سازی کنید.", http.StatusConflict)
						return
					}
					log.Printf("device insert failed for cod %q: %v", cod, err)
					http.Error(w, "ثبت دستگاه در جدول دستگاه‌ها ناموفق بود. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
					return
				}
			default:
				log.Printf("device lookup failed for cod %q: %v", cod, err)
				http.Error(w, "بررسی تکراری بودن کد دستگاه ناموفق بود. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
				return
			}

			if isMachine {
				if _, err := tx.ExecContext(ctx, "IF NOT EXISTS (SELECT 1 FROM machine_passport WHERE device_cod=@p1) INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,updated_at) VALUES(@p1,@p2,@p3,@p4,@p5)", cod, name, name, cod, time.Now().UTC()); err != nil {
					log.Printf("device passport insert failed for cod %q; transaction will roll back: %v", cod, err)
					http.Error(w, "ثبت شناسنامه دستگاه ناموفق بود؛ ثبت دستگاه لغو شد. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
					return
				}
			}
			if err := tx.Commit(); err != nil {
				log.Printf("device registration commit failed for cod %q: %v", cod, err)
				http.Error(w, "نهایی‌سازی ثبت دستگاه ناموفق بود. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/devices?created="+url.QueryEscape(cod), http.StatusSeeOther)
			return
		}

		// Existing-device edits keep their established save path.
		if isMachine {
			if _, err := db.ExecContext(ctx, "IF NOT EXISTS (SELECT 1 FROM machine_passport WHERE device_cod=@p1) INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,updated_at) VALUES(@p1,@p2,@p3,@p4,@p5)", cod, name, name, cod, time.Now().UTC()); err != nil {
				log.Printf("device passport update failed for cod %q: %v", cod, err)
				http.Error(w, "ذخیره شناسنامه دستگاه ناموفق بود. جزئیات در گزارش سرور ثبت شد.", http.StatusInternalServerError)
				return
			}
		}
		http.Redirect(w, r, "/devices", http.StatusSeeOther)
		return
	}

	hasComponentTable := false
	if err := db.QueryRowContext(r.Context(), "SELECT CASE WHEN OBJECT_ID(N'dbo.device_components', N'U') IS NULL THEN 0 ELSE 1 END").Scan(&hasComponentTable); err != nil {
		log.Printf("device inspection-items table check failed: %v", err)
		http.Error(w, "device query failed", http.StatusInternalServerError)
		return
	}
	listQuery := "SELECT cod,name,ISNULL(is_machine,1),hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof,CAST(0 AS BIT) FROM dastgahjadid ORDER BY cod"
	if hasComponentTable {
		listQuery = "SELECT d.cod,d.name,ISNULL(d.is_machine,1),d.hadaftedadkharabi,d.pazireshtedadkharabi,d.hadafzamantavaghof,d.pazireshzamantavaghof,CAST(CASE WHEN EXISTS (SELECT 1 FROM dbo.device_components c WHERE c.device_cod=d.cod) THEN 1 ELSE 0 END AS BIT) FROM dastgahjadid d ORDER BY d.cod"
	}
	rows, err := db.QueryContext(r.Context(), listQuery)
	if err != nil {
		log.Printf("device list identity query failed: %v", err)
		http.Error(w, "device query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type Device struct {
		Cod, Name                                                string
		IsMachine                                                bool
		HasInspectionItems                                       bool
		TargetFailure, AcceptedFailure, TargetDown, AcceptedDown sql.NullFloat64
	}
	devices := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.Cod, &d.Name, &d.IsMachine, &d.TargetFailure, &d.AcceptedFailure, &d.TargetDown, &d.AcceptedDown, &d.HasInspectionItems); err != nil {
			log.Printf("device list scan failed: %v", err)
			http.Error(w, "device query failed", http.StatusInternalServerError)
			return
		}
		devices = append(devices, d)
	}
	edit := strings.TrimSpace(r.URL.Query().Get("edit"))
	var current Device
	if edit != "" {
		for _, d := range devices {
			if d.Cod == edit {
				current = d
				break
			}
		}
	}
	web.Render(w, "devices.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Devices": devices, "Edit": current, "Editing": edit != "" && current.Cod != "", "CreatedCode": strings.TrimSpace(r.URL.Query().Get("created"))})
}

func (h DeviceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	db, _, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// pooled: do not close company DB
	cod := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/devices/"))
	cod = strings.TrimSuffix(cod, "/delete")
	if cod == "" {
		http.Error(w, "device code required", http.StatusBadRequest)
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "device deletion failed", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	for _, q := range []string{
		"DELETE FROM machine_product_usage WHERE device_cod=@p1",
		"DELETE FROM machine_passport WHERE device_cod=@p1",
		"DELETE FROM dastgahjadid WHERE cod=@p1",
	} {
		if _, err := tx.ExecContext(r.Context(), q, cod); err != nil {
			http.Error(w, "device deletion failed", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "device deletion failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/devices", http.StatusSeeOther)
}

func (h DeviceHandler) Profile(w http.ResponseWriter, r *http.Request) {
	// This page contains a session-bound CSRF token; never let browsers or proxies cache it.
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Add("Vary", "Cookie")
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// pooled: do not close company DB
	cod := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/devices/"), "/profile"))
	if cod == "" {
		http.NotFound(w, r)
		return
	}
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", http.StatusInternalServerError)
		return
	}
	if err := ensureDeviceInspectionEligibility(r, db); err != nil {
		http.Error(w, "آماده‌سازی تنظیمات بازدید دستگاه ناموفق بود", http.StatusInternalServerError)
		return
	}
	var d struct {
		Cod, Name                                                string
		TargetFailure, AcceptedFailure, TargetDown, AcceptedDown sql.NullFloat64
		PreventiveInspectionEnabled, PredictiveInspectionEnabled bool
		IsMachine                                                bool
	}
	// Load the identity and inspection settings separately so optional target
	// metrics remain independent of the per-device inspection configuration.
	var preventiveEnabled, predictiveEnabled sql.NullBool
	err = db.QueryRowContext(r.Context(), "SELECT cod,name,ISNULL(is_machine,1),ISNULL(inspection_preventive_enabled,0),ISNULL(inspection_predictive_enabled,0) FROM dastgahjadid WHERE cod=@p1", cod).Scan(&d.Cod, &d.Name, &d.IsMachine, &preventiveEnabled, &predictiveEnabled)
	if err != nil {
		log.Printf("device passport identity query failed for cod %q: %v", cod, err)
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "device query failed", http.StatusInternalServerError)
		return
	}
	if !d.IsMachine {
		http.NotFound(w, r)
		return
	}
	inspectionEnabled := isDeviceInspectionEnabled(preventiveEnabled.Bool, predictiveEnabled.Bool)
	d.PreventiveInspectionEnabled = inspectionEnabled
	d.PredictiveInspectionEnabled = inspectionEnabled
	// Target metrics are supplementary to the passport form. Keep the profile
	// usable if an older tenant schema does not yet contain these columns.
	if err := db.QueryRowContext(r.Context(), "SELECT hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid WHERE cod=@p1", cod).Scan(&d.TargetFailure, &d.AcceptedFailure, &d.TargetDown, &d.AcceptedDown); err != nil {
		log.Printf("device passport target metrics unavailable for cod %q: %v", cod, err)
	}

	passportKeys := []string{"central_goods_code", "manufacturer_country", "manufacturer_company", "useful_life", "manufacture_date", "serial_number", "commissioning_date", "purchase_condition", "technical_info", "energy_consumption", "other_energy", "energy_cutting", "energy_hydraulic", "oil_consumption", "cooling_system", "dimensions_length", "dimensions_width", "dimensions_height", "accessories", "operation_description", "notes"}
	passport := map[string]string{}

	if r.Method == http.MethodPost {
		for _, key := range passportKeys {
			passport[key] = strings.TrimSpace(r.FormValue(key))
		}
		inspectionEnabled := r.FormValue("inspection_enabled") == "1" ||
			r.FormValue("inspection_preventive_enabled") == "1" ||
			r.FormValue("inspection_predictive_enabled") == "1"
		productFlags := ""
		productNames := r.Form["product_name"]
		productUsages := r.Form["product_usage"]
		if len(productNames) > 0 || len(productUsages) > 0 {
			normalized := make(map[string]string)
			for i, name := range productNames {
				name = strings.TrimSpace(name)
				usage := ""
				if i < len(productUsages) {
					usage = strings.TrimSpace(productUsages[i])
				}
				if name != "" {
					normalized[name] = usage
				}
			}
			if len(normalized) > 0 {
				encoded, err := json.Marshal(normalized)
				if err != nil {
					http.Error(w, "product usage could not be encoded", http.StatusBadRequest)
					return
				}
				productFlags = string(encoded)
			}
		} else {
			// Keep accepting legacy FM107 JSON submissions for backward compatibility.
			productFlags = strings.TrimSpace(r.FormValue("product_flags"))
			if productFlags != "" {
				var normalized map[string]string
				if err := json.Unmarshal([]byte(productFlags), &normalized); err != nil {
					http.Error(w, "product usage must be valid JSON", http.StatusBadRequest)
					return
				}
				encoded, err := json.Marshal(normalized)
				if err != nil {
					http.Error(w, "product usage could not be encoded", http.StatusBadRequest)
					return
				}
				productFlags = string(encoded)
			}
		}

		now := time.Now().UTC()
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "passport save failed", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback()

		// Save the opt-in flags in the same company-database transaction as the passport.
		if _, err := tx.ExecContext(r.Context(), "UPDATE dastgahjadid SET inspection_preventive_enabled=@p1,inspection_predictive_enabled=@p1 WHERE cod=@p2", inspectionEnabled, d.Cod); err != nil {
			http.Error(w, "ذخیره تنظیمات بازدید دستگاه ناموفق بود", http.StatusInternalServerError)
			return
		}

		// Keep the SQL Server schema contract already used by Repair.
		passportArgs := make([]any, 0, 22)
		passportArgs = append(passportArgs, d.Cod, d.Name, d.Name, d.Cod)
		for _, key := range passportKeys {
			passportArgs = append(passportArgs, passport[key])
		}
		passportArgs = append(passportArgs, now)

		const updateSQL = "UPDATE machine_passport SET device_name=@p1,source_name=@p2,source_cod=@p3,central_goods_code=@p4,manufacturer_country=@p5,manufacturer_company=@p6,useful_life=@p7,manufacture_date=@p8,serial_number=@p9,commissioning_date=@p10,purchase_condition=@p11,technical_info=@p12,energy_consumption=@p13,other_energy=@p14,energy_cutting=@p15,energy_hydraulic=@p16,oil_consumption=@p17,cooling_system=@p18,dimensions_length=@p19,dimensions_width=@p20,dimensions_height=@p21,accessories=@p22,operation_description=@p23,notes=@p24,updated_at=@p25 WHERE device_cod=@p26"
		updateArgs := append([]any{}, passportArgs[1:]...)
		updateArgs = append(updateArgs, d.Cod)
		res, err := tx.ExecContext(r.Context(), updateSQL, updateArgs...)
		if err != nil {
			http.Error(w, "passport save failed", http.StatusInternalServerError)
			return
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			insertSQL := "INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,central_goods_code,manufacturer_country,manufacturer_company,useful_life,manufacture_date,serial_number,commissioning_date,purchase_condition,technical_info,energy_consumption,other_energy,energy_cutting,energy_hydraulic,oil_consumption,cooling_system,dimensions_length,dimensions_width,dimensions_height,accessories,operation_description,notes,updated_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,@p16,@p17,@p18,@p19,@p20,@p21,@p22,@p23,@p24,@p25,@p26)"
			if _, err := tx.ExecContext(r.Context(), insertSQL, passportArgs...); err != nil {
				http.Error(w, "passport save failed", http.StatusInternalServerError)
				return
			}
		}

		if productFlags != "" {
			updateUsage := "UPDATE machine_product_usage SET product_flags=@p1,updated_at=@p2 WHERE device_cod=@p3"
			res, err := tx.ExecContext(r.Context(), updateUsage, productFlags, now, d.Cod)
			if err != nil {
				http.Error(w, "product usage save failed", http.StatusInternalServerError)
				return
			}
			affected, _ = res.RowsAffected()
			if affected == 0 {
				if _, err := tx.ExecContext(r.Context(), "INSERT INTO machine_product_usage(device_cod,product_flags,updated_at) VALUES(@p1,@p2,@p3)", d.Cod, productFlags, now); err != nil {
					http.Error(w, "product usage save failed", http.StatusInternalServerError)
					return
				}
			}
		} else if _, err := tx.ExecContext(r.Context(), "DELETE FROM machine_product_usage WHERE device_cod=@p1", d.Cod); err != nil {
			http.Error(w, "product usage save failed", http.StatusInternalServerError)
			return
		}

		if err := tx.Commit(); err != nil {
			http.Error(w, "passport save failed", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/devices/"+d.Cod+"/profile", http.StatusSeeOther)
		return
	}

	rows, err := db.QueryContext(r.Context(), "SELECT central_goods_code,manufacturer_country,manufacturer_company,useful_life,manufacture_date,serial_number,commissioning_date,purchase_condition,technical_info,energy_consumption,other_energy,energy_cutting,energy_hydraulic,oil_consumption,cooling_system,dimensions_length,dimensions_width,dimensions_height,accessories,operation_description,notes FROM machine_passport WHERE device_cod=@p1", cod)
	if err == nil {
		defer rows.Close()
		if rows.Next() {
			var values [21]sql.NullString
			if err := rows.Scan(&values[0], &values[1], &values[2], &values[3], &values[4], &values[5], &values[6], &values[7], &values[8], &values[9], &values[10], &values[11], &values[12], &values[13], &values[14], &values[15], &values[16], &values[17], &values[18], &values[19], &values[20]); err != nil {
				http.Error(w, "passport query failed", http.StatusInternalServerError)
				return
			}
			for i, key := range passportKeys {
				passport[key] = values[i].String
			}
		}
	}

	components := []DeviceComponent{}
	componentsJSON := template.JS("[]")
	if r.URL.Query().Get("components") == "1" {
		if err := ensureDeviceComponents(r, db); err != nil {
			http.Error(w, "آماده‌سازی موارد بازدید ناموفق بود", http.StatusInternalServerError)
			return
		}
		components, err = listDeviceComponents(r, db, cod)
		if err != nil {
			http.Error(w, "خواندن موارد بازدید ناموفق بود", http.StatusInternalServerError)
			return
		}
		encoded, err := json.Marshal(components)
		if err != nil {
			http.Error(w, "آماده‌سازی موارد بازدید ناموفق بود", http.StatusInternalServerError)
			return
		}
		componentsJSON = template.JS(encoded)
	}

	scheduleItems, err := listDeviceInspectionSchedule(r.Context(), db, cod, d.Name)
	if err != nil {
		log.Printf("device inspection schedule read failed for cod %q: %v", cod, err)
		http.Error(w, "خواندن برنامه بازدیدهای آینده ناموفق بود", http.StatusInternalServerError)
		return
	}

	productFlags := ""
	productUsage := []ProductUsageItem{}
	var rawFlags sql.NullString
	if err := db.QueryRowContext(r.Context(), "SELECT product_flags FROM machine_product_usage WHERE device_cod=@p1", cod).Scan(&rawFlags); err == nil {
		productFlags = rawFlags.String
		var normalized map[string]string
		if json.Unmarshal([]byte(productFlags), &normalized) == nil {
			for name, usage := range normalized {
				productUsage = append(productUsage, ProductUsageItem{Name: name, Usage: usage})
			}
			// Stable order makes existing rows easier to scan and edit.
			sort.Slice(productUsage, func(i, j int) bool { return productUsage[i].Name < productUsage[j].Name })
		}
	}
	if len(productUsage) == 0 {
		productUsage = append(productUsage, ProductUsageItem{})
	}

	web.Render(w, "device_profile.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Device": d, "Passport": passport, "ProductFlags": productFlags, "ProductUsage": productUsage, "ComponentsOnly": r.URL.Query().Get("components"), "ComponentsJSON": componentsJSON, "ScheduleItems": scheduleItems, "ScheduleToday": jalali.TodayString()})
}
