package repair

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type WorkRulesHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}
type workDayRule struct {
	Day             int    `json:"day"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	Start           string `json:"start"`
	End             string `json:"end"`
	BreakMinutes    int    `json:"break_minutes"`
	RequiredMinutes int    `json:"required_minutes"`
}
type workShiftRule struct {
	Name            string `json:"name"`
	Start           string `json:"start"`
	End             string `json:"end"`
	BreakMinutes    int    `json:"break_minutes"`
	RequiredMinutes int    `json:"required_minutes"`
}

func defaultWorkDays() []workDayRule {
	return []workDayRule{
		{6, "شنبه", "normal", "07:00", "17:00", 60, 480},
		{0, "یکشنبه", "normal", "07:00", "17:00", 60, 480},
		{1, "دوشنبه", "normal", "07:00", "17:00", 60, 480},
		{2, "سه‌شنبه", "normal", "07:00", "17:00", 60, 480},
		{3, "چهارشنبه", "normal", "07:00", "17:00", 60, 480},
		{4, "پنج‌شنبه", "alternate", "07:00", "15:00", 0, 480},
		{5, "جمعه", "friday", "07:00", "17:00", 0, 0},
	}
}
func (h WorkRulesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if s.Role != "admin" {
		http.Error(w, "شما مجوز مدیریت قوانین کارکرد را ندارید.", http.StatusForbidden)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
		return
	}
	_, err = db.ExecContext(r.Context(), `IF OBJECT_ID('dbo.work_rule_settings','U') IS NULL CREATE TABLE dbo.work_rule_settings(setting_key NVARCHAR(100) NOT NULL PRIMARY KEY, setting_value NVARCHAR(MAX) NOT NULL, updated_at DATETIME2 NOT NULL DEFAULT SYSDATETIME())`)
	if err != nil {
		http.Error(w, "آماده‌سازی تنظیمات کارکرد ناموفق بود.", 500)
		return
	}
	days := defaultWorkDays()
	var raw string
	if db.QueryRowContext(r.Context(), "SELECT setting_value FROM dbo.work_rule_settings WHERE setting_key='weekly_days'").Scan(&raw) == nil {
		_ = json.Unmarshal([]byte(raw), &days)
	}
	shifts := []workShiftRule{{"شیفت صبح", "07:00", "17:00", 60, 480}}
	var shiftsRaw string
	if db.QueryRowContext(r.Context(), "SELECT setting_value FROM dbo.work_rule_settings WHERE setting_key='shifts'").Scan(&shiftsRaw) == nil {
		_ = json.Unmarshal([]byte(shiftsRaw), &shifts)
	}
	holidays := ""
	_ = db.QueryRowContext(r.Context(), "SELECT setting_value FROM dbo.work_rule_settings WHERE setting_key='holidays'").Scan(&holidays)
	if r.Method == http.MethodPost {
		if !auth.ValidCSRFToken(s.CSRFToken, r.FormValue("csrf_token")) {
			http.Error(w, "درخواست امنیتی معتبر نیست.", 403)
			return
		}
		names := []string{"شنبه", "یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنج‌شنبه", "جمعه"}
		weekdayIndexes := []int{6, 0, 1, 2, 3, 4, 5} // Go weekday: Sunday=0, Saturday=6
		formDays := make([]workDayRule, 7)
		for i := 0; i < 7; i++ {
			suffix := fmt.Sprint(i)
			kind := strings.TrimSpace(r.FormValue("kind_" + suffix))
			if kind != "normal" && kind != "off" && kind != "overtime" && kind != "friday" && kind != "alternate" {
				http.Error(w, "نوع روز نامعتبر است.", 400)
				return
			}
			start, end := strings.TrimSpace(r.FormValue("start_"+suffix)), strings.TrimSpace(r.FormValue("end_"+suffix))
			for _, v := range []string{start, end} {
				if v != "" {
					if _, e := time.Parse("15:04", v); e != nil {
						http.Error(w, "ساعت شروع یا پایان نامعتبر است.", 400)
						return
					}
				}
			}
			br, req := 0, 0
			if v := r.FormValue("break_" + suffix); v != "" {
				if _, e := fmt.Sscan(v, &br); e != nil {
					http.Error(w, "استراحت نامعتبر است.", 400)
					return
				}
			}
			if v := r.FormValue("required_" + suffix); v != "" {
				if _, e := fmt.Sscan(v, &req); e != nil {
					http.Error(w, "ساعت موظفی نامعتبر است.", 400)
					return
				}
			}
			if br < 0 || br > 1439 || req < 0 || req > 1440 {
				http.Error(w, "مدت استراحت یا ساعت موظفی نامعتبر است.", 400)
				return
			}
			formDays[i] = workDayRule{Day: weekdayIndexes[i], Name: names[i], Kind: kind, Start: start, End: end, BreakMinutes: br, RequiredMinutes: req}
		}
		shiftNames, shiftStarts, shiftEnds := r.Form["shift_name"], r.Form["shift_start"], r.Form["shift_end"]
		shiftBreaks, shiftRequired := r.Form["shift_break"], r.Form["shift_required"]
		if len(shiftNames) != len(shiftStarts) || len(shiftNames) != len(shiftEnds) || len(shiftNames) != len(shiftBreaks) || len(shiftNames) != len(shiftRequired) || len(shiftNames) > 20 {
			http.Error(w, "اطلاعات شیفت‌ها نامعتبر است.", 400)
			return
		}
		formShifts := []workShiftRule{}
		for i := range shiftNames {
			n, st, en := strings.TrimSpace(shiftNames[i]), strings.TrimSpace(shiftStarts[i]), strings.TrimSpace(shiftEnds[i])
			if n == "" && st == "" && en == "" {
				continue
			}
			if n == "" {
				http.Error(w, "نام شیفت الزامی است.", 400)
				return
			}
			for _, v := range []string{st, en} {
				if _, e := time.Parse("15:04", v); e != nil {
					http.Error(w, "ساعت شیفت نامعتبر است.", 400)
					return
				}
			}
			br, req := 0, 0
			_, _ = fmt.Sscan(shiftBreaks[i], &br)
			_, _ = fmt.Sscan(shiftRequired[i], &req)
			if br < 0 || br > 1439 || req < 0 || req > 1440 {
				http.Error(w, "مدت شیفت نامعتبر است.", 400)
				return
			}
			formShifts = append(formShifts, workShiftRule{n, st, en, br, req})
		}
		b, _ := json.Marshal(formDays)
		sb, _ := json.Marshal(formShifts)
		for key, value := range map[string]string{"weekly_days": string(b), "shifts": string(sb), "holidays": strings.TrimSpace(r.FormValue("holidays"))} {
			_, err = db.ExecContext(r.Context(), `MERGE dbo.work_rule_settings AS t USING(SELECT @p1 AS setting_key,@p2 AS setting_value) AS s ON t.setting_key=s.setting_key WHEN MATCHED THEN UPDATE SET setting_value=s.setting_value,updated_at=SYSDATETIME() WHEN NOT MATCHED THEN INSERT(setting_key,setting_value) VALUES(s.setting_key,s.setting_value);`, key, value)
			if err != nil {
				http.Error(w, "ذخیره تنظیمات ناموفق بود.", 500)
				return
			}
		}
		http.Redirect(w, r, "/admin/work-rules?saved=1", http.StatusSeeOther)
		return
	}
	web.Render(w, "work_rules.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Days": days, "Holidays": holidays, "Saved": r.URL.Query().Get("saved") == "1", "Shifts": shifts})
}
