package repair

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/jalali"
)

func (h LegacyPageHandler) ExportMTBF(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if !legacyAllowed(s, "repair.reports") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))
	if (from != "" && !validLegacyJalaliDate(from)) || (to != "" && !validLegacyJalaliDate(to)) {
		http.Error(w, "بازه تاریخ نامعتبر است؛ تاریخ شروع و پایان را بررسی کنید", http.StatusBadRequest)
		return
	}

	today := strings.Split(jalali.TodayString(), "/")
	currentYear, currentMonth := 0, 1
	if len(today) > 0 {
		currentYear, _ = strconv.Atoi(today[0])
	}
	if len(today) > 1 {
		if n, e := strconv.Atoi(today[1]); e == nil && n >= 1 && n <= 12 {
			currentMonth = n
		}
	}
	historicalMonth := currentMonth
	if raw := strings.TrimSpace(r.URL.Query().Get("historical_month")); raw != "" {
		if n, e := strconv.Atoi(raw); e == nil && n >= 1 && n <= 12 {
			historicalMonth = n
		}
	} else if len(from) >= 7 {
		if n, e := strconv.Atoi(from[5:7]); e == nil && n >= 1 && n <= 12 {
			historicalMonth = n
		}
	}

	availableRaw := strings.TrimSpace(strings.ReplaceAll(r.URL.Query().Get("available"), ",", "."))
	dailyHours, hasDailyHours := 0.0, false
	if availableRaw != "" {
		if n, e := strconv.ParseFloat(availableRaw, 64); e == nil && n > 0 {
			dailyHours, hasDailyHours = n, true
		}
	}
	availableDays := jalali.JalaliDaysInMonth(currentYear, historicalMonth)
	if from != "" && to != "" {
		start, okStart := jalali.ParseJalaliDate(from)
		end, okEnd := jalali.ParseJalaliDate(to)
		if !okStart || !okEnd || end.Before(*start) {
			http.Error(w, "بازه تاریخ نامعتبر است؛ تاریخ شروع و پایان را بررسی کنید", http.StatusBadRequest)
			return
		}
		availableDays = int(end.Sub(*start).Hours()/24) + 1
	}
	availableHours := float64(availableDays) * dailyHours
	hasAvailable := hasDailyHours && availableDays > 0

	type device struct {
		cod, name                                                          string
		targetFailures, acceptedFailures, targetDowntime, acceptedDowntime sql.NullFloat64
	}
	devices := []device{}
	catalog, err := db.QueryContext(r.Context(), "SELECT cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid ORDER BY cod")
	if err != nil {
		http.Error(w, "خطا در خواندن فهرست دستگاه‌ها", http.StatusInternalServerError)
		return
	}
	for catalog.Next() {
		var d device
		if err := catalog.Scan(&d.cod, &d.name, &d.targetFailures, &d.acceptedFailures, &d.targetDowntime, &d.acceptedDowntime); err != nil {
			catalog.Close()
			http.Error(w, "خطا در خواندن فهرست دستگاه‌ها", http.StatusInternalServerError)
			return
		}
		devices = append(devices, d)
	}
	if err := catalog.Err(); err != nil {
		catalog.Close()
		http.Error(w, "خطا در خواندن فهرست دستگاه‌ها", http.StatusInternalServerError)
		return
	}
	catalog.Close()
	if len(devices) == 0 {
		rows, e := db.QueryContext(r.Context(), "SELECT codedastgah,MAX(ISNULL(namdastgah,'')) FROM data WHERE ISNULL(codedastgah,'')<>'' GROUP BY codedastgah ORDER BY codedastgah")
		if e != nil {
			http.Error(w, "خطا در خواندن دستگاه‌های سابقه درخواست", http.StatusInternalServerError)
			return
		}
		for rows.Next() {
			var d device
			if e := rows.Scan(&d.cod, &d.name); e != nil {
				rows.Close()
				http.Error(w, "خطا در خواندن دستگاه‌های سابقه درخواست", http.StatusInternalServerError)
				return
			}
			devices = append(devices, d)
		}
		if e := rows.Err(); e != nil {
			rows.Close()
			http.Error(w, "خطا در خواندن دستگاه‌های سابقه درخواست", http.StatusInternalServerError)
			return
		}
		rows.Close()
	}

	headers := []string{
		"کد دستگاه", "نام دستگاه", "تعداد خرابی", "تعداد خرابی تکراری", "مجموع توقف (ساعت)",
		"ماه مبنای تاریخی", "ساعت کارکرد روزانه", "MTTR فعلی", "وضعیت MTTR", "هدف MTTR", "پذیرش MTTR",
		"MTBF فعلی", "وضعیت MTBF", "هدف MTBF", "پذیرش MTBF", "سال‌های معتبر مبنا",
		"هدف تعداد خرابی", "حد پذیرش تعداد خرابی", "هدف زمان توقف", "حد پذیرش زمان توقف",
	}
	type exportRow struct {
		cells   []string
		metric  float64
		numeric bool
		code    string
	}
	exportRows := make([]exportRow, 0, len(devices))
	for _, dev := range devices {
		currentQ := "SELECT ISNULL(CONVERT(varchar(100),timetavaghofdastgah),''),ISNULL(tarikhdarkhast,'') FROM data WHERE codedastgah=@p1 AND (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1)"
		currentArgs := []any{dev.cod}
		if from != "" {
			currentQ += " AND tarikhdarkhast>=@p" + strconv.Itoa(len(currentArgs)+1)
			currentArgs = append(currentArgs, from)
		}
		if to != "" {
			currentQ += " AND tarikhdarkhast<=@p" + strconv.Itoa(len(currentArgs)+1)
			currentArgs = append(currentArgs, to)
		}
		currentRows, e := db.QueryContext(r.Context(), currentQ, currentArgs...)
		if e != nil {
			http.Error(w, "خطا در خواندن خرابی‌های بازه", http.StatusInternalServerError)
			return
		}
		var count, repeated int64
		var downtime float64
		for currentRows.Next() {
			var dt, date string
			if e := currentRows.Scan(&dt, &date); e != nil {
				currentRows.Close()
				http.Error(w, "خطا در خواندن خرابی‌های بازه", http.StatusInternalServerError)
				return
			}
			count++
			downtime += parseLegacyHours(dt)
		}
		if e := currentRows.Err(); e != nil {
			currentRows.Close()
			http.Error(w, "خطا در خواندن خرابی‌های بازه", http.StatusInternalServerError)
			return
		}
		currentRows.Close()

		repeatedQ := "SELECT COUNT(1) FROM data WHERE codedastgah=@p1 AND ISNULL(tekrary,0)=1"
		repeatedArgs := []any{dev.cod}
		if from != "" {
			repeatedQ += " AND tarikhdarkhast>=@p" + strconv.Itoa(len(repeatedArgs)+1)
			repeatedArgs = append(repeatedArgs, from)
		}
		if to != "" {
			repeatedQ += " AND tarikhdarkhast<=@p" + strconv.Itoa(len(repeatedArgs)+1)
			repeatedArgs = append(repeatedArgs, to)
		}
		if e := db.QueryRowContext(r.Context(), repeatedQ, repeatedArgs...).Scan(&repeated); e != nil {
			http.Error(w, "خطا در شمارش خرابی تکراری", http.StatusInternalServerError)
			return
		}

		var mttr, mtbf any
		mttrStatus, mtbfStatus := "سابقه تاریخی کافی نیست", "سابقه تاریخی کافی نیست"
		if count > 0 {
			mttr = roundN(downtime/float64(count), 2)
			if hasAvailable {
				mtbf = roundN((availableHours-downtime)/float64(count), 2)
			} else {
				mtbf = "-"
				mtbfStatus = "ساعت کارکرد تعریف نشده"
			}
		} else {
			mttr, mtbf = "بدون خرابی", "بدون خرابی"
		}

		historyQuery := "SELECT ISNULL(tarikhdarkhast,''),ISNULL(CONVERT(varchar(100),timetavaghofdastgah),'') FROM data WHERE codedastgah=@p1 AND (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1) AND tarikhdarkhast<@p2"
		historyRows, e := db.QueryContext(r.Context(), historyQuery, dev.cod, fmt.Sprintf("%04d/01/01", currentYear))
		if e != nil {
			http.Error(w, "خطا در خواندن سوابق تاریخی", http.StatusInternalServerError)
			return
		}
		monthly := map[string]legacyMTBFMonthlyValue{}
		for historyRows.Next() {
			var date, dt string
			if e := historyRows.Scan(&date, &dt); e != nil {
				historyRows.Close()
				http.Error(w, "خطا در خواندن سوابق تاریخی", http.StatusInternalServerError)
				return
			}
			if len(date) < 7 {
				continue
			}
			key := date[:7]
			value := monthly[key]
			value.count++
			value.downtime += parseLegacyHours(dt)
			monthly[key] = value
		}
		if e := historyRows.Err(); e != nil {
			historyRows.Close()
			http.Error(w, "خطا در خواندن سوابق تاریخی", http.StatusInternalServerError)
			return
		}
		historyRows.Close()

		baseline := legacyMTBFHistoricalBaseline(monthly, dailyHours, hasDailyHours)
		windowMTTR, windowCount, _ := legacyMTTRHistoricalWindowAverage(monthly, historicalMonth)
		if windowCount > 0 {
			baseline.averageMTTR = windowMTTR
			baseline.mttrMonths = windowCount
		}
		var targetMTTR, acceptMTTR, targetMTBF, acceptMTBF any
		if baseline.mttrMonths > 0 {
			targetMTTR, acceptMTTR = roundN(baseline.averageMTTR*0.75, 2), roundN(baseline.averageMTTR*1.25, 2)
		} else {
			targetMTTR, acceptMTTR, _ = legacyMTTRPassportTargets(
				dev.targetFailures, dev.acceptedFailures, dev.targetDowntime, dev.acceptedDowntime,
			)
		}
		if baseline.mtbfMonths > 0 {
			targetMTBF, acceptMTBF = roundN(baseline.averageMTBF*1.25, 2), roundN(baseline.averageMTBF*0.75, 2)
		} else {
			targetMTBF, acceptMTBF = "—", "—"
		}
		mttrStatus, mtbfStatus = legacyMTBFMetricStatuses(count, mttr, mtbf, baseline, hasDailyHours)
		if baseline.mttrMonths == 0 {
			mttrStatus = legacyMTTRStatusFromTargets(count, mttr, targetMTTR, acceptMTTR)
		}

		metricValue, numeric := mttr.(float64)
		if r.URL.Query().Get("sort_by") == "mtbf" {
			metricValue, numeric = mtbf.(float64)
		}
		exportRows = append(exportRows, exportRow{cells: []string{
			dev.cod, dev.name, fmt.Sprint(count), fmt.Sprint(repeated), fmt.Sprintf("%.2f", roundN(downtime, 2)),
			fmt.Sprint(historicalMonth), availableRaw, fmt.Sprint(mttr), mttrStatus, fmt.Sprint(targetMTTR), fmt.Sprint(acceptMTTR),
			fmt.Sprint(mtbf), mtbfStatus, fmt.Sprint(targetMTBF), fmt.Sprint(acceptMTBF), fmt.Sprint(baseline.years),
			fmt.Sprint(nullableLegacy(dev.targetFailures)), fmt.Sprint(nullableLegacy(dev.acceptedFailures)),
			fmt.Sprint(nullableLegacy(dev.targetDowntime)), fmt.Sprint(nullableLegacy(dev.acceptedDowntime)),
		}, metric: metricValue, numeric: numeric, code: dev.cod})
	}

	sort.SliceStable(exportRows, func(i, j int) bool {
		if exportRows[i].numeric != exportRows[j].numeric {
			return exportRows[i].numeric
		}
		if !exportRows[i].numeric || exportRows[i].metric == exportRows[j].metric {
			return exportRows[i].code < exportRows[j].code
		}
		return exportRows[i].metric > exportRows[j].metric
	})
	rowsOut := make([][]string, 0, len(exportRows))
	for _, row := range exportRows {
		rowsOut = append(rowsOut, row.cells)
	}
	xlsx, err := buildPassportXLSX(headers, rowsOut)
	if err != nil {
		http.Error(w, "ساخت فایل اکسل ناموفق بود", http.StatusInternalServerError)
		return
	}
	filename := "MTBF_MTTR.xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="MTBF_MTTR.xlsx"; filename*=UTF-8''`+url.PathEscape(filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(xlsx)))
	_, _ = w.Write(xlsx)
}
