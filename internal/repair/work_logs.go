package repair

import (
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/web"
)

type RequestHoursRow struct {
	ID                                                                               string
	Number, Date, Device, DeviceName                                                 string
	Etefaghi, Pishgirane, Asasy, Tekrary, Sayer                                      int
	Barghi, Mekanik, Abzarsazi, Taminghate, Kontrol, Tasisat, Tolid, SayerDepartment int
	TotalHours                                                                       float64
}

func (h RequestHandler) ContractorWork(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.contractors", "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	a := r.URL.Query()
	q := `SELECT CAST(d.id AS NVARCHAR(50)),CAST(ISNULL(d.shomare_darkhast,0) AS NVARCHAR(50)),
 ISNULL(d.tarikhdarkhast,''),ISNULL(d.codedastgah,''),ISNULL(d.namdastgah,''),
 CAST(ISNULL(d.etefaghi,0) AS INT),CAST(ISNULL(d.pishgirane,0) AS INT),CAST(ISNULL(d.asasy,0) AS INT),
 CAST(ISNULL(d.tekrary,0) AS INT),CAST(ISNULL(d.sayer,0) AS INT),
 CAST(ISNULL(d.barghi,0) AS INT),CAST(ISNULL(d.mekanik,0) AS INT),CAST(ISNULL(d.abzarsazi,0) AS INT),
 CAST(ISNULL(d.taminghate,0) AS INT),CAST(ISNULL(d.kontrol,0) AS INT),CAST(ISNULL(d.tasisat,0) AS INT),
 CAST(ISNULL(d.tolid,0) AS INT),CAST(ISNULL(d.sayertakhir,0) AS INT)
 FROM data d WHERE 1=1`
	p := []any{}
	if v := strings.TrimSpace(a.Get("from")); v != "" {
		q += " AND d.tarikhdarkhast >= ?"
		p = append(p, v)
	}
	if v := strings.TrimSpace(a.Get("to")); v != "" {
		q += " AND d.tarikhdarkhast <= ?"
		p = append(p, v)
	}
	q += " ORDER BY d.tarikhdarkhast DESC,d.id DESC"
	rows, err := d.QueryContext(r.Context(), q, p...)
	if err != nil {
		http.Error(w, "contractor work query failed", 500)
		return
	}
	defer rows.Close()
	var out []RequestHoursRow
	byID := map[string]int{}
	for rows.Next() {
		var x RequestHoursRow
		if err := rows.Scan(&x.ID, &x.Number, &x.Date, &x.Device, &x.DeviceName,
			&x.Etefaghi, &x.Pishgirane, &x.Asasy, &x.Tekrary, &x.Sayer,
			&x.Barghi, &x.Mekanik, &x.Abzarsazi, &x.Taminghate, &x.Kontrol, &x.Tasisat, &x.Tolid, &x.SayerDepartment); err != nil {
			continue
		}
		if !containsFa(x.Device, a.Get("device")) || !containsFa(x.DeviceName, a.Get("device_name")) {
			continue
		}
		byID[x.ID] = len(out)
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "contractor work query failed", 500)
		return
	}
	totalHours := 0.0
	workRows, err := d.QueryContext(r.Context(), "SELECT CAST(shomare_darkhast AS NVARCHAR(50)),ISNULL(saat,'') FROM mojry")
	if err != nil {
		http.Error(w, "contractor hours query failed", 500)
		return
	}
	for workRows.Next() {
		var id, raw string
		if workRows.Scan(&id, &raw) != nil {
			continue
		}
		if i, ok := byID[id]; ok {
			out[i].TotalHours += parseLegacyHours(raw)
		}
	}
	if err := workRows.Err(); err != nil {
		workRows.Close()
		http.Error(w, "contractor hours query failed", 500)
		return
	}
	workRows.Close()
	for i := range out {
		totalHours += out[i].TotalHours
		out[i].TotalHours = math.Round(out[i].TotalHours*10) / 10
	}
	totalHours = math.Round(totalHours*10) / 10
	web.Render(w, "contractor_work.html", map[string]any{
		"Rows": out, "Device": a.Get("device"), "DeviceName": a.Get("device_name"),
		"From": a.Get("from"), "To": a.Get("to"), "TotalHours": totalHours,
	})
}

