package repair

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/saiedrahimi252/industrial/internal/web"
)

// ContractorWorkRow: هر ردیف دقیقاً یک ثبت کارکرد مجری است؛ مشابه گزارش Repair.
type ContractorWorkRow struct {
	Code, Name, RequestNumber, Date, Hours, DeviceCode, DeviceName, WorkDone string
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
	q := `SELECT ISNULL(CAST(m.kod_mojri AS NVARCHAR(100)),''),
 ISNULL(m.nam_mojri,''), CAST(ISNULL(d.shomare_darkhast,0) AS NVARCHAR(50)),
 ISNULL(m.tarikh,''), ISNULL(m.saat,''), ISNULL(m.kod_dastgah,''), ISNULL(d.namdastgah,''), ISNULL(d.sharhekareanjamshode,'')
 FROM mojry m LEFT JOIN data d ON d.id=m.shomare_darkhast WHERE 1=1`
	args := []any{}
	if v := strings.TrimSpace(a.Get("from")); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND m.tarikh >= @p%d", len(args))
	}
	if v := strings.TrimSpace(a.Get("to")); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND m.tarikh <= @p%d", len(args))
	}
	q += " ORDER BY m.tarikh DESC, m.id DESC"
	rows, err := d.QueryContext(r.Context(), q, args...)
	if err != nil {
		http.Error(w, "contractor work query failed", 500)
		return
	}
	defer rows.Close()
	var out []ContractorWorkRow
	totalHours := 0.0
	for rows.Next() {
		var x ContractorWorkRow
		if err := rows.Scan(&x.Code, &x.Name, &x.RequestNumber, &x.Date, &x.Hours, &x.DeviceCode, &x.DeviceName, &x.WorkDone); err != nil {
			http.Error(w, "contractor work query failed", 500)
			return
		}
		if !containsFa(x.Name, a.Get("name")) ||
			!containsFa(x.DeviceCode, a.Get("device")) ||
			!containsFa(x.DeviceName, a.Get("device_name")) {
			continue
		}
		totalHours += parseLegacyHours(x.Hours)
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "contractor work query failed", 500)
		return
	}
	_ = rows.Close()
	taskRows, taskHours, taskErr := completedMaintenanceTaskRows(r.Context(), d, a.Get("name"), a.Get("device"), a.Get("device_name"), a.Get("from"), a.Get("to"))
	if taskErr != nil {
		http.Error(w, "completed maintenance tasks query failed", 500)
		return
	}
	out = append(out, taskRows...)
	totalHours += taskHours
	web.Render(w, "contractor_work.html", map[string]any{
		"Rows": out, "Device": a.Get("device"), "DeviceName": a.Get("device_name"),
		"Name": a.Get("name"), "From": a.Get("from"), "To": a.Get("to"),
		"TotalHours": totalHours,
	})
}

func normalizeReportSearch(value string) string {
	value = strings.ToLower(value)
	// Persian and Arabic keyboards, copied text, and older records may use
	// different Unicode forms for the same visible name.
	replacer := strings.NewReplacer(
		"ي", "ی", "ى", "ی", "ئ", "ی",
		"ك", "ک",
		"أ", "ا", "إ", "ا", "آ", "ا", "ٱ", "ا",
		"ة", "ه",
		"\u200c", "", "\u200f", "", "\u200e", "",
		"\u202a", "", "\u202b", "", "\u202c", "",
		"\u202d", "", "\u202e", "", "\u2066", "",
		"\u2067", "", "\u2068", "", "\u2069", "",
		"\u0640", "",
		"\u00a0", " ",
	)
	value = replacer.Replace(value)
	var b strings.Builder
	for _, r := range value {
		// Ignore Arabic/Persian vowel marks and other combining marks.
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Mc, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func containsFa(value, filter string) bool {
	filter = normalizeReportSearch(filter)
	if filter == "" {
		return true
	}
	return strings.Contains(normalizeReportSearch(value), filter)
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
	q := `SELECT ISNULL(CAST(m.kod_mojri AS NVARCHAR(100)),''),
 ISNULL(m.nam_mojri,''), CAST(ISNULL(d.shomare_darkhast,0) AS NVARCHAR(50)),
 ISNULL(m.tarikh,''), ISNULL(m.saat,''), ISNULL(m.kod_dastgah,''), ISNULL(d.namdastgah,''), ISNULL(d.sharhekareanjamshode,'')
 FROM mojry m LEFT JOIN data d ON d.id=m.shomare_darkhast WHERE 1=1`
	args := []any{}
	if v := strings.TrimSpace(a.Get("from")); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND m.tarikh >= @p%d", len(args))
	}
	if v := strings.TrimSpace(a.Get("to")); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND m.tarikh <= @p%d", len(args))
	}
	q += " ORDER BY m.tarikh DESC, m.id DESC"
	rows, err := d.QueryContext(r.Context(), q, args...)
	if err != nil {
		http.Error(w, "contractor work export query failed", 500)
		return
	}
	defer rows.Close()
	var data [][]string
	for rows.Next() {
		var x ContractorWorkRow
		if err := rows.Scan(&x.Code, &x.Name, &x.RequestNumber, &x.Date, &x.Hours, &x.DeviceCode, &x.DeviceName, &x.WorkDone); err != nil {
			http.Error(w, "contractor work export query failed", 500)
			return
		}
		if !containsFa(x.Name, a.Get("name")) ||
			!containsFa(x.DeviceCode, a.Get("device")) ||
			!containsFa(x.DeviceName, a.Get("device_name")) {
			continue
		}
		data = append(data, []string{x.Code, x.Name, x.RequestNumber, x.Date, x.Hours, x.DeviceCode, x.DeviceName, x.WorkDone})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "contractor work export query failed", 500)
		return
	}
	_ = rows.Close()
	taskRows, _, taskErr := completedMaintenanceTaskRows(r.Context(), d, a.Get("name"), a.Get("device"), a.Get("device_name"), a.Get("from"), a.Get("to"))
	if taskErr != nil {
		http.Error(w, "completed maintenance tasks export query failed", 500)
		return
	}
	for _, x := range taskRows {
		data = append(data, []string{x.Code, x.Name, x.RequestNumber, x.Date, x.Hours, x.DeviceCode, x.DeviceName, x.WorkDone})
	}
	xlsx, err := buildPassportXLSX([]string{"کد مجری", "نام اپراتور / مسئول کار", "شماره درخواست", "تاریخ", "نفر ساعت", "کد دستگاه", "نام دستگاه", "کار انجام‌شده"}, data)
	if err != nil {
		http.Error(w, "excel generation failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=contractor_work.xlsx")
	_, _ = w.Write(xlsx)
}

