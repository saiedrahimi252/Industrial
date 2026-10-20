package production

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	Config   config.Config
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

func (h Handler) open(r *http.Request) (*sql.DB, error) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.CompanyDB == "" {
		return nil, fmt.Errorf("company session unavailable")
	}
	return h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
}

func queryMaps(db *sql.DB, ctx context.Context, q string, args ...any) ([]map[string]any, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range vals {
			ptr[i] = &vals[i]
		}
		if err := rows.Scan(ptr...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, k := range cols {
			m[k] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (h Handler) MasterData(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "POST" {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", 405)
		return
	}
	db, err := h.open(r)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده برقرار نشد.", 500)
		return
	} // pooled: do not close
	kind := strings.TrimPrefix(r.URL.Path, "/production/master/")
	if kind == "" {
		kind = "products"
	}
	if r.Method == "POST" {
		if err := h.create(db, r, kind); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		http.Redirect(w, r, "/production/master/"+kind, 303)
		return
	}
	data := map[string]any{"Kind": kind, "PermissionGroups": auth.PermissionGroups}
	switch kind {
	case "products":
		data["Rows"], err = queryMaps(db, r.Context(), "SELECT id,code,name,unit,is_active FROM production_products ORDER BY name")
	case "stations":
		data["Rows"], err = queryMaps(db, r.Context(), "SELECT id,code,name,stage_name,standard_qty_8h,standard_qty_1h,cycle_time_seconds,time_weight,is_active FROM production_stations ORDER BY name")
	case "machines":
		data["Stations"], err = queryMaps(db, r.Context(), "SELECT id,code,name FROM production_stations WHERE is_active=1 ORDER BY name")
		if err == nil {
			data["Rows"], err = queryMaps(db, r.Context(), "SELECT m.id,m.code,m.name,m.cmms_device_code,s.name station_name FROM production_machines m JOIN production_stations s ON s.id=m.station_id ORDER BY m.name")
		}
	case "employees":
		data["Rows"], err = queryMaps(db, r.Context(), "SELECT id,personnel_code,full_name,is_active,user_id FROM production_employees ORDER BY personnel_code")
	case "shifts":
		data["Rows"], err = queryMaps(db, r.Context(), "SELECT id,code,name,start_time,end_time,crosses_midnight,is_active FROM production_shifts ORDER BY code")
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	web.Render(w, "production_master.html", data)
}

func (h Handler) create(db *sql.DB, r *http.Request, kind string) error {
	v := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	switch kind {
	case "products":
		_, err := db.ExecContext(r.Context(), "INSERT INTO production_products(code,name,unit,is_active) VALUES(@p1,@p2,@p3,1)", v("code"), v("name"), v("unit"))
		return err
	case "stations":
		_, err := db.ExecContext(r.Context(), "INSERT INTO production_stations(code,name,stage_name,is_active) VALUES(@p1,@p2,@p3,1)", v("code"), v("name"), v("stage_name"))
		return err
	case "machines":
		sid, e := strconv.ParseInt(v("station_id"), 10, 64)
		if e != nil {
			return e
		}
		_, err := db.ExecContext(r.Context(), "INSERT INTO production_machines(code,name,cmms_device_code,station_id,is_active) VALUES(@p1,@p2,@p3,@p4,1)", v("code"), v("name"), v("cmms_device_code"), sid)
		return err
	case "employees":
		_, err := db.ExecContext(r.Context(), "INSERT INTO production_employees(personnel_code,full_name,is_active,user_id) VALUES(@p1,@p2,1,NULL)", v("personnel_code"), v("full_name"))
		return err
	case "shifts":
		_, err := db.ExecContext(r.Context(), "INSERT INTO production_shifts(code,name,start_time,end_time,crosses_midnight,is_active) VALUES(@p1,@p2,@p3,@p4,@p5,1)", v("code"), v("name"), v("start_time"), v("end_time"), v("crosses_midnight") == "1")
		return err
	}
	return nil
}
