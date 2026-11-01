package repair

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type AttendanceOvertimeHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type attendanceOvertimeRow struct {
	UserID          int64
	Employee        string
	Date            string
	DayLabel        string
	Entry           string
	Exit            string
	PresenceMinutes int
	RegularMinutes  int
	OvertimeMinutes int
	FridayMinutes   int
	HolidayMinutes  int
	Notes           string
	PresenceText    string
	RegularText     string
	OvertimeText    string
	FridayText      string
	HolidayText     string
}

type attendanceOvertimeGroup struct {
	Summary attendanceOvertimeSummary
	Rows    []attendanceOvertimeRow
}

type attendanceOvertimeSummary struct {
	UserID          int64
	Employee        string
	Days            int
	PresenceMinutes int
	RegularMinutes  int
	OvertimeMinutes int
	FridayMinutes   int
	HolidayMinutes  int
	PresenceText    string
	RegularText     string
	OvertimeText    string
	FridayText      string
	HolidayText     string
}

func formatAttendanceMinutes(minutes int) string {
	if minutes < 0 {
		minutes = 0
	}
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

func attendanceMinutes(start, end string, breakMinutes int) int {
	s, e := clockMinutes(start), clockMinutes(end)
	if start == "" || end == "" {
		return 0
	}
	if e < s {
		e += 1440
	}
	minutes := e - s - breakMinutes
	if minutes < 0 {
		return 0
	}
	return minutes
}

func classifyAttendanceMinutes(minutes int, dayType, weeklyKind string, required int, holiday bool) (regular, overtime, friday, holidayMinutes int) {
	if minutes <= 0 {
		return
	}
	switch {
	case dayType == "holiday" || holiday:
		return 0, 0, 0, minutes
	case dayType == "friday" || weeklyKind == "friday":
		return 0, 0, minutes, 0
	case weeklyKind == "overtime" || weeklyKind == "off":
		return 0, minutes, 0, 0
	default:
		if required < 0 {
			required = 0
		}
		regular = minutes
		if regular > required {
			regular = required
		}
		overtime = minutes - regular
		return
	}
}

func (h AttendanceOvertimeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	allowed := s.Role == "admin"
	for _, p := range s.Permissions {
		if p == "attendance.register" || p == "repair.work_hours_report" {
			allowed = true
		}
	}
	if !allowed {
		http.Error(w, "شما مجوز دسترسی به گزارش کارکرد را ندارید.", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", http.StatusInternalServerError)
		return
	}
	from, to := strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to"))
	nameFilter := strings.TrimSpace(r.URL.Query().Get("name"))
	fromDate, toDate := "", ""
	if from != "" {
		d, ok := jalali.ParseJalaliDate(from)
		if !ok {
			http.Error(w, "تاریخ شروع شمسی نامعتبر است.", 400)
			return
		}
		fromDate = d.Format("2006-01-02")
	}
	if to != "" {
		d, ok := jalali.ParseJalaliDate(to)
		if !ok {
			http.Error(w, "تاریخ پایان شمسی نامعتبر است.", 400)
			return
		}
		toDate = d.Format("2006-01-02")
	}
	if fromDate != "" && toDate != "" && fromDate > toDate {
		http.Error(w, "تاریخ شروع نباید بعد از تاریخ پایان باشد.", 400)
		return
	}

	var days []workDayRule
	var daysRaw, holidaysRaw string
	if err := db.QueryRowContext(r.Context(), "SELECT setting_value FROM dbo.work_rule_settings WHERE setting_key='weekly_days'").Scan(&daysRaw); err == nil {
		_ = json.Unmarshal([]byte(daysRaw), &days)
	}
	if len(days) == 0 {
		days = defaultWorkDays()
	}
	_ = db.QueryRowContext(r.Context(), "SELECT setting_value FROM dbo.work_rule_settings WHERE setting_key='holidays'").Scan(&holidaysRaw)
	rules := map[int]workDayRule{}
	for _, d := range days {
		rules[d.Day] = d
	}
	holidayDates := map[string]bool{}
	for _, raw := range strings.FieldsFunc(holidaysRaw, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ';' || r == ' ' || r == '\t' }) {
		if parsed, ok := jalali.ParseJalaliDate(raw); ok {
			holidayDates[parsed.Format("2006-01-02")] = true
		}
	}
	query := "SELECT a.user_id, ISNULL(u.full_name,''), CONVERT(varchar(10),a.work_date,23), ISNULL(a.entry_time,''), ISNULL(a.exit_time,''), ISNULL(a.day_type,'normal'), ISNULL(a.break_minutes,0), ISNULL(a.notes,'') FROM dbo.employee_attendance a INNER JOIN dbo.users u ON u.id=a.user_id WHERE 1=1"
	args := []any{}
	if s.Role != "admin" {
		args = append(args, s.UserID)
		query += fmt.Sprintf(" AND a.user_id=@p%d", len(args))
	}
	if fromDate != "" {
		args = append(args, fromDate)
		query += fmt.Sprintf(" AND a.work_date>=CONVERT(date,@p%d)", len(args))
	}
	if toDate != "" {
		args = append(args, toDate)
		query += fmt.Sprintf(" AND a.work_date<=CONVERT(date,@p%d)", len(args))
	}
	if nameFilter != "" {
		args = append(args, "%"+nameFilter+"%")
		query += fmt.Sprintf(" AND u.full_name LIKE @p%d", len(args))
	}
	query += " ORDER BY a.work_date DESC, u.full_name"
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "خواندن گزارش حضور و اضافه‌کاری ناموفق بود.", 500)
		return
	}
	defer rows.Close()
	var out []attendanceOvertimeRow
	summaryByUser := map[int64]*attendanceOvertimeSummary{}
	for rows.Next() {
		var uid int64
		var name, gregorian, entry, exit, dayType, notes string
		var breakMinutes int
		if err := rows.Scan(&uid, &name, &gregorian, &entry, &exit, &dayType, &breakMinutes, &notes); err != nil {
			http.Error(w, "خواندن گزارش حضور و اضافه‌کاری ناموفق بود.", 500)
			return
		}
		name, entry, exit, dayType, notes = strings.TrimSpace(name), strings.TrimSpace(entry), strings.TrimSpace(exit), strings.TrimSpace(dayType), strings.TrimSpace(notes)
		parsed, err := time.Parse("2006-01-02", gregorian)
		if err != nil {
			continue
		}
		y, m, d := jalali.GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
		jdate := jalali.Format(y, m, d)
		minutes := attendanceMinutes(entry, exit, breakMinutes)
		// Deduct only leave time overlapping the recorded attendance interval.
		var leaveRowsErr error
		leaveRows, qerr := db.QueryContext(r.Context(), "SELECT start_time,end_time FROM dbo.employee_leaves WHERE user_id=@p1 AND work_date=CONVERT(date,@p2)", uid, gregorian)
		if qerr != nil {
			http.Error(w, "خواندن مرخصی‌ها ناموفق بود.", 500)
			return
		}
		for leaveRows.Next() {
			var ls, le string
			if err := leaveRows.Scan(&ls, &le); err != nil {
				leaveRows.Close()
				http.Error(w, "خواندن مرخصی‌ها ناموفق بود.", 500)
				return
			}
			if entry != "" && exit != "" {
				ls, le = strings.TrimSpace(ls), strings.TrimSpace(le)
				ss, ee, es, xe := clockMinutes(ls), clockMinutes(le), clockMinutes(entry), clockMinutes(exit)
				if xe < es {
					xe += 1440
				}
				if ee > ss && ss < xe && es < ee {
					if ss < es {
						ss = es
					}
					if ee > xe {
						ee = xe
					}
					if ee > ss {
						minutes -= ee - ss
					}
				}
			}
		}
		leaveRowsErr = leaveRows.Err()
		leaveRows.Close()
		if leaveRowsErr != nil {
			http.Error(w, "خواندن مرخصی‌ها ناموفق بود.", 500)
			return
		}
		if minutes < 0 {
			minutes = 0
		}
		rule := rules[int(parsed.Weekday())]
		regular, overtime, friday, holidayMins := classifyAttendanceMinutes(minutes, dayType, rule.Kind, rule.RequiredMinutes, holidayDates[gregorian])
		label := "عادی"
		if holidayMins > 0 {
			label = "تعطیل‌کاری"
		} else if friday > 0 {
			label = "جمعه‌کاری"
		} else if overtime > 0 && regular == 0 {
			label = "اضافه‌کاری کامل"
		} else if overtime > 0 {
			label = "عادی + اضافه‌کاری"
		}
		out = append(out, attendanceOvertimeRow{UserID: uid, Employee: name, Date: jdate, DayLabel: label, Entry: entry, Exit: exit, PresenceMinutes: minutes, RegularMinutes: regular, OvertimeMinutes: overtime, FridayMinutes: friday, HolidayMinutes: holidayMins, Notes: notes, PresenceText: formatAttendanceMinutes(minutes), RegularText: formatAttendanceMinutes(regular), OvertimeText: formatAttendanceMinutes(overtime), FridayText: formatAttendanceMinutes(friday), HolidayText: formatAttendanceMinutes(holidayMins)})
		sm := summaryByUser[uid]
		if sm == nil {
			sm = &attendanceOvertimeSummary{UserID: uid, Employee: name}
			summaryByUser[uid] = sm
		}
		if entry != "" && exit != "" {
			sm.Days++
		}
		sm.PresenceMinutes += minutes
		sm.RegularMinutes += regular
		sm.OvertimeMinutes += overtime
		sm.FridayMinutes += friday
		sm.HolidayMinutes += holidayMins
		sm.PresenceText = formatAttendanceMinutes(sm.PresenceMinutes)
		sm.RegularText = formatAttendanceMinutes(sm.RegularMinutes)
		sm.OvertimeText = formatAttendanceMinutes(sm.OvertimeMinutes)
		sm.FridayText = formatAttendanceMinutes(sm.FridayMinutes)
		sm.HolidayText = formatAttendanceMinutes(sm.HolidayMinutes)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خواندن گزارش حضور و اضافه‌کاری ناموفق بود.", 500)
		return
	}
	summaries := make([]attendanceOvertimeSummary, 0, len(summaryByUser))
	for _, v := range summaryByUser {
		summaries = append(summaries, *v)
	}
	sort.Slice(summaries, func(i, j int) bool { return summaries[i].Employee < summaries[j].Employee })

	// Group daily rows by employee for the on-screen report.
	rowsByUser := make(map[int64][]attendanceOvertimeRow, len(summaries))
	for _, row := range out {
		rowsByUser[row.UserID] = append(rowsByUser[row.UserID], row)
	}
	groups := make([]attendanceOvertimeGroup, 0, len(summaries))
	for _, sm := range summaries {
		groups = append(groups, attendanceOvertimeGroup{Summary: sm, Rows: rowsByUser[sm.UserID]})
	}
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/export") {
		data := make([][]string, 0, len(out))
		for _, row := range out {
			data = append(data, []string{row.Employee, row.Date, row.Entry, row.Exit, row.DayLabel, formatAttendanceMinutes(row.PresenceMinutes), formatAttendanceMinutes(row.RegularMinutes), formatAttendanceMinutes(row.OvertimeMinutes), formatAttendanceMinutes(row.FridayMinutes), formatAttendanceMinutes(row.HolidayMinutes), row.Notes})
		}
		xlsx, err := buildPassportXLSX([]string{"پرسنل", "تاریخ", "ورود", "خروج", "نوع روز", "حضور خالص", "کارکرد عادی", "اضافه‌کاری", "جمعه‌کاری", "تعطیل‌کاری", "توضیحات"}, data)
		if err != nil {
			http.Error(w, "ساخت فایل اکسل ناموفق بود.", 500)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", "attachment; filename=attendance_overtime.xlsx")
		_, _ = w.Write(xlsx)
		return
	}
	web.Render(w, "attendance_overtime.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Rows": out, "Groups": groups, "Summaries": summaries, "From": from, "To": to, "Name": nameFilter})
}
