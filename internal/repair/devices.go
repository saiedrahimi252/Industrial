package repair

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type ProductUsageItem struct {
	Name  string
	Usage string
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

	if r.Method == http.MethodPost {
		cod := strings.TrimSpace(r.FormValue("cod"))
		name := strings.TrimSpace(r.FormValue("name"))
		original := strings.TrimSpace(r.FormValue("original_cod"))
		parseFloat := func(k string) any {
			v := strings.TrimSpace(r.FormValue(k))
			if v == "" {
				return nil
			}
			x, e := strconv.ParseFloat(v, 64)
			if e != nil {
				return nil
			}
			return x
		}
		targetFailure := parseFloat("hadaftedadkharabi")
		targetAccepted := parseFloat("pazireshtedadkharabi")
		targetDown := parseFloat("hadafzamantavaghof")
		targetDownAccepted := parseFloat("pazireshzamantavaghof")
		if cod == "" || name == "" {
			http.Error(w, "code and name are required", http.StatusBadRequest)
			return
		}
		if original != "" && original != cod {
			http.Error(w, "device code cannot be changed", http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		if original != "" {
			if _, err := db.ExecContext(ctx, "UPDATE dastgahjadid SET name=@p1,hadaftedadkharabi=@p2,pazireshtedadkharabi=@p3,hadafzamantavaghof=@p4,pazireshzamantavaghof=@p5 WHERE cod=@p6", name, targetFailure, targetAccepted, targetDown, targetDownAccepted, original); err != nil {
				http.Error(w, "device update failed", http.StatusInternalServerError)
				return
			}
		} else {
			// A browser/network retry may arrive after the first request already inserted
			// the device. Treat the same code + same name as an idempotent retry.
			var existingName sql.NullString
			err := db.QueryRowContext(ctx, "SELECT name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&existingName)
			switch {
			case err == nil:
				if !existingName.Valid || !strings.EqualFold(strings.TrimSpace(existingName.String), name) {
					http.Error(w, "device code already exists", http.StatusConflict)
					return
				}
			case err == sql.ErrNoRows:
				if _, err := db.ExecContext(ctx, "INSERT INTO dastgahjadid(cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof) VALUES(@p1,@p2,@p3,@p4,@p5,@p6)", cod, name, targetFailure, targetAccepted, targetDown, targetDownAccepted); err != nil {
					// A concurrent submission can win the insert race. Return a conflict
					// only for a duplicate key; report other database errors accurately.
					log.Printf("device creation failed for cod %q: %v", cod, err)
					http.Error(w, "device creation failed", http.StatusInternalServerError)
					return
				}
			default:
				log.Printf("device lookup failed for cod %q: %v", cod, err)
				http.Error(w, "device lookup failed", http.StatusInternalServerError)
				return
			}
		}
		// The five supplied arguments must match @p1 through @p5. The previous
		// @p2..@p6 placeholders caused a failure after the device INSERT succeeded.
		if _, err := db.ExecContext(ctx, "IF NOT EXISTS (SELECT 1 FROM machine_passport WHERE device_cod=@p1) INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,updated_at) VALUES(@p1,@p2,@p3,@p4,@p5)", cod, name, name, cod, time.Now().UTC()); err != nil {
			log.Printf("device passport update failed for cod %q: %v", cod, err);
			http.Error(w, "passport update failed", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/devices", http.StatusSeeOther)
		return
	}

	rows, err := db.QueryContext(r.Context(), "SELECT cod,name FROM dastgahjadid ORDER BY cod")
	if err != nil {
		log.Printf("device list identity query failed: %v", err)
		http.Error(w, "device query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type Device struct {
		Cod, Name                                                string
		TargetFailure, AcceptedFailure, TargetDown, AcceptedDown sql.NullFloat64
	}
	devices := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.Cod, &d.Name); err != nil {
			log.Printf("device list scan failed: %v", err)
			http.Error(w, "device query failed", http.StatusInternalServerError)
			return
		}
		if err := db.QueryRowContext(r.Context(), "SELECT hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid WHERE cod=@p1", d.Cod).Scan(&d.TargetFailure, &d.AcceptedFailure, &d.TargetDown, &d.AcceptedDown); err != nil {
			log.Printf("device target metrics unavailable for cod %q: %v", d.Cod, err)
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
	web.Render(w, "devices.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Devices": devices, "Edit": current, "Editing": edit != "" && current.Cod != ""})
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
	var d struct {
		Cod, Name                                                string
		TargetFailure, AcceptedFailure, TargetDown, AcceptedDown sql.NullFloat64
	}
	// Load the identity separately so a legacy company database missing optional
	// target columns can still open and edit the machine passport.
	err = db.QueryRowContext(r.Context(), "SELECT cod,name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&d.Cod, &d.Name)
	if err != nil {
		log.Printf("device passport identity query failed for cod %q: %v", cod, err)
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "device query failed", http.StatusInternalServerError)
		return
	}
	// Target metrics are supplementary to the passport form. Keep the profile
	// usable if an older tenant schema does not yet contain these columns.
	if err := db.QueryRowContext(r.Context(), "SELECT hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid WHERE cod=@p1", cod).Scan(&d.TargetFailure, &d.AcceptedFailure, &d.TargetDown, &d.AcceptedDown); err != nil {
		log.Printf("device passport target metrics unavailable for cod %q: %v", cod, err)
	}

	passportKeys := []string{"manufacturer_country", "manufacturer_company", "useful_life", "manufacture_date", "serial_number", "commissioning_date", "purchase_condition", "technical_info", "energy_consumption", "other_energy", "cooling_system", "dimensions_length", "dimensions_width", "dimensions_height", "accessories", "operation_description", "notes"}
	passport := map[string]string{}

	if r.Method == http.MethodPost {
		for _, key := range passportKeys {
			passport[key] = strings.TrimSpace(r.FormValue(key))
		}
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

		// Keep the SQL Server schema contract already used by Repair.
		passportArgs := make([]any, 0, 22)
		passportArgs = append(passportArgs, d.Cod, d.Name, d.Name, d.Cod)
		for _, key := range passportKeys {
			passportArgs = append(passportArgs, passport[key])
		}
		passportArgs = append(passportArgs, now)

		const updateSQL = "UPDATE machine_passport SET device_name=@p1,source_name=@p2,source_cod=@p3,manufacturer_country=@p4,manufacturer_company=@p5,useful_life=@p6,manufacture_date=@p7,serial_number=@p8,commissioning_date=@p9,purchase_condition=@p10,technical_info=@p11,energy_consumption=@p12,other_energy=@p13,cooling_system=@p14,dimensions_length=@p15,dimensions_width=@p16,dimensions_height=@p17,accessories=@p18,operation_description=@p19,notes=@p20,updated_at=@p21 WHERE device_cod=@p22"
		updateArgs := append([]any{}, passportArgs[1:]...)
		updateArgs = append(updateArgs, d.Cod)
		res, err := tx.ExecContext(r.Context(), updateSQL, updateArgs...)
		if err != nil {
			http.Error(w, "passport save failed", http.StatusInternalServerError)
			return
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			insertSQL := "INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,manufacturer_country,manufacturer_company,useful_life,manufacture_date,serial_number,commissioning_date,purchase_condition,technical_info,energy_consumption,other_energy,cooling_system,dimensions_length,dimensions_width,dimensions_height,accessories,operation_description,notes,updated_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,@p16,@p17,@p18,@p19,@p20,@p21,@p22)"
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

	rows, err := db.QueryContext(r.Context(), "SELECT manufacturer_country,manufacturer_company,useful_life,manufacture_date,serial_number,commissioning_date,purchase_condition,technical_info,energy_consumption,other_energy,cooling_system,dimensions_length,dimensions_width,dimensions_height,accessories,operation_description,notes FROM machine_passport WHERE device_cod=@p1", cod)
	if err == nil {
		defer rows.Close()
		if rows.Next() {
			var values [17]sql.NullString
			if err := rows.Scan(&values[0], &values[1], &values[2], &values[3], &values[4], &values[5], &values[6], &values[7], &values[8], &values[9], &values[10], &values[11], &values[12], &values[13], &values[14], &values[15], &values[16]); err != nil {
				http.Error(w, "passport query failed", http.StatusInternalServerError)
				return
			}
			for i, key := range passportKeys {
				passport[key] = values[i].String
			}
		}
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

	web.Render(w, "device_profile.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Device": d, "Passport": passport, "ProductFlags": productFlags, "ProductUsage": productUsage})
}