func containsFa(value, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return true
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(filter))
}

func (h RequestHandler) ContractorWorkExport(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.contractors", "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	a := r.URL.Query()
	q := `SELECT CAST(d.id AS NVARCHAR(50)),CAST(ISNULL(d.shomare_darkhast,0) AS NVARCHAR(50)),
 ISNULL(d.tarikhdarkhast,''),ISNULL(d.codedastgah,''),ISNULL(d.namdastgah,''),
 CAST(ISNULL(d.etefaghi,0) AS INT),CAST(ISNULL(d.pishgirane,0) AS INT),CAST(ISNULL(d.asasy,0) AS INT),
 CAST(ISNULL(d.tekrary,0) AS INT),CAST(ISNULL(d.sayer,0) AS INT),
 CAST(ISNULL(d.barghi,0) AS INT),CAST(ISNULL(d.mekanik,0) AS INT),CAST(ISNULL(d.abzarsazi,0) AS INT),
 CAST(ISNULL(d.taminghate,0) AS INT),CAST(ISNULL(d.kontrol,0) AS INT),CAST(ISNULL(d.tasisat,0) AS INT),
 CAST(ISNULL(d.tolid,0) AS INT),CAST(ISNULL(d.sayertakhir,0) AS INT)
 FROM data d WHERE 1=1`
	p := []any{}
	if v := strings.TrimSpace(a.Get("from")); v != "" {
		q += " AND d.tarikhdarkhast >= ?"
		p = append(p, v)
	}
	if v := strings.TrimSpace(a.Get("to")); v != "" {
		q += " AND d.tarikhdarkhast <= ?"
		p = append(p, v)
	}
	q += " ORDER BY d.tarikhdarkhast DESC,d.id DESC"
	rows, err := d.QueryContext(r.Context(), q, p...)
	if err != nil {
		http.Error(w, "export query failed", 500)
		return
	}
	defer rows.Close()
	var out []RequestHoursRow
	byID := map[string]int{}
	for rows.Next() {
		var x RequestHoursRow
		if err := rows.Scan(&x.ID, &x.Number, &x.Date, &x.Device, &x.DeviceName,
			&x.Etefaghi, &x.Pishgirane, &x.Asasy, &x.Tekrary, &x.Sayer,
			&x.Barghi, &x.Mekanik, &x.Abzarsazi, &x.Taminghate, &x.Kontrol, &x.Tasisat, &x.Tolid, &x.SayerDepartment); err != nil {
			continue
		}
		if !containsFa(x.Device, a.Get("device")) || !containsFa(x.DeviceName, a.Get("device_name")) {
			continue
		}
		byID[x.ID] = len(out)
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "export query failed", 500)
		return
	}
	workRows, err := d.QueryContext(r.Context(), "SELECT CAST(shomare_darkhast AS NVARCHAR(50)),ISNULL(saat,'') FROM mojry")
	if err != nil {
		http.Error(w, "export hours query failed", 500)
		return
	}
	for workRows.Next() {
		var id, raw string
		if workRows.Scan(&id, &raw) != nil {
			continue
		}
		if i, ok := byID[id]; ok {
			out[i].TotalHours += parseLegacyHours(raw)
		}
	}
	if err := workRows.Err(); err != nil {
		workRows.Close()
		http.Error(w, "export hours query failed", 500)
		return
	}
	workRows.Close()
	data := make([][]string, 0, len(out))
	for _, x := range out {
		hours := fmt.Sprintf("%.1f", math.Round(x.TotalHours*10)/10)
		mark := func(v int) string {
			if v != 0 {
				return "✓"
			}
			return ""
		}
		data = append(data, []string{x.Number, x.Date, x.Device, x.DeviceName,
			mark(x.Etefaghi), mark(x.Pishgirane), mark(x.Asasy), mark(x.Tekrary), mark(x.Sayer),
			mark(x.Barghi), mark(x.Mekanik), mark(x.Abzarsazi), mark(x.Taminghate), mark(x.Kontrol),
			mark(x.Tasisat), mark(x.Tolid), mark(x.SayerDepartment), hours})
	}
	headers := []string{"شماره", "تاریخ درخواست", "کد دستگاه", "نام دستگاه", "تعمیرات اتفاقی", "پیشگیرانه", "تعمیرات اساسی", "خرابی تکراری", "سایر", "برق", "مکانیک", "ابزار سازی", "تامین قطعه", "کنترل", "تاسیسات", "تولید", "سایر", "جمع نفر ساعت"}
	xlsx, err := buildPassportXLSX(headers, data)
	if err != nil {
		http.Error(w, "excel generation failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=contractor_work.xlsx")
	_, _ = w.Write(xlsx)
}

