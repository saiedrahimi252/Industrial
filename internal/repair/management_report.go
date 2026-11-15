package repair

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type ManagementReportHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type managementReportRow struct {
	ID                                                                      int64
	Number, Date, Device, Name, Requester, Status, Operational, Description string
	Downtime                                                                float64
	Unexpected, Preventive, Overhaul, Repeated, Other                       int
}
type managementMonth struct {
	Label, Key                            string
	Total, Pending, InProgress, Completed int
	Repeated                              int
	Downtime                              float64
	Width                                 int
}
type managementChartItem struct {
	Key, Label   string
	Count, Width int
}

type managementDevice struct {
	Code, Name                                      string
	Total, Pending, InProgress, Completed, Repeated int
	Downtime                                        float64
}

func (h ManagementReportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if !legacyAllowed(&s, "repair.reports") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	deviceNames := []string{}
	nameRows, nameErr := db.QueryContext(r.Context(), "SELECT DISTINCT CONVERT(nvarchar(255),namdastgah) FROM dbo.data WHERE ISNULL(CONVERT(nvarchar(255),namdastgah),'')<>'' ORDER BY CONVERT(nvarchar(255),namdastgah)")
	if nameErr == nil {
		for nameRows.Next() {
			var name sql.NullString
			if nameRows.Scan(&name) == nil && name.Valid {
				deviceNames = append(deviceNames, name.String)
			}
		}
		nameRows.Close()
	}
	q := r.URL.Query()
	from, to := strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to"))
	device, deviceName := strings.TrimSpace(q.Get("device")), strings.TrimSpace(q.Get("device_name"))
	status, operational, workType := strings.TrimSpace(q.Get("status")), strings.TrimSpace(q.Get("operational_status")), strings.TrimSpace(q.Get("work_type"))
	monthFilter := strings.TrimSpace(q.Get("month"))
	where := []string{"1=1"}
	args := []any{}
	add := func(expr string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(expr, len(args)))
	}
	if from != "" {
		add("tarikhdarkhast>=@p%d", from)
	}
	if to != "" {
		add("tarikhdarkhast<=@p%d", to)
	}
	if len(monthFilter) == 7 && monthFilter[4] == '/' {
		add("tarikhdarkhast LIKE @p%d", monthFilter+"%")
	}
	if device != "" {
		add("codedastgah LIKE @p%d", "%"+device+"%")
	}
	if deviceName != "" {
		add("namdastgah LIKE @p%d", "%"+deviceName+"%")
	}
	if status != "" && (status == "pending" || status == "in_progress" || status == "completed") {
		if status == "pending" {
			where = append(where, "(status IS NULL OR status='' OR status='pending')")
		} else {
			add("status=@p%d", status)
		}
	}
	if operational != "" && (operational == "stopped" || operational == "will_stop" || operational == "running") {
		add("device_operational_status=@p%d", operational)
	}
	workCols := map[string]string{"etefaghi": "etefaghi", "pishgirane": "pishgirane", "asasy": "asasy", "tekrary": "tekrary", "sayer": "sayer"}
	if col, ok := workCols[workType]; ok {
		where = append(where, "ISNULL("+col+",0)=1")
	}
	query := "SELECT id,ISNULL(CONVERT(nvarchar(40),shomare_darkhast),''),ISNULL(tarikhdarkhast,''),ISNULL(codedastgah,''),ISNULL(namdastgah,''),ISNULL(darkhastkonande,''),ISNULL(status,'pending'),ISNULL(device_operational_status,''),ISNULL(sharhenaghs,''),ISNULL(CONVERT(nvarchar(100),timetavaghofdastgah),''),ISNULL(etefaghi,0),ISNULL(pishgirane,0),ISNULL(asasy,0),ISNULL(tekrary,0),ISNULL(sayer,0) FROM dbo.data WHERE " + strings.Join(where, " AND ") + " ORDER BY id DESC"
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "خطا در خواندن داده‌های گزارش مدیریتی", 500)
		return
	}
	all := []managementReportRow{}
	for rows.Next() {
		var x managementReportRow
		var number, date, code, name, requester, st, op, desc, raw sql.NullString
		if err := rows.Scan(&x.ID, &number, &date, &code, &name, &requester, &st, &op, &desc, &raw, &x.Unexpected, &x.Preventive, &x.Overhaul, &x.Repeated, &x.Other); err != nil {
			rows.Close()
			http.Error(w, "خطا در خواندن ردیف گزارش", 500)
			return
		}
		x.Number, x.Date, x.Device, x.Name, x.Requester, x.Status, x.Operational, x.Description = number.String, date.String, code.String, name.String, requester.String, st.String, op.String, desc.String
		x.Downtime = parseLegacyHours(raw.String)
		if x.Unexpected != 1 && x.Repeated != 1 {
			x.Downtime = 0
		}
		all = append(all, x)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "خطا در خواندن گزارش", 500)
		return
	}
	rows.Close()

	total, pending, inProgress, completed, stopped, willStop, running := 0, 0, 0, 0, 0, 0, 0
	downtime, completedDowntime := 0.0, 0.0
	completedDowntimeCount := 0
	devices := map[string]*managementDevice{}
	monthlyMap := map[string]*managementMonth{}
	for _, x := range all {
		total++
		switch x.Status {
		case "in_progress":
			inProgress++
		case "completed":
			completed++
			if x.Downtime > 0 {
				completedDowntime += x.Downtime
				completedDowntimeCount++
			}
		default:
			pending++
		}
		switch x.Operational {
		case "stopped":
			stopped++
		case "will_stop":
			willStop++
		case "running":
			running++
		}
		downtime += x.Downtime
		d := devices[x.Device]
		if d == nil {
			d = &managementDevice{Code: x.Device, Name: x.Name}
			devices[x.Device] = d
		}
		d.Total++
		d.Downtime += x.Downtime
		switch x.Status {
		case "in_progress":
			d.InProgress++
		case "completed":
			d.Completed++
		default:
			d.Pending++
		}
		if x.Repeated == 1 {
			d.Repeated++
		}
		parts := strings.Split(strings.ReplaceAll(x.Date, "-", "/"), "/")
		if len(parts) >= 2 && len(parts[0]) == 4 {
			key := parts[0] + "/" + parts[1]
			m := monthlyMap[key]
			if m == nil {
				monthNo, _ := strconv.Atoi(parts[1])
				label := key
				if monthNo >= 1 && monthNo <= 12 {
					label = jalali.MonthNamesFA[monthNo-1] + " " + parts[0]
				}
				m = &managementMonth{Key: key, Label: label}
				monthlyMap[key] = m
			}
			m.Total++
			m.Downtime += x.Downtime
			if x.Repeated == 1 {
				m.Repeated++
			}
			switch x.Status {
			case "in_progress":
				m.InProgress++
			case "completed":
				m.Completed++
			default:
				m.Pending++
			}
		}
	}
	deviceRows := make([]managementDevice, 0, len(devices))
	for _, d := range devices {
		deviceRows = append(deviceRows, *d)
	}
	for i := 0; i < len(deviceRows); i++ {
		for j := i + 1; j < len(deviceRows); j++ {
			if deviceRows[j].Total > deviceRows[i].Total {
				deviceRows[i], deviceRows[j] = deviceRows[j], deviceRows[i]
			}
		}
	}
	allDeviceRows := append([]managementDevice(nil), deviceRows...)
	if len(deviceRows) > 20 {
		deviceRows = deviceRows[:20]
	}
	repeatedDevices := make([]managementDevice, 0)
	downtimeDevices := make([]managementDevice, 0)
	for _, d := range allDeviceRows {
		if d.Repeated > 0 {
			repeatedDevices = append(repeatedDevices, d)
		}
		if d.Downtime > 0 {
			downtimeDevices = append(downtimeDevices, d)
		}
	}
	for i := 0; i < len(repeatedDevices); i++ {
		for j := i + 1; j < len(repeatedDevices); j++ {
			if repeatedDevices[j].Repeated > repeatedDevices[i].Repeated {
				repeatedDevices[i], repeatedDevices[j] = repeatedDevices[j], repeatedDevices[i]
			}
		}
	}
	for i := 0; i < len(downtimeDevices); i++ {
		for j := i + 1; j < len(downtimeDevices); j++ {
			if downtimeDevices[j].Downtime > downtimeDevices[i].Downtime {
				downtimeDevices[i], downtimeDevices[j] = downtimeDevices[j], downtimeDevices[i]
			}
		}
	}
	if len(repeatedDevices) > 10 {
		repeatedDevices = repeatedDevices[:10]
	}
	if len(downtimeDevices) > 10 {
		downtimeDevices = downtimeDevices[:10]
	}
	monthly := make([]managementMonth, 0, len(monthlyMap))
	for _, m := range monthlyMap {
		monthly = append(monthly, *m)
	}
	for i := 0; i < len(monthly); i++ {
		for j := i + 1; j < len(monthly); j++ {
			if monthly[j].Key < monthly[i].Key {
				monthly[i], monthly[j] = monthly[j], monthly[i]
			}
		}
	}
	maxMonth := 1
	for _, m := range monthly {
		if m.Total > maxMonth {
			maxMonth = m.Total
		}
	}
	for i := range monthly {
		monthly[i].Width = monthly[i].Total * 100 / maxMonth
	}
	statusLabels := map[string]string{"pending": "در انتظار بررسی", "in_progress": "در حال بررسی", "completed": "تکمیل شده"}
	operationalLabels := map[string]string{"stopped": "متوقف شده", "will_stop": "متوقف خواهد شد", "running": "در حال کار"}
	workLabels := map[string]string{"etefaghi": "تعمیرات اتفاقی", "pishgirane": "پیشگیرانه", "asasy": "تعمیرات اساسی", "tekrary": "خرابی تکراری", "sayer": "سایر"}
	statusChart := []managementChartItem{
		{Key: "status=pending", Label: statusLabels["pending"], Count: pending},
		{Key: "status=in_progress", Label: statusLabels["in_progress"], Count: inProgress},
		{Key: "status=completed", Label: statusLabels["completed"], Count: completed},
	}
	operationalChart := []managementChartItem{
		{Key: "operational_status=stopped", Label: operationalLabels["stopped"], Count: stopped},
		{Key: "operational_status=will_stop", Label: operationalLabels["will_stop"], Count: willStop},
		{Key: "operational_status=running", Label: operationalLabels["running"], Count: running},
	}
	maxStatus, maxOperational, maxDevice := 1, 1, 1
	for _, x := range statusChart {
		if x.Count > maxStatus {
			maxStatus = x.Count
		}
	}
	for _, x := range operationalChart {
		if x.Count > maxOperational {
			maxOperational = x.Count
		}
	}
	for _, x := range deviceRows {
		if x.Total > maxDevice {
			maxDevice = x.Total
		}
	}
	for i := range statusChart {
		statusChart[i].Width = statusChart[i].Count * 100 / maxStatus
	}
	for i := range operationalChart {
		operationalChart[i].Width = operationalChart[i].Count * 100 / maxOperational
	}
	deviceChart := make([]managementChartItem, 0, 10)
	for _, x := range deviceRows {
		if len(deviceChart) == 10 {
			break
		}
		deviceChart = append(deviceChart, managementChartItem{Key: "device=" + x.Code, Label: x.Code + " · " + x.Name, Count: x.Total, Width: x.Total * 100 / maxDevice})
	}
	if strings.HasSuffix(r.URL.Path, "/monthly/export") {
		headers := []string{"ماه", "کل درخواست", "در انتظار بررسی", "در حال بررسی", "تکمیل شده", "خرابی تکراری", "مجموع توقف (ساعت)"}
		data := make([][]string, 0, len(monthly))
		for _, m := range monthly {
			data = append(data, []string{m.Key, strconv.Itoa(m.Total), strconv.Itoa(m.Pending), strconv.Itoa(m.InProgress), strconv.Itoa(m.Completed), strconv.Itoa(m.Repeated), fmt.Sprintf("%.2f", m.Downtime)})
		}
		file, e := buildPassportXLSX(headers, data)
		if e != nil {
			http.Error(w, "ساخت فایل اکسل ناموفق بود", 500)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", "attachment; filename=management_monthly_report.xlsx")
		_, _ = w.Write(file)
		return
	}
	if r.URL.Path == "/reports/management/export" {
		headers := []string{"کد دستگاه", "نام دستگاه", "کل درخواست", "در انتظار بررسی", "در حال بررسی", "تکمیل شده", "خرابی تکراری", "مجموع توقف (ساعت)"}
		data := make([][]string, 0, len(allDeviceRows))
		for _, d := range allDeviceRows {
			data = append(data, []string{d.Code, d.Name, strconv.Itoa(d.Total), strconv.Itoa(d.Pending), strconv.Itoa(d.InProgress), strconv.Itoa(d.Completed), strconv.Itoa(d.Repeated), fmt.Sprintf("%.2f", d.Downtime)})
		}
		file, e := buildPassportXLSX(headers, data)
		if e != nil {
			http.Error(w, "ساخت فایل اکسل ناموفق بود", 500)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", "attachment; filename=management_repair_report.xlsx")
		_, _ = w.Write(file)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/requests/export") {
		headers := []string{"شماره درخواست", "تاریخ", "کد دستگاه", "نام دستگاه", "درخواست‌کننده", "وضعیت درخواست", "وضعیت دستگاه", "شرح نقص", "توقف (ساعت)"}
		data := make([][]string, 0, len(all))
		for _, x := range all {
			data = append(data, []string{x.Number, x.Date, x.Device, x.Name, x.Requester, statusLabels[x.Status], operationalLabels[x.Operational], x.Description, fmt.Sprintf("%.2f", x.Downtime)})
		}
		file, e := buildPassportXLSX(headers, data)
		if e != nil {
			http.Error(w, "ساخت فایل اکسل ناموفق بود", 500)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", "attachment; filename=management_repair_report.xlsx")
		_, _ = w.Write(file)
		return
	}
	monthURL := func(key string) string {
		p := url.Values{}
		for k, v := range q {
			if k != "month" && k != "view" {
				p.Set(k, v[0])
			}
		}
		p.Set("month", key)
		p.Set("view", "requests")
		return "/reports/management?" + p.Encode()
	}
	filterURL := func(extra string) string {
		p := url.Values{}
		for k, v := range q {
			if k != "view" {
				p.Set(k, v[0])
			}
		}
		if extra != "" {
			a, b, _ := strings.Cut(extra, "=")
			p.Set(a, b)
		}
		p.Set("view", "requests")
		return "/reports/management?" + p.Encode()
	}
	repeatedDeviceURL := func(code string) string {
		p := url.Values{}
		for k, v := range q {
			if k != "view" && k != "device" && k != "work_type" {
				p.Set(k, v[0])
			}
		}
		p.Set("device", code)
		p.Set("work_type", "tekrary")
		p.Set("view", "requests")
		return "/reports/management?" + p.Encode()
	}
	web.Render(w, "management_report.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken, "DeviceNames": deviceNames,
		"From": from, "To": to, "Device": device, "DeviceName": deviceName, "Status": status, "Operational": operational, "WorkType": workType,
		"Total": total, "Pending": pending, "InProgress": inProgress, "Completed": completed, "Stopped": stopped, "WillStop": willStop, "Running": running,
		"Downtime": roundKPI(downtime, 2), "AvgDowntime": func() float64 {
			if completedDowntimeCount > 0 {
				return roundKPI(completedDowntime/float64(completedDowntimeCount), 2)
			}
			return 0
		}(),
		"Rows": all, "ShowRows": q.Get("view") == "requests", "ReportReturnURL": "/reports/management?" + q.Encode(), "DeviceRows": deviceRows, "AllDeviceRows": allDeviceRows, "RepeatedDevices": repeatedDevices, "DowntimeDevices": downtimeDevices, "Monthly": monthly, "Month": monthFilter, "StatusChart": statusChart, "OperationalChart": operationalChart, "DeviceChart": deviceChart, "StatusLabels": statusLabels, "OperationalLabels": operationalLabels, "WorkLabels": workLabels, "FilterURL": filterURL, "RepeatedDeviceURL": repeatedDeviceURL, "MonthlyExportURL": "/reports/management/monthly/export?" + q.Encode(), "RequestExportURL": "/reports/management/requests/export?" + q.Encode(), "MonthURL": monthURL,
	})
}
