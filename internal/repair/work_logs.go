package repair

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/web"
)

// ContractorWorkRow: هر ردیف دقیقاً یک ثبت کارکرد مجری است؛ مشابه گزارش Repair.
type ContractorWorkRow struct {
	Code, Name, RequestNumber, Date, Hours, DeviceCode, DeviceName, WorkDone, DetailURL string
}

func (h RequestHandler) ContractorWork(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
		return
	}
	if !allowed(s, "repair.contractors", "repair.request_search") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
		return
	}
	if err := ensurePreventiveInspectionColumns(r, d); err != nil {
		http.Error(w, "آماده‌سازی اطلاعات بازدیدها ناموفق بود.", 500)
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
		http.Error(w, "خواندن گزارش کارکرد مجریان ناموفق بود.", 500)
		return
	}
	defer rows.Close()
	var out []ContractorWorkRow
	totalHours := 0.0
	for rows.Next() {
		var x ContractorWorkRow
		if err := rows.Scan(&x.Code, &x.Name, &x.RequestNumber, &x.Date, &x.Hours, &x.DeviceCode, &x.DeviceName, &x.WorkDone); err != nil {
			http.Error(w, "خواندن گزارش کارکرد مجریان ناموفق بود.", 500)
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
		http.Error(w, "خواندن گزارش کارکرد مجریان ناموفق بود.", 500)
		return
	}
	_ = rows.Close()
	taskRows, taskHours, taskErr := completedMaintenanceTaskRows(r.Context(), d, a.Get("name"), a.Get("device"), a.Get("device_name"), a.Get("from"), a.Get("to"))
	if taskErr != nil {
		http.Error(w, "خواندن کارهای تکمیل‌شده تعمیرات ناموفق بود.", 500)
		return
	}
	out = append(out, taskRows...)
	totalHours += taskHours
	inspectionRows, inspectionHours, inspectionErr := preventiveInspectionWorkRows(r.Context(), d, a.Get("name"), a.Get("device"), a.Get("device_name"), a.Get("from"), a.Get("to"))
	if inspectionErr != nil {
		http.Error(w, "خواندن بازدیدهای انجام‌شده ناموفق بود.", 500)
		return
	}
	out = append(out, inspectionRows...)
	totalHours += inspectionHours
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
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
		return
	}
	if !allowed(s, "repair.contractors", "repair.request_search") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
		return
	}
	if err := ensurePreventiveInspectionColumns(r, d); err != nil {
		http.Error(w, "آماده‌سازی اطلاعات بازدیدها ناموفق بود.", 500)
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
		http.Error(w, "خواندن اطلاعات برای خروجی اکسل ناموفق بود.", 500)
		return
	}
	defer rows.Close()
	var data [][]string
	for rows.Next() {
		var x ContractorWorkRow
		if err := rows.Scan(&x.Code, &x.Name, &x.RequestNumber, &x.Date, &x.Hours, &x.DeviceCode, &x.DeviceName, &x.WorkDone); err != nil {
			http.Error(w, "خواندن اطلاعات برای خروجی اکسل ناموفق بود.", 500)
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
		http.Error(w, "خواندن اطلاعات برای خروجی اکسل ناموفق بود.", 500)
		return
	}
	_ = rows.Close()
	taskRows, _, taskErr := completedMaintenanceTaskRows(r.Context(), d, a.Get("name"), a.Get("device"), a.Get("device_name"), a.Get("from"), a.Get("to"))
	if taskErr != nil {
		http.Error(w, "خواندن کارهای تکمیل‌شده برای خروجی اکسل ناموفق بود.", 500)
		return
	}
	for _, x := range taskRows {
		data = append(data, []string{x.Code, x.Name, x.RequestNumber, x.Date, x.Hours, x.DeviceCode, x.DeviceName, x.WorkDone})
	}
	inspectionRows, _, inspectionErr := preventiveInspectionWorkRows(r.Context(), d, a.Get("name"), a.Get("device"), a.Get("device_name"), a.Get("from"), a.Get("to"))
	if inspectionErr != nil {
		http.Error(w, "خواندن بازدیدها برای خروجی اکسل ناموفق بود.", 500)
		return
	}
	for _, x := range inspectionRows {
		data = append(data, []string{x.Code, x.Name, x.RequestNumber, x.Date, x.Hours, x.DeviceCode, x.DeviceName, x.WorkDone})
	}
	xlsx, err := buildPassportXLSX([]string{"کد مجری", "نام اپراتور / مسئول کار", "شماره درخواست", "تاریخ", "نفر ساعت", "کد دستگاه", "نام دستگاه", "کار انجام‌شده"}, data)
	if err != nil {
		http.Error(w, "ساخت فایل اکسل ناموفق بود.", 500)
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
			Date: date, Hours: hours, DeviceCode: device, DeviceName: deviceName, WorkDone: workDone, DetailURL: fmt.Sprintf("/tasks/%d/edit", id),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// preventiveInspectionWorkRows adds completed preventive/predictive inspections to the same
// contractor-hours report. Duration is computed from the saved start/end times and stored in minutes.
func preventiveInspectionWorkRows(ctx context.Context, d *sql.DB, nameFilter, deviceFilter, deviceNameFilter, from, to string) ([]ContractorWorkRow, float64, error) {
	q := `SELECT p.id,
		COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)),''), NULLIF(LTRIM(RTRIM(u.username)),''), NULLIF(LTRIM(RTRIM(p.bazresh_konande)),''), ''),
		ISNULL(p.tarikh,''), ISNULL(p.kod_dastgah,''), COALESCE(NULLIF(LTRIM(RTRIM(dev.name)),''), NULLIF(LTRIM(RTRIM(p.nam_dastgah)),''), ''),
		p.modat_daghighe, ISNULL(p.noe_bazdid,''), ISNULL(p.saat_shoro,''), ISNULL(p.saat_payan,'')
		FROM dbo.bazdid_pishgirane p
		LEFT JOIN dbo.users u ON u.id=p.bazresh_user_id
		LEFT JOIN dbo.dastgahjadid dev ON dev.cod=p.kod_dastgah
		WHERE p.modat_daghighe IS NOT NULL AND p.modat_daghighe > 0`
	args := []any{}
	if v := strings.TrimSpace(from); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND p.tarikh >= @p%d", len(args))
	}
	if v := strings.TrimSpace(to); v != "" {
		args = append(args, v)
		q += fmt.Sprintf(" AND p.tarikh <= @p%d", len(args))
	}
	q += " ORDER BY p.tarikh DESC, p.id DESC"
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []ContractorWorkRow
	total := 0.0
	for rows.Next() {
		var id int64
		var name, date, device, deviceName, typ, start, end string
		var minutes sql.NullInt64
		if err := rows.Scan(&id, &name, &date, &device, &deviceName, &minutes, &typ, &start, &end); err != nil {
			return nil, 0, err
		}
		if !containsFa(name, nameFilter) || !containsFa(device, deviceFilter) || !containsFa(deviceName, deviceNameFilter) {
			continue
		}
		if !minutes.Valid || minutes.Int64 <= 0 {
			continue
		}
		m := minutes.Int64
		workDone := "بازدید " + strings.TrimSpace(typ)
		if start != "" || end != "" {
			workDone += " (" + start + " تا " + end + ")"
		}
		out = append(out, ContractorWorkRow{
			Name: name, RequestNumber: fmt.Sprintf("بازدید #%d", id), Date: date,
			Hours: fmt.Sprintf("%02d:%02d", m/60, m%60), DeviceCode: device, DeviceName: deviceName,
			WorkDone: workDone, DetailURL: fmt.Sprintf("/inspections/preventive/%d", id),
		})
		total += float64(m) / 60
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

type EmployeeHoursPerson struct {
	UserID        int64
	PersonnelCode string
	FullName      string
}

type EmployeeHoursRow struct {
	UserID                                                                                                                         int64
	PersonnelCode, EmployeeName, RequestNumber, Date, Hours, PresenceDuration, DeviceCode, DeviceName, WorkDone, Source, DetailURL string
}

type EmployeeHoursSummary struct {
	PersonnelCode, EmployeeName string
	WorkCount                   int
	TotalHours                  float64
}

func employeeHoursSummaries(rows []EmployeeHoursRow) []EmployeeHoursSummary {
	byName := map[string]*EmployeeHoursSummary{}
	for _, row := range rows {
		key := normalizeReportSearch(row.PersonnelCode + "|" + row.EmployeeName)
		s := byName[key]
		if s == nil {
			s = &EmployeeHoursSummary{PersonnelCode: row.PersonnelCode, EmployeeName: row.EmployeeName}
			byName[key] = s
		}
		s.WorkCount++
		parts := strings.Split(normalizeDigits(row.Hours), ":")
		if len(parts) == 2 {
			h, errH := strconv.Atoi(parts[0])
			m, errM := strconv.Atoi(parts[1])
			if errH == nil && errM == nil && h >= 0 && m >= 0 && m < 60 {
				s.TotalHours += float64(h*60+m) / 60
			}
		}
	}
	out := make([]EmployeeHoursSummary, 0, len(byName))
	for _, s := range byName {
		s.TotalHours = math.Round(s.TotalHours*100) / 100
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EmployeeName < out[j].EmployeeName })
	return out
}

type EmployeeHoursDay struct {
	UserID           int64
	PersonnelCode    string
	EmployeeName     string
	Date             string
	TotalHours       float64
	TotalMinutes     int64
	TotalDuration    string
	PresenceMinutes  int64
	PresenceDuration string
	HasPresence      bool
	OverPresence     bool
	WorkCount        int
	Rows             []EmployeeHoursRow
}

func employeeHoursByDay(rows []EmployeeHoursRow, attendanceByPersonDay map[string]string) []EmployeeHoursDay {
	byPersonDay := make(map[string]*EmployeeHoursDay)
	for _, row := range rows {
		dateKey := normalizeReportDate(row.Date)
		key := fmt.Sprintf("%d|%s", row.UserID, dateKey)
		day := byPersonDay[key]
		if day == nil {
			day = &EmployeeHoursDay{UserID: row.UserID, PersonnelCode: row.PersonnelCode, EmployeeName: row.EmployeeName, Date: row.Date}
			byPersonDay[key] = day
		}
		day.Rows = append(day.Rows, row)
		day.WorkCount++
		if presence := attendanceByPersonDay[key]; presence != "" {
			day.PresenceDuration = presence
			day.HasPresence = true
			parts := strings.Split(normalizeDigits(presence), ":")
			if len(parts) == 2 {
				h, errH := strconv.Atoi(parts[0])
				m, errM := strconv.Atoi(parts[1])
				if errH == nil && errM == nil && h >= 0 && m >= 0 && m < 60 {
					day.PresenceMinutes = int64(h*60 + m)
				}
			}
		}
		parts := strings.Split(normalizeDigits(row.Hours), ":")
		if len(parts) == 2 {
			h, errH := strconv.Atoi(parts[0])
			m, errM := strconv.Atoi(parts[1])
			if errH == nil && errM == nil && h >= 0 && m >= 0 && m < 60 {
				day.TotalMinutes += int64(h*60 + m)
			}
		}
	}
	out := make([]EmployeeHoursDay, 0, len(byPersonDay))
	for _, day := range byPersonDay {
		day.TotalHours = math.Round((float64(day.TotalMinutes)/60)*100) / 100
		day.TotalDuration = fmt.Sprintf("%02d:%02d", day.TotalMinutes/60, day.TotalMinutes%60)
		if day.HasPresence {
			day.OverPresence = day.TotalMinutes > day.PresenceMinutes
		}
		out = append(out, *day)
	}
	sort.Slice(out, func(i, j int) bool {
		left, right := normalizeReportDate(out[i].Date), normalizeReportDate(out[j].Date)
		if left != right {
			return left > right
		}
		return out[i].EmployeeName < out[j].EmployeeName
	})
	return out
}
func normalizeReportDate(value string) string {
	value = strings.TrimSpace(normalizeDigits(value))
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		y, m, d := jalali.GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
		value = jalali.Format(y, m, d)
	}
	return strings.NewReplacer("/", "", "-", "", ".", "", " ", "").Replace(value)
}

// employeeAttendanceDurations returns per-person daily presence and the daily
// total across the selected employees. Missing entry or exit times are not counted.
func employeeAttendanceDurations(ctx context.Context, d *sql.DB, employees []EmployeeHoursPerson, selectedUserID int64, from, to string) (map[string]string, map[string]int64, error) {
	perPerson := map[string]string{}
	perDate := map[string]int64{}
	var exists int
	if err := d.QueryRowContext(ctx, "SELECT CASE WHEN OBJECT_ID('dbo.employee_attendance','U') IS NULL THEN 0 ELSE 1 END").Scan(&exists); err != nil {
		return nil, nil, err
	}
	if exists == 0 {
		return perPerson, perDate, nil
	}
	// Keep older tenant databases compatible with break and mission reporting.
	_, err := d.ExecContext(ctx, `IF COL_LENGTH('dbo.employee_attendance','break_minutes') IS NULL
		ALTER TABLE dbo.employee_attendance ADD break_minutes INT NOT NULL CONSTRAINT DF_employee_attendance_break_minutes DEFAULT 0;
	IF OBJECT_ID('dbo.employee_missions','U') IS NULL
	BEGIN
		CREATE TABLE dbo.employee_missions (
			id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
			user_id BIGINT NOT NULL,
			work_date DATE NOT NULL,
			start_time CHAR(5) NOT NULL,
			end_time CHAR(5) NOT NULL,
			created_at DATETIME2 NOT NULL CONSTRAINT DF_employee_missions_created DEFAULT SYSDATETIME()
		)
	END`)
	if err != nil {
		return nil, nil, err
	}
	allowedUsers := map[int64]bool{}
	for _, p := range employees {
		if selectedUserID == 0 || p.UserID == selectedUserID {
			allowedUsers[p.UserID] = true
		}
	}
	rows, err := d.QueryContext(ctx, "SELECT user_id,CONVERT(varchar(10),work_date,23),ISNULL(entry_time,''),ISNULL(exit_time,''),ISNULL(break_minutes,0) FROM dbo.employee_attendance ORDER BY work_date")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	fromKey, toKey := normalizeReportDate(from), normalizeReportDate(to)
	for rows.Next() {
		var userID int64
		var gregorian, entry, exit string
		var breakMinutes int64
		if err := rows.Scan(&userID, &gregorian, &entry, &exit, &breakMinutes); err != nil {
			return nil, nil, err
		}
		if !allowedUsers[userID] || entry == "" || exit == "" {
			continue
		}
		parsed, err := time.Parse("2006-01-02", gregorian)
		if err != nil {
			continue
		}
		y, m, dayNum := jalali.GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
		date := jalali.Format(y, m, dayNum)
		dateKey := normalizeReportDate(date)
		if fromKey != "" && dateKey < fromKey || toKey != "" && dateKey > toKey {
			continue
		}
		start, errStart := time.Parse("15:04", entry)
		end, errEnd := time.Parse("15:04", exit)
		if errStart != nil || errEnd != nil {
			continue
		}
		minutes := int64(end.Hour()*60 + end.Minute() - start.Hour()*60 - start.Minute())
		if minutes < 0 {
			minutes += 24 * 60
		}
		minutes -= breakMinutes
		if minutes < 0 {
			minutes = 0
		}
		key := fmt.Sprintf("%d|%s", userID, dateKey)
		perPerson[key] = fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
		perDate[date] += minutes
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	// Deduct hourly leave only for the portion overlapping the recorded shift.
	// Keep leave records visible even when entry/exit are missing.
	leaveExists := 0
	if err := d.QueryRowContext(ctx, "SELECT CASE WHEN OBJECT_ID('dbo.employee_leaves','U') IS NULL THEN 0 ELSE 1 END").Scan(&leaveExists); err != nil {
		return nil, nil, err
	}
	if leaveExists == 1 {
		leaveRows, err := d.QueryContext(ctx, `SELECT l.user_id, CONVERT(varchar(10),l.work_date,23),
			l.start_time,l.end_time,ISNULL(a.entry_time,''),ISNULL(a.exit_time,'')
			FROM dbo.employee_leaves l
			LEFT JOIN dbo.employee_attendance a ON a.user_id=l.user_id AND a.work_date=l.work_date`)
		if err != nil {
			return nil, nil, err
		}
		for leaveRows.Next() {
			var userID int64
			var gregorian, startText, endText, entry, exit string
			if err := leaveRows.Scan(&userID, &gregorian, &startText, &endText, &entry, &exit); err != nil {
				leaveRows.Close()
				return nil, nil, err
			}
			if !allowedUsers[userID] {
				continue
			}
			parsed, err := time.Parse("2006-01-02", gregorian)
			if err != nil {
				continue
			}
			y, m, day := jalali.GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
			date := jalali.Format(y, m, day)
			dateKey := normalizeReportDate(date)
			if (fromKey != "" && dateKey < fromKey) || (toKey != "" && dateKey > toKey) {
				continue
			}
			key := fmt.Sprintf("%d|%s", userID, dateKey)
			if perPerson[key] == "" || entry == "" || exit == "" {
				continue
			}
			start, err1 := time.Parse("15:04", startText)
			end, err2 := time.Parse("15:04", endText)
			shiftStart, err3 := time.Parse("15:04", entry)
			shiftEnd, err4 := time.Parse("15:04", exit)
			if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
				continue
			}
			startMin, endMin := start.Hour()*60+start.Minute(), end.Hour()*60+end.Minute()
			shiftStartMin, shiftEndMin := shiftStart.Hour()*60+shiftStart.Minute(), shiftEnd.Hour()*60+shiftEnd.Minute()
			if shiftEndMin < shiftStartMin {
				shiftEndMin += 1440
			}
			if endMin <= startMin {
				continue
			}
			if startMin < shiftStartMin {
				startMin = shiftStartMin
			}
			if endMin > shiftEndMin {
				endMin = shiftEndMin
			}
			deduction := int64(endMin - startMin)
			if deduction <= 0 {
				continue
			}
			parts := strings.Split(perPerson[key], ":")
			if len(parts) != 2 {
				continue
			}
			h, _ := strconv.ParseInt(parts[0], 10, 64)
			min, _ := strconv.ParseInt(parts[1], 10, 64)
			remaining := h*60 + min
			if deduction > remaining {
				deduction = remaining
			}
			remaining -= deduction
			perPerson[key] = fmt.Sprintf("%02d:%02d", remaining/60, remaining%60)
			perDate[date] -= deduction
		}
		if err := leaveRows.Err(); err != nil {
			leaveRows.Close()
			return nil, nil, err
		}
		leaveRows.Close()
	}
	// Mission intervals are already inside the entry-to-exit attendance span.
	// They are displayed separately in attendance records and must not be
	// added again to presence duration or daily presence totals.

	return perPerson, perDate, nil
}

func (h RequestHandler) EmployeeHours(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", http.StatusInternalServerError)
		return
	}
	if !allowed(s, "repair.work_hours_report") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", http.StatusForbidden)
		return
	}
	selectedID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("employee_id")); raw != "" {
		selectedID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || selectedID < 1 {
			http.Error(w, "شناسه پرسنل نامعتبر است", http.StatusBadRequest)
			return
		}
	}
	employees, rows, total, err := employeeHoursReportData(r.Context(), d, selectedID, r.URL.Query().Get("from"), r.URL.Query().Get("to"), r.URL.Query().Get("search") == "1")
	attendanceByPersonDay := map[string]string{}
	if r.URL.Query().Get("search") == "1" {
		attendanceByPersonDay, _, err = employeeAttendanceDurations(r.Context(), d, employees, selectedID, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		if err != nil {
			http.Error(w, "خواندن ساعت حضور پرسنل ناموفق بود", http.StatusInternalServerError)
			return
		}
		for i := range rows {
			rows[i].PresenceDuration = attendanceByPersonDay[fmt.Sprintf("%d|%s", rows[i].UserID, normalizeReportDate(rows[i].Date))]
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "does not have report access") {
			http.Error(w, "دسترسی این پرسنل به گزارش مجاز نیست", http.StatusForbidden)
			return
		}
		http.Error(w, "خواندن جزئیات کارکرد تعمیرات ناموفق بود", http.StatusInternalServerError)
		return
	}
	days := employeeHoursByDay(rows, attendanceByPersonDay)
	var totalWorkMinutes, totalPresenceMinutes int64
	var presenceDays int
	for _, day := range days {
		totalWorkMinutes += day.TotalMinutes
		if day.HasPresence {
			totalPresenceMinutes += day.PresenceMinutes
			presenceDays++
		}
	}
	web.Render(w, "employee_hours.html", map[string]any{
		"Rows": rows, "Employees": employees, "Summaries": employeeHoursSummaries(rows), "Days": days, "TotalWorkDuration": fmt.Sprintf("%02d:%02d", totalWorkMinutes/60, totalWorkMinutes%60), "TotalPresenceDuration": fmt.Sprintf("%02d:%02d", totalPresenceMinutes/60, totalPresenceMinutes%60), "PresenceDays": presenceDays, "EmployeeID": func() string {
			if selectedID == 0 {
				return ""
			}
			return strconv.FormatInt(selectedID, 10)
		}(),
		"From": r.URL.Query().Get("from"), "To": r.URL.Query().Get("to"), "TotalHours": total, "Searched": r.URL.Query().Get("search") == "1",
	})
}

