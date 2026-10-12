package repair

import (
	"database/sql"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type Handler struct {
	Config   config.Config
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

func (h Handler) db(r *http.Request) (*sql.DB, *auth.Session, error) {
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

type dashboardMonthKPI struct {
	downtime float64
	mttr     *float64
	mtbf     *float64
	repeated int64
}

func (h Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	} // pooled: do not close

	year := jalali.CurrentJalaliYear()
	prefix := strconv.Itoa(year) + "/%"
	stats := map[string]any{}

	// These five cards intentionally keep the same definitions as the Flask dashboard.
	queries := map[string]string{
		"pending":     "SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND (status IS NULL OR status='pending')",
		"in_progress": "SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND status='in_progress'",
		"completed":   "SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND status='completed'",
		"total":       "SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1",
		"devices":     "SELECT COUNT(*) FROM dastgahjadid",
	}
	for k, q := range queries {
		var n int64
		var err error
		if k == "devices" {
			err = db.QueryRowContext(r.Context(), q).Scan(&n)
		} else {
			err = db.QueryRowContext(r.Context(), q, prefix).Scan(&n)
		}
		if err != nil {
			log.Printf("repair dashboard query failed: %v", err)
			http.Error(w, "repair dashboard query failed", 500)
			return
		}
		stats[k] = n
	}

	// Reuse the same KPI definitions as Flask:
	// unexpected downtime = sum(timetavaghofdastgah) for etefaghi=1,
	// repeated failures = tekrary=1, and MTTR/MTBF are averaged per failed device.
	monthly := make([]dashboardMonthKPI, 0, 12)
	var totalDowntime float64
	monthsWithData := 0

	for month := 1; month <= 12; month++ {
		monthPrefix := strconv.Itoa(year) + "/" + fmt2(month) + "/%"
		rows, err := db.QueryContext(r.Context(),
			"SELECT codedastgah,CONVERT(varchar(100),timetavaghofdastgah) FROM data WHERE etefaghi=1 AND tarikhdarkhast LIKE @p1",
			monthPrefix)
		if err != nil {
			log.Printf("repair dashboard KPI query failed: %v", err)
			http.Error(w, "repair dashboard KPI query failed", 500)
			return
		}

		type failure struct {
			device   string
			downtime float64
		}
		failures := []failure{}
		for rows.Next() {
			var device, raw sql.NullString
			if err := rows.Scan(&device, &raw); err != nil {
				rows.Close()
				log.Printf("repair dashboard KPI row scan failed: %v", err)
				http.Error(w, "repair dashboard KPI row scan failed", 500)
				return
			}
			if !device.Valid || strings.TrimSpace(device.String) == "" {
				continue
			}
			failures = append(failures, failure{device: strings.TrimSpace(device.String), downtime: dashboardParseHours(raw.String)})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			log.Printf("repair dashboard KPI rows failed: %v", err)
			http.Error(w, "repair dashboard KPI rows failed", 500)
			return
		}
		rows.Close()

		totalMonthDowntime := 0.0
		byDevice := map[string][]float64{}
		for _, f := range failures {
			totalMonthDowntime += f.downtime
			byDevice[f.device] = append(byDevice[f.device], f.downtime)
		}

		var mttrValues, mtbfValues []float64
		for _, items := range byDevice {
			n := float64(len(items))
			if n == 0 {
				continue
			}
			deviceDowntime := 0.0
			for _, v := range items {
				deviceDowntime += v
			}
			mttrValues = append(mttrValues, deviceDowntime/n)
			mtbfValues = append(mtbfValues, (475.0-deviceDowntime)/n)
		}

		var mttr, mtbf *float64
		if len(mttrValues) > 0 {
			v := roundN(average(mttrValues), 4)
			mttr = &v
			b := roundN(average(mtbfValues), 3)
			mtbf = &b
		}

		var repeated int64
		if err := db.QueryRowContext(r.Context(),
			"SELECT COUNT(DISTINCT NULLIF(LTRIM(RTRIM(codedastgah)),'')) FROM data WHERE tekrary=1 AND tarikhdarkhast LIKE @p1", monthPrefix).Scan(&repeated); err != nil {
			log.Printf("repair dashboard KPI query failed: %v", err)
			http.Error(w, "repair dashboard KPI query failed", 500)
			return
		}

		if totalMonthDowntime != 0 || mttr != nil || mtbf != nil || repeated != 0 {
			monthsWithData++
		}
		// Flask rounds each monthly downtime first, then the dashboard sums those monthly KPI values.
		// Keep the aggregation order identical so SQL Server floating-point values cannot drift from Flask.
		totalDowntime += roundN(totalMonthDowntime, 2)
		monthly = append(monthly, dashboardMonthKPI{downtime: roundN(totalMonthDowntime, 2), mttr: mttr, mtbf: mtbf, repeated: repeated})
	}

	stats["downtime_hours"] = roundN(totalDowntime, 2)
	var repeatedDevices int64
	if err := db.QueryRowContext(r.Context(), "SELECT COUNT(DISTINCT NULLIF(LTRIM(RTRIM(codedastgah)),'')) FROM data WHERE tekrary=1 AND tarikhdarkhast LIKE @p1", prefix).Scan(&repeatedDevices); err != nil {
		log.Printf("repair dashboard repeated-device count query failed: %v", err)
		http.Error(w, "repair dashboard query failed", 500)
		return
	}
	stats["repeated"] = repeatedDevices
	var repeatedRequests int64
	if err := db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM data WHERE tekrary=1 AND tarikhdarkhast LIKE @p1", prefix).Scan(&repeatedRequests); err != nil {
		log.Printf("repair dashboard repeated-request count query failed: %v", err)
		http.Error(w, "repair dashboard query failed", 500)
		return
	}
	stats["repeated_requests"] = repeatedRequests
	stats["months"] = int64(monthsWithData)

	type Recent struct {
		ID                                 int64
		Number, Device, Name, Date, Status string
	}
	rows, err := db.QueryContext(r.Context(), "SELECT TOP 8 id, shomare_darkhast, codedastgah, namdastgah, tarikhdarkhast, status FROM data WHERE tarikhdarkhast LIKE @p1 ORDER BY id DESC", prefix)
	if err != nil {
		log.Printf("repair dashboard query failed: %v", err)
		http.Error(w, "repair dashboard query failed", 500)
		return
	}
	defer rows.Close()
	recent := []Recent{}
	for rows.Next() {
		var x Recent
		var number sql.NullInt64
		var device, name, date, status sql.NullString
		if err := rows.Scan(&x.ID, &number, &device, &name, &date, &status); err != nil {
			log.Printf("repair dashboard row scan failed: %v", err)
			http.Error(w, "repair dashboard row scan failed", 500)
			return
		}
		if number.Valid {
			x.Number = strconv.FormatInt(number.Int64, 10)
		}
		x.Device = device.String
		x.Name = name.String
		x.Date = date.String
		x.Status = status.String
		recent = append(recent, x)
	}
	web.Render(w, "dashboard.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Stats": stats, "Recent": recent, "Year": year, "MonthlyKPI": monthly})
}

func fmt2(v int) string {
	if v < 10 {
		return "0" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

func dashboardParseHours(v string) float64 {
	s := strings.TrimSpace(v)
	if s == "" {
		return 0
	}
	if strings.Contains(s, ":") {
		p := strings.Split(s, ":")
		if len(p) < 2 {
			return 0
		}
		h, e1 := strconv.ParseFloat(strings.TrimSpace(p[0]), 64)
		m, e2 := strconv.ParseFloat(strings.TrimSpace(p[1]), 64)
		if e1 != nil || e2 != nil {
			return 0
		}
		return h + m/60
	}
	n, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return n
}

func average(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

func roundN(v float64, n int) float64 {
	p := math.Pow10(n)
	return math.Round(v*p) / p
}