// completedMaintenanceTaskRows adds manually registered maintenance tasks to the
// contractor work report. Stored duration remains in minutes; reports show hours.
func completedMaintenanceTaskRows(ctx context.Context, d *sql.DB, nameFilter, deviceFilter, deviceNameFilter, from, to string) ([]ContractorWorkRow, float64, error) {
	var exists int
	if err := d.QueryRowContext(ctx, "SELECT CASE WHEN OBJECT_ID('dbo.maintenance_tasks','U') IS NULL THEN 0 ELSE 1 END").Scan(&exists); err != nil {
		return nil, 0, err
	}
	if exists == 0 {
		return nil, 0, nil
	}
	// Repair stores the person who performed the task in assignee_user_id.
	// created_by_user_id is only the creator and must not be shown as the executor.
	var hasAssigneeUserID int
	if err := d.QueryRowContext(ctx, "SELECT CASE WHEN COL_LENGTH('dbo.maintenance_tasks','assignee_user_id') IS NULL THEN 0 ELSE 1 END").Scan(&hasAssigneeUserID); err != nil {
		return nil, 0, err
	}
	assigneeExpr := "COALESCE(NULLIF(LTRIM(RTRIM(t.assignee_name)),''), NULLIF(LTRIM(RTRIM(creator.full_name)),''), creator.username, '')"
	joins := "LEFT JOIN dbo.dastgahjadid dev ON dev.cod=t.device_code LEFT JOIN dbo.users creator ON creator.id=t.created_by_user_id"
	if hasAssigneeUserID == 1 {
		assigneeExpr = "COALESCE(NULLIF(LTRIM(RTRIM(assignee.full_name)),''), NULLIF(LTRIM(RTRIM(assignee.username)),''), NULLIF(LTRIM(RTRIM(t.assignee_name)),''), NULLIF(LTRIM(RTRIM(creator.full_name)),''), creator.username, '')"
		joins += " LEFT JOIN dbo.users assignee ON assignee.id=t.assignee_user_id"
	}
	q := "SELECT t.id, ISNULL(t.title,''), " + assigneeExpr + ", ISNULL(t.task_date,''), ISNULL(t.device_code,''), ISNULL(dev.name,''), t.duration_minutes, ISNULL(t.notes,'') FROM dbo.maintenance_tasks t " + joins + " WHERE t.status='done'"
	args := []any{}
	if v := strings.TrimSpace(from); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND t.task_date >= @p%d", len(args))
	}
	if v := strings.TrimSpace(to); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND t.task_date <= @p%d", len(args))
	}
	q += " ORDER BY t.task_date DESC, t.id DESC"
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []ContractorWorkRow
	total := 0.0
	for rows.Next() {
		var id int64
		var title, name, date, device, deviceName, notes string
		var minutes sql.NullInt64
		if err := rows.Scan(&id, &title, &name, &date, &device, &deviceName, &minutes, &notes); err != nil {
			return nil, 0, err
		}
		if !containsFa(name, nameFilter) || !containsFa(device, deviceFilter) || !containsFa(deviceName, deviceNameFilter) {
			continue
		}
		hours := ""
		if minutes.Valid {
			// Display task duration as HH:MM (e.g. 150 minutes => 02:30), not decimal hours.
			m := minutes.Int64
			hours = fmt.Sprintf("%02d:%02d", m/60, m%60)
			total += float64(m) / 60
		}
		workDone := strings.TrimSpace(title)
		if strings.TrimSpace(notes) != "" {
			if workDone != "" {
				workDone += " | "
			}
			workDone += strings.TrimSpace(notes)
		}
		out = append(out, ContractorWorkRow{
			Code: "", Name: name, RequestNumber: fmt.Sprintf("کار دستی #%d", id),
			Date: date, Hours: hours, DeviceCode: device, DeviceName: deviceName, WorkDone: workDone,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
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