func (h RequestHandler) EmployeeHoursExport(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", http.StatusInternalServerError)
		return
	}
	if !allowed(s, "repair.work_hours_report") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", http.StatusForbidden)
		return
	}
	selectedID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("employee_id")); raw != "" {
		selectedID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || selectedID < 1 {
			http.Error(w, "شناسه پرسنل نامعتبر است", http.StatusBadRequest)
			return
		}
	}
	employees, rows, _, err := employeeHoursReportData(r.Context(), d, selectedID, r.URL.Query().Get("from"), r.URL.Query().Get("to"), true)
	if err != nil {
		if strings.Contains(err.Error(), "does not have report access") {
			http.Error(w, "دسترسی این پرسنل به گزارش مجاز نیست", http.StatusForbidden)
			return
		}
		http.Error(w, "تهیه خروجی کارکرد تعمیرات ناموفق بود", http.StatusInternalServerError)
		return
	}
	attendanceByPersonDay, _, err := employeeAttendanceDurations(r.Context(), d, employees, selectedID, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		http.Error(w, "خواندن ساعت حضور برای خروجی اکسل ناموفق بود", http.StatusInternalServerError)
		return
	}
	data := make([][]string, 0, len(rows))
	for _, x := range rows {
		presence := attendanceByPersonDay[fmt.Sprintf("%d|%s", x.UserID, normalizeReportDate(x.Date))]
		data = append(data, []string{x.PersonnelCode, x.EmployeeName, x.Date, presence, x.RequestNumber, x.Hours, x.DeviceCode, x.DeviceName, x.WorkDone, x.Source})
	}
	file, err := buildPassportXLSX([]string{"کد پرسنلی", "نام پرسنل", "تاریخ", "ساعت حضور روزانه", "شماره درخواست / کار", "مدت کار", "کد دستگاه", "نام دستگاه", "شرح کار", "منبع ثبت"}, data)
	if err != nil {
		http.Error(w, "ساخت فایل اکسل ناموفق بود", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=maintenance_employee_hours.xlsx")
	_, _ = w.Write(file)
}

func employeeHoursReportData(ctx context.Context, d *sql.DB, selectedUserID int64, from, to string, runReport bool) ([]EmployeeHoursPerson, []EmployeeHoursRow, float64, error) {
	peopleRows, err := d.QueryContext(ctx, `SELECT pe.user_id, ISNULL(pe.personnel_code,''), COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)),''), NULLIF(LTRIM(RTRIM(pe.full_name)),''), u.username) AS display_name
FROM dbo.production_employees pe INNER JOIN dbo.users u ON u.id=pe.user_id
WHERE pe.is_active=1 AND ISNULL(u.is_active,1)=1
  AND LOWER(LTRIM(RTRIM(ISNULL(u.role,''))))<>'admin'
  AND LTRIM(RTRIM(ISNULL(pe.personnel_code,'')))<>''
UNION ALL
SELECT u.id, COALESCE(NULLIF(LTRIM(RTRIM(pe.personnel_code)),''), CONCAT('ADMIN:',CAST(u.id AS NVARCHAR(30)))),
       COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)),''), NULLIF(LTRIM(RTRIM(pe.full_name)),''), u.username)
FROM dbo.users u
OUTER APPLY (SELECT TOP 1 personnel_code, full_name FROM dbo.production_employees
             WHERE user_id=u.id AND is_active=1 ORDER BY id DESC) pe
WHERE ISNULL(u.is_active,1)=1 AND LOWER(LTRIM(RTRIM(ISNULL(u.role,''))))='admin'
ORDER BY display_name`)
	if err != nil {
		return nil, nil, 0, err
	}
	var people []EmployeeHoursPerson
	byUser := map[int64]EmployeeHoursPerson{}
	byCode := map[string]EmployeeHoursPerson{}
	byName := map[string][]EmployeeHoursPerson{}
	for peopleRows.Next() {
		var p EmployeeHoursPerson
		if err := peopleRows.Scan(&p.UserID, &p.PersonnelCode, &p.FullName); err != nil {
			peopleRows.Close()
			return nil, nil, 0, err
		}
		p.PersonnelCode = strings.TrimSpace(p.PersonnelCode)
		p.FullName = strings.TrimSpace(p.FullName)
		people = append(people, p)
		byUser[p.UserID] = p
		if codeKey := normalizeReportSearch(p.PersonnelCode); codeKey != "" {
			byCode[codeKey] = p
		}
		key := normalizeReportSearch(p.FullName)
		if key != "" {
			byName[key] = append(byName[key], p)
		}
	}
	if err := peopleRows.Err(); err != nil {
		peopleRows.Close()
		return nil, nil, 0, err
	}
	peopleRows.Close()
	var selectedPerson EmployeeHoursPerson
	if selectedUserID > 0 {
		var ok bool
		selectedPerson, ok = byUser[selectedUserID]
		if !ok {
			return nil, nil, 0, fmt.Errorf("selected employee does not have report access")
		}
	}
	// Initial page load only lists eligible employees. Read historical work rows
	// after the user explicitly submits the filters.
	if !runReport {
		return people, nil, 0, nil
	}
	matchesSelected := func(p EmployeeHoursPerson) bool {
		return selectedUserID == 0 || p.UserID == selectedUserID
	}
	matchLegacy := func(code, name string) (EmployeeHoursPerson, bool) {
		if p, ok := byCode[normalizeReportSearch(code)]; ok {
			return p, true
		}
		matches := byName[normalizeReportSearch(name)]
		if len(matches) == 1 {
			return matches[0], true
		}
		return EmployeeHoursPerson{}, false
	}
	var out []EmployeeHoursRow
	totalHours := 0.0

	// Historical executor entries from maintenance requests.
	q := "SELECT ISNULL(CAST(m.kod_mojri AS NVARCHAR(100)),''), ISNULL(m.nam_mojri,''), CASE WHEN d.id IS NOT NULL THEN COALESCE(NULLIF(CAST(d.shomare_darkhast AS NVARCHAR(50)),''), CONCAT(N'درخواست #',CAST(d.id AS NVARCHAR(50)))) ELSE CONCAT(N'ثبت کارکرد #',CAST(m.id AS NVARCHAR(50))) END, ISNULL(d.id,0), ISNULL(m.tarikh,''), ISNULL(m.saat,''), ISNULL(m.kod_dastgah,''), COALESCE(NULLIF(LTRIM(RTRIM(d.namdastgah)),''), NULLIF(LTRIM(RTRIM(dev.name)),''), ''), ISNULL(d.sharhekareanjamshode,'') FROM dbo.mojry m OUTER APPLY (SELECT TOP 1 dx.id,dx.shomare_darkhast,dx.namdastgah,dx.sharhekareanjamshode FROM dbo.data dx WHERE dx.id=TRY_CONVERT(BIGINT,m.shomare_darkhast) OR dx.shomare_darkhast=TRY_CONVERT(BIGINT,m.shomare_darkhast) ORDER BY CASE WHEN dx.id=TRY_CONVERT(BIGINT,m.shomare_darkhast) THEN 0 ELSE 1 END,dx.id DESC) d LEFT JOIN dbo.dastgahjadid dev ON dev.cod=m.kod_dastgah WHERE 1=1"
	args := []any{}
	if strings.TrimSpace(from) != "" {
		args = append(args, strings.TrimSpace(from))
		q += fmt.Sprintf(" AND m.tarikh >= @p%d", len(args))
	}
	if strings.TrimSpace(to) != "" {
		args = append(args, strings.TrimSpace(to))
		q += fmt.Sprintf(" AND m.tarikh <= @p%d", len(args))
	}
	// Push the selected employee filter into SQL so the application does not
	// scan every historical executor row just to discard other employees.
	if selectedUserID > 0 {
		args = append(args, selectedPerson.PersonnelCode, selectedPerson.FullName)
		q += fmt.Sprintf(" AND (CAST(m.kod_mojri AS NVARCHAR(100)) = @p%d OR m.nam_mojri = @p%d)", len(args)-1, len(args))
	}
	q += " ORDER BY m.tarikh DESC, m.id DESC"
	workRows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, nil, 0, err
	}
	for workRows.Next() {
		var code, name, request, date, hours, device, deviceName, workDone string
		var requestID int64
		if err := workRows.Scan(&code, &name, &request, &requestID, &date, &hours, &device, &deviceName, &workDone); err != nil {
			workRows.Close()
			return nil, nil, 0, err
		}
		person, ok := matchLegacy(code, name)
		if !ok || !matchesSelected(person) {
			continue
		}
		minutes := int64(math.Round(parseLegacyHours(hours) * 60))
		if minutes < 0 {
			minutes = 0
		}
		totalHours += float64(minutes) / 60
		out = append(out, EmployeeHoursRow{
			UserID: person.UserID, PersonnelCode: person.PersonnelCode, EmployeeName: person.FullName,
			RequestNumber: request, Date: date, Hours: fmt.Sprintf("%02d:%02d", minutes/60, minutes%60),
			DeviceCode: device, DeviceName: deviceName, WorkDone: workDone, Source: "درخواست تعمیرات", DetailURL: func() string {
				if requestID > 0 {
					return fmt.Sprintf("/requests/%d?expected_number=%s", requestID, request)
				}
				return ""
			}(),
		})
	}
	if err := workRows.Err(); err != nil {
		workRows.Close()
		return nil, nil, 0, err
	}
	workRows.Close()

	// Include completed maintenance tasks, using the assignee rather than the creator.
	var tasksExist int
	if err := d.QueryRowContext(ctx, "SELECT CASE WHEN OBJECT_ID('dbo.maintenance_tasks','U') IS NULL THEN 0 ELSE 1 END").Scan(&tasksExist); err != nil {
		return nil, nil, 0, err
	}
	if tasksExist == 1 {
		var hasAssigneeID int
		if err := d.QueryRowContext(ctx, "SELECT CASE WHEN COL_LENGTH('dbo.maintenance_tasks','assignee_user_id') IS NULL THEN 0 ELSE 1 END").Scan(&hasAssigneeID); err != nil {
			return nil, nil, 0, err
		}
		userIDExpr := "CAST(0 AS BIGINT)"
		assigneeJoin := ""
		assigneeNameExpr := "ISNULL(t.assignee_name,'')"
		if hasAssigneeID == 1 {
			userIDExpr = "ISNULL(t.assignee_user_id,0)"
			assigneeJoin = " LEFT JOIN dbo.users assignee ON assignee.id=t.assignee_user_id"
			assigneeNameExpr = "COALESCE(NULLIF(LTRIM(RTRIM(assignee.full_name)),''), NULLIF(LTRIM(RTRIM(t.assignee_name)),''), assignee.username, '')"
		}
		taskQuery := "SELECT t.id, " + userIDExpr + ", " + assigneeNameExpr + ", ISNULL(t.task_date,''), ISNULL(t.device_code,''), ISNULL(dev.name,''), t.duration_minutes, ISNULL(t.title,''), ISNULL(t.notes,'') FROM dbo.maintenance_tasks t LEFT JOIN dbo.dastgahjadid dev ON dev.cod=t.device_code" + assigneeJoin + " WHERE t.status='done'"
		taskArgs := []any{}
		if strings.TrimSpace(from) != "" {
			taskArgs = append(taskArgs, strings.TrimSpace(from))
			taskQuery += fmt.Sprintf(" AND t.task_date >= @p%d", len(taskArgs))
		}
		if strings.TrimSpace(to) != "" {
			taskArgs = append(taskArgs, strings.TrimSpace(to))
			taskQuery += fmt.Sprintf(" AND t.task_date <= @p%d", len(taskArgs))
		}
		// Apply the employee filter in SQL as well; keep legacy tasks without a
		// linked user matchable by their stored assignee name.
		if selectedUserID > 0 {
			if hasAssigneeID == 1 {
				taskArgs = append(taskArgs, selectedUserID, selectedPerson.FullName)
				taskQuery += fmt.Sprintf(" AND (t.assignee_user_id = @p%d OR t.assignee_name = @p%d)", len(taskArgs)-1, len(taskArgs))
			} else {
				taskArgs = append(taskArgs, selectedPerson.FullName)
				taskQuery += fmt.Sprintf(" AND t.assignee_name = @p%d", len(taskArgs))
			}
		}
		taskQuery += " ORDER BY t.task_date DESC, t.id DESC"
		taskRows, err := d.QueryContext(ctx, taskQuery, taskArgs...)
		if err != nil {
			return nil, nil, 0, err
		}
		for taskRows.Next() {
			var id, assigneeID int64
			var name, date, device, deviceName, title, notes string
			var duration sql.NullInt64
			if err := taskRows.Scan(&id, &assigneeID, &name, &date, &device, &deviceName, &duration, &title, &notes); err != nil {
				taskRows.Close()
				return nil, nil, 0, err
			}
			var person EmployeeHoursPerson
			var ok bool
			if assigneeID > 0 {
				person, ok = byUser[assigneeID]
			} else {
				matches := byName[normalizeReportSearch(name)]
				if len(matches) == 1 {
					person, ok = matches[0], true
				}
			}
			if !ok || !matchesSelected(person) {
				continue
			}
			hours := ""
			if duration.Valid && duration.Int64 >= 0 {
				hours = fmt.Sprintf("%02d:%02d", duration.Int64/60, duration.Int64%60)
				totalHours += float64(duration.Int64) / 60
			}
			workDone := strings.TrimSpace(title)
			if strings.TrimSpace(notes) != "" {
				if workDone != "" {
					workDone += " | "
				}
				workDone += strings.TrimSpace(notes)
			}
			out = append(out, EmployeeHoursRow{
				UserID: person.UserID, PersonnelCode: person.PersonnelCode, EmployeeName: person.FullName,
				RequestNumber: fmt.Sprintf("کار دستی #%d", id), Date: date, Hours: hours,
				DeviceCode: device, DeviceName: deviceName, WorkDone: workDone, Source: "بخش کارها", DetailURL: fmt.Sprintf("/tasks/%d/edit", id),
			})
		}
		if err := taskRows.Err(); err != nil {
			taskRows.Close()
			return nil, nil, 0, err
		}
		taskRows.Close()
	}
	// Add the same recorded inspection data used by the maintenance work report
	// to the employee-level repair work details, attributed to the actual inspector.
	inspectionQuery := `SELECT p.id, ISNULL(p.bazresh_user_id,0),
		COALESCE(NULLIF(LTRIM(RTRIM(u.full_name)),''), NULLIF(LTRIM(RTRIM(u.username)),''), NULLIF(LTRIM(RTRIM(p.bazresh_konande)),''), ''),
		ISNULL(p.tarikh,''), ISNULL(p.kod_dastgah,''),
		COALESCE(NULLIF(LTRIM(RTRIM(dev.name)),''), NULLIF(LTRIM(RTRIM(p.nam_dastgah)),''), ''),
		p.modat_daghighe, ISNULL(p.noe_bazdid,''), ISNULL(p.saat_shoro,''), ISNULL(p.saat_payan,'')
		FROM dbo.bazdid_pishgirane p
		LEFT JOIN dbo.users u ON u.id=p.bazresh_user_id
		LEFT JOIN dbo.dastgahjadid dev ON dev.cod=p.kod_dastgah
		WHERE p.modat_daghighe IS NOT NULL AND p.modat_daghighe > 0`
	inspectionArgs := []any{}
	if strings.TrimSpace(from) != "" {
		inspectionArgs = append(inspectionArgs, strings.TrimSpace(from))
		inspectionQuery += fmt.Sprintf(" AND p.tarikh >= @p%d", len(inspectionArgs))
	}
	if strings.TrimSpace(to) != "" {
		inspectionArgs = append(inspectionArgs, strings.TrimSpace(to))
		inspectionQuery += fmt.Sprintf(" AND p.tarikh <= @p%d", len(inspectionArgs))
	}
	if selectedUserID > 0 {
		inspectionArgs = append(inspectionArgs, selectedUserID)
		inspectionQuery += fmt.Sprintf(" AND p.bazresh_user_id = @p%d", len(inspectionArgs))
	}
	inspectionQuery += " ORDER BY p.tarikh DESC, p.id DESC"
	inspectionRows, err := d.QueryContext(ctx, inspectionQuery, inspectionArgs...)
	if err != nil {
		return nil, nil, 0, err
	}
	for inspectionRows.Next() {
		var id, inspectorID int64
		var inspectorName, date, device, deviceName, inspectionType, startText, endText string
		var duration sql.NullInt64
		if err := inspectionRows.Scan(&id, &inspectorID, &inspectorName, &date, &device, &deviceName, &duration, &inspectionType, &startText, &endText); err != nil {
			inspectionRows.Close()
			return nil, nil, 0, err
		}
		person, ok := byUser[inspectorID]
		if !ok && inspectorID == 0 {
			matches := byName[normalizeReportSearch(inspectorName)]
			if len(matches) == 1 {
				person, ok = matches[0], true
			}
		}
		if !ok || !matchesSelected(person) || !duration.Valid || duration.Int64 <= 0 {
			continue
		}
		minutes := duration.Int64
		workDone := "بازدید " + strings.TrimSpace(inspectionType)
		if startText != "" || endText != "" {
			workDone += " (" + strings.TrimSpace(startText) + " تا " + strings.TrimSpace(endText) + ")"
		}
		out = append(out, EmployeeHoursRow{
			UserID: person.UserID, PersonnelCode: person.PersonnelCode, EmployeeName: person.FullName,
			RequestNumber: fmt.Sprintf("بازدید #%d", id), Date: date,
			Hours:      fmt.Sprintf("%02d:%02d", minutes/60, minutes%60),
			DeviceCode: device, DeviceName: deviceName, WorkDone: workDone,
			Source: "بازدید دوره‌ای", DetailURL: fmt.Sprintf("/inspections/preventive/%d", id),
		})
		totalHours += float64(minutes) / 60
	}
	if err := inspectionRows.Err(); err != nil {
		inspectionRows.Close()
		return nil, nil, 0, err
	}
	inspectionRows.Close()
	// Registered missions count as daily work and appear as separate detail rows.
	// This does not change presence time, which already includes mission intervals.
	var missionTableExists int
	if err := d.QueryRowContext(ctx, "SELECT CASE WHEN OBJECT_ID('dbo.employee_missions','U') IS NULL THEN 0 ELSE 1 END").Scan(&missionTableExists); err != nil {
		return nil, nil, 0, err
	}
	if missionTableExists == 1 {
		missionQuery := "SELECT user_id,CONVERT(varchar(10),work_date,23),start_time,end_time FROM dbo.employee_missions WHERE 1=1"
		missionArgs := []any{}
		if selectedUserID > 0 {
			missionArgs = append(missionArgs, selectedUserID)
			missionQuery += fmt.Sprintf(" AND user_id=@p%d", len(missionArgs))
		}
		missionQuery += " ORDER BY work_date DESC,start_time"
		missionRows, err := d.QueryContext(ctx, missionQuery, missionArgs...)
		if err != nil {
			return nil, nil, 0, err
		}
		for missionRows.Next() {
			var userID int64
			var gregorian, startText, endText string
			if err := missionRows.Scan(&userID, &gregorian, &startText, &endText); err != nil {
				missionRows.Close()
				return nil, nil, 0, err
			}
			person, ok := byUser[userID]
			if !ok || !matchesSelected(person) {
				continue
			}
			parsedDate, err := time.Parse("2006-01-02", gregorian)
			if err != nil {
				continue
			}
			y, m, day := jalali.GregorianToJalali(parsedDate.Year(), int(parsedDate.Month()), parsedDate.Day())
			date := jalali.Format(y, m, day)
			dateKey := normalizeReportDate(date)
			if (strings.TrimSpace(from) != "" && dateKey < normalizeReportDate(from)) || (strings.TrimSpace(to) != "" && dateKey > normalizeReportDate(to)) {
				continue
			}
			start, errStart := time.Parse("15:04", strings.TrimSpace(startText))
			end, errEnd := time.Parse("15:04", strings.TrimSpace(endText))
			if errStart != nil || errEnd != nil {
				continue
			}
			minutes := int64((end.Hour()-start.Hour())*60 + end.Minute() - start.Minute())
			if minutes <= 0 {
				continue
			}
			out = append(out, EmployeeHoursRow{
				UserID: person.UserID, PersonnelCode: person.PersonnelCode, EmployeeName: person.FullName,
				RequestNumber: "مأموریت", Date: date,
				Hours:    fmt.Sprintf("%02d:%02d", minutes/60, minutes%60),
				WorkDone: fmt.Sprintf("مأموریت از ساعت %s تا %s", startText, endText),
				Source:   "مأموریت",
			})
			totalHours += float64(minutes) / 60
		}
		if err := missionRows.Err(); err != nil {
			missionRows.Close()
			return nil, nil, 0, err
		}
		missionRows.Close()
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		if out[i].EmployeeName != out[j].EmployeeName {
			return out[i].EmployeeName < out[j].EmployeeName
		}
		return out[i].RequestNumber < out[j].RequestNumber
	})
	totalHours = math.Round(totalHours*100) / 100
	return people, out, totalHours, nil
}

