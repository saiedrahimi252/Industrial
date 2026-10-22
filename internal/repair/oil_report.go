package repair

import (
	"fmt"
	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
	"net/http"
	"strconv"
	"strings"
)

type OilReportHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}
type oilReportRow struct {
	Date, Oil, Unit, Device, Reason, User string
	Qty                                   float64
}
type oilReportTotal struct {
	Oil, Unit string
	Qty       float64
	Count     int64
}
type oilReportDevice struct {
	Code, Name string
}

func (h OilReportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if s.Role != "admin" && !containsPermission(s.Permissions, "oil.manage") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if err = ensureOilInventorySchema(r, db); err != nil {
		http.Error(w, "report unavailable", 500)
		return
	}
	q := r.URL.Query()
	from, to := strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to"))
	itemID, device := strings.TrimSpace(q.Get("item_id")), strings.TrimSpace(q.Get("device"))
	if len(from) > 30 || len(to) > 30 || len(device) > 255 {
		http.Error(w, "invalid filter", 400)
		return
	}
	var selectedID int64
	if itemID != "" {
		selectedID, err = strconv.ParseInt(itemID, 10, 64)
		if err != nil || selectedID <= 0 {
			http.Error(w, "invalid item", 400)
			return
		}
	}
	where := " WHERE m.movement_type='out'"
	args := []any{}
	add := func(condition string, value any) {
		args = append(args, value)
		where += fmt.Sprintf(" AND "+condition, len(args))
	}
	if from != "" {
		add("m.movement_date>=@p%d", from)
	}
	if to != "" {
		add("m.movement_date<=@p%d", to)
	}
	if selectedID > 0 {
		add("m.item_id=@p%d", selectedID)
	}
	if device != "" {
		add("m.device_code=@p%d", device)
	}
	query := "SELECT m.movement_date,i.name,i.unit,CASE WHEN NULLIF(LTRIM(RTRIM(d.name)),'') IS NOT NULL THEN d.name + ' (' + ISNULL(m.device_code,'') + ')' ELSE ISNULL(m.device_code,'') END,ISNULL(m.reason,''),ISNULL(m.username,''),m.qty FROM dbo.oil_movements m JOIN dbo.oil_items i ON i.id=m.item_id LEFT JOIN dbo.dastgahjadid d ON d.cod=m.device_code" + where + " ORDER BY m.id DESC"
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "report query failed", 500)
		return
	}
	entries := []oilReportRow{}
	totals := []oilReportTotal{}
	indexes := map[string]int{}
	for rows.Next() {
		var x oilReportRow
		if err = rows.Scan(&x.Date, &x.Oil, &x.Unit, &x.Device, &x.Reason, &x.User, &x.Qty); err != nil {
			break
		}
		entries = append(entries, x)
		key := x.Oil + "\x00" + x.Unit
		if idx, ok := indexes[key]; ok {
			totals[idx].Qty += x.Qty
			totals[idx].Count++
		} else {
			indexes[key] = len(totals)
			totals = append(totals, oilReportTotal{Oil: x.Oil, Unit: x.Unit, Qty: x.Qty, Count: 1})
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		http.Error(w, "report read failed", 500)
		return
	}
	items := []struct {
		ID   int64
		Name string
	}{}
	itemRows, e := db.QueryContext(r.Context(), "SELECT id,name FROM dbo.oil_items ORDER BY name")
	if e != nil {
		http.Error(w, "oil list unavailable", 500)
		return
	}
	for itemRows.Next() {
		var x struct {
			ID   int64
			Name string
		}
		if e = itemRows.Scan(&x.ID, &x.Name); e != nil {
			break
		}
		items = append(items, x)
	}
	if e == nil {
		e = itemRows.Err()
	}
	itemRows.Close()
	if e != nil {
		http.Error(w, "oil list unavailable", 500)
		return
	}
	devices := []oilReportDevice{}
	deviceRows, e := db.QueryContext(r.Context(), "SELECT DISTINCT m.device_code,ISNULL(NULLIF(LTRIM(RTRIM(d.name)),''),m.device_code) FROM dbo.oil_movements m LEFT JOIN dbo.dastgahjadid d ON d.cod=m.device_code WHERE m.movement_type='out' AND m.device_code IS NOT NULL AND m.device_code<>'' ORDER BY ISNULL(NULLIF(LTRIM(RTRIM(d.name)),''),m.device_code),m.device_code")
	if e == nil {
		for deviceRows.Next() {
			var v oilReportDevice
			if deviceRows.Scan(&v.Code, &v.Name) == nil {
				devices = append(devices, v)
			}
		}
		deviceRows.Close()
	}
	web.Render(w, "oil_report.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Items": items, "Devices": devices, "Rows": entries, "Totals": totals, "Count": len(entries), "From": from, "To": to, "SelectedID": selectedID, "Device": device})
}