func (h RequestHandler) Consumables(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.materials", "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	a := r.URL.Query()
	rows, err := d.QueryContext(r.Context(), "SELECT mv.id,mv.code,mv.name,mv.qty,mv.vahed,mv.kod_dastgah,mv.tarikh,d.shomare_darkhast,d.namdastgah FROM mvademasrafi mv LEFT JOIN data d ON d.id=mv.shomare_darkhast ORDER BY mv.id DESC")
	if err != nil {
		http.Error(w, "consumables query failed", 500)
		return
	}
	defer rows.Close()
	type Row struct{ ID, Code, Name, Qty, Unit, Device, Date, Request, DeviceName string }
	var out []Row
	for rows.Next() {
		var x Row
		if rows.Scan(&x.ID, &x.Code, &x.Name, &x.Qty, &x.Unit, &x.Device, &x.Date, &x.Request, &x.DeviceName) != nil {
			continue
		}
		if !containsFa(x.Device, a.Get("device")) || !containsFa(x.DeviceName, a.Get("device_name")) || !containsFa(x.Code, a.Get("goods")) {
			continue
		}
		out = append(out, x)
	}
	web.Render(w, "consumables.html", map[string]any{"Rows": out, "Device": a.Get("device"), "DeviceName": a.Get("device_name"), "Goods": a.Get("goods")})
}

func (h RequestHandler) ConsumablesExport(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.materials", "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	a := r.URL.Query()
	rows, err := d.QueryContext(r.Context(), "SELECT mv.id,mv.code,mv.name,mv.qty,mv.vahed,mv.kod_dastgah,mv.tarikh,d.shomare_darkhast,d.namdastgah FROM mvademasrafi mv LEFT JOIN data d ON d.id=mv.shomare_darkhast ORDER BY mv.id DESC")
	if err != nil {
		http.Error(w, "consumables export query failed", 500)
		return
	}
	defer rows.Close()
	var data [][]string
	for rows.Next() {
		var id, c, n, q, u, dc, dt, rn, dn string
		if rows.Scan(&id, &c, &n, &q, &u, &dc, &dt, &rn, &dn) != nil {
			continue
		}
		if !containsFa(dc, a.Get("device")) || !containsFa(dn, a.Get("device_name")) || !containsFa(c, a.Get("goods")) {
			continue
		}
		data = append(data, []string{id, c, n, q, u, rn, dc, dn, dt})
	}
	x, err := buildPassportXLSX([]string{"ردیف", "کد کالا", "نام کالا", "تعداد", "واحد", "شماره درخواست", "کد دستگاه", "نام دستگاه", "تاریخ"}, data)
	if err != nil {
		http.Error(w, "excel generation failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=consumables.xlsx")
	_, _ = w.Write(x)
}