// compactQuantity removes insignificant trailing decimal zeros without changing integer values.
func compactQuantity(value string) string {
	value = strings.TrimSpace(value)
	if !strings.Contains(value, ".") {
		return value
	}
	value = strings.TrimRight(value, "0")
	return strings.TrimRight(value, ".")
}

const consumablesRowsQuery = `
SELECT CAST(ROW_NUMBER() OVER (ORDER BY sort_date DESC, source_order DESC, sort_id DESC) AS NVARCHAR(20)) AS id,
       code, name, qty, unit, device_code, request_date, request_number, device_name
FROM (
    SELECT CAST(mv.code AS NVARCHAR(255)) AS code,
           CAST(mv.name AS NVARCHAR(MAX)) AS name,
           CAST(mv.qty AS NVARCHAR(50)) AS qty,
           CAST(mv.vahed AS NVARCHAR(100)) AS unit,
           CAST(mv.kod_dastgah AS NVARCHAR(255)) AS device_code,
           CAST(mv.tarikh AS NVARCHAR(20)) AS request_date,
           CAST(d.shomare_darkhast AS NVARCHAR(100)) AS request_number,
           CAST(d.namdastgah AS NVARCHAR(MAX)) AS device_name,
           CAST(mv.tarikh AS NVARCHAR(20)) AS sort_date,
           0 AS source_order,
           TRY_CONVERT(BIGINT, mv.id) AS sort_id
    FROM dbo.mvademasrafi mv
    LEFT JOIN dbo.data d ON d.id = mv.shomare_darkhast
    UNION ALL
    SELECT CAST(i.item_code AS NVARCHAR(255)),
           CAST(i.item_name AS NVARCHAR(MAX)),
           CONVERT(NVARCHAR(50), CAST(i.issued_qty AS DECIMAL(18,3))),
           CAST(ISNULL(i.unit, N'') AS NVARCHAR(100)),
           CAST(i.device_code AS NVARCHAR(255)),
           CAST(r.request_date AS NVARCHAR(20)),
           CONCAT(N'انبار-', CAST(r.id AS NVARCHAR(30))),
           CAST(i.device_name AS NVARCHAR(MAX)),
           CAST(r.request_date AS NVARCHAR(20)),
           1,
           i.id
    FROM dbo.warehouse_request_items i
    INNER JOIN dbo.warehouse_requests r ON r.id = i.request_id
    WHERE i.deleted_at IS NULL
      AND i.availability_status = N'available'
      AND COALESCE(i.issued_qty, 0) > 0
) AS consumables
ORDER BY sort_date DESC, source_order DESC, sort_id DESC
`

func (h RequestHandler) Consumables(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
		return
	}
	if !allowed(s, "repair.materials", "repair.request_search") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
		return
	}
	if err := ensureWarehouseRequestSchema(d); err != nil {
		http.Error(w, "آماده‌سازی سوابق درخواست انبار ناموفق بود.", 500)
		return
	}
	a := r.URL.Query()
	rows, err := d.QueryContext(r.Context(), consumablesRowsQuery)
	if err != nil {
		http.Error(w, "خواندن اطلاعات اقلام مصرفی ناموفق بود.", 500)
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
		x.Qty = compactQuantity(x.Qty)
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خواندن سوابق مواد مصرفی کامل نشد.", 500)
		return
	}
	web.Render(w, "consumables.html", map[string]any{"Rows": out, "Device": a.Get("device"), "DeviceName": a.Get("device_name"), "Goods": a.Get("goods")})
}

func (h RequestHandler) ConsumablesExport(w http.ResponseWriter, r *http.Request) {
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
		return
	}
	if !allowed(s, "repair.materials", "repair.request_search") {
		http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
		return
	}
	if err := ensureWarehouseRequestSchema(d); err != nil {
		http.Error(w, "آماده‌سازی سوابق درخواست انبار ناموفق بود.", 500)
		return
	}
	a := r.URL.Query()
	rows, err := d.QueryContext(r.Context(), consumablesRowsQuery)
	if err != nil {
		http.Error(w, "خواندن اطلاعات اقلام مصرفی برای اکسل ناموفق بود.", 500)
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
		q = compactQuantity(q)
		data = append(data, []string{id, c, n, q, u, rn, dc, dn, dt})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خواندن سوابق مواد مصرفی برای اکسل کامل نشد.", 500)
		return
	}
	x, err := buildPassportXLSX([]string{"ردیف", "کد کالا", "نام کالا", "تعداد", "واحد", "شماره درخواست", "کد دستگاه", "نام دستگاه", "تاریخ"}, data)
	if err != nil {
		http.Error(w, "ساخت فایل اکسل ناموفق بود.", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=consumables.xlsx")
	_, _ = w.Write(x)
}
