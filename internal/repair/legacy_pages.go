package repair

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type LegacyPageHandler struct {
	Config   config.Config
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

func (h LegacyPageHandler) db(r *http.Request) (*sql.DB, *auth.Session, error) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		return nil, nil, fmt.Errorf("unauthorized")
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		return nil, nil, err
	}
	return db, &s, nil
}

func legacyAllowed(s *auth.Session, permission string) bool {
	return s.Role == "admin" || containsPermission(s.Permissions, permission)
}

func containsPermission(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

type inspectionUser struct {
	ID   int64
	Name string
}

type inspectionTargetResult struct {
	Target string
	Status string
}

// splitInspectionTargetResults extracts targeted recurring-fault results from
// the visit notes while preserving the user's free-form description.
func splitInspectionTargetResults(notes string) (string, []inspectionTargetResult) {
	const prefix = "نتیجه بازدید مورد «"
	lines := strings.Split(notes, "\n")
	description := make([]string, 0, len(lines))
	results := make([]inspectionTargetResult, 0)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, prefix) {
			if line != "" {
				description = append(description, line)
			}
			continue
		}
		rest := strings.TrimPrefix(line, prefix)
		separator := strings.Index(rest, "»: ")
		if separator < 1 {
			description = append(description, line)
			continue
		}
		target := strings.TrimSpace(rest[:separator])
		status := strings.TrimSpace(rest[separator+len("»: "):])
		switch status {
		case "نیاز به بررسی", "سالم", "نیاز به تعمیر", "خرابی بحرانی":
			results = append(results, inspectionTargetResult{Target: target, Status: status})
		default:
			description = append(description, line)
		}
	}
	return strings.Join(description, "\n"), results
}

func ensurePreventiveInspectionColumns(r *http.Request, db *sql.DB) error {
	stmts := []string{
		`IF COL_LENGTH('dbo.bazdid_pishgirane','saat_shoro') IS NULL ALTER TABLE dbo.bazdid_pishgirane ADD saat_shoro NVARCHAR(5) NULL`,
		`IF COL_LENGTH('dbo.bazdid_pishgirane','saat_payan') IS NULL ALTER TABLE dbo.bazdid_pishgirane ADD saat_payan NVARCHAR(5) NULL`,
		`IF COL_LENGTH('dbo.bazdid_pishgirane','modat_daghighe') IS NULL ALTER TABLE dbo.bazdid_pishgirane ADD modat_daghighe INT NULL`,
		`IF COL_LENGTH('dbo.bazdid_pishgirane','bazresh_user_id') IS NULL ALTER TABLE dbo.bazdid_pishgirane ADD bazresh_user_id INT NULL`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(r.Context(), stmt); err != nil {
			return err
		}
	}
	return nil
}

func loadInspectionUsers(r *http.Request, db *sql.DB) ([]inspectionUser, error) {
	rows, err := db.QueryContext(r.Context(), `SELECT id, COALESCE(NULLIF(LTRIM(RTRIM(full_name)),''), NULLIF(LTRIM(RTRIM(username)),'')) AS display_name
		FROM dbo.users WHERE COALESCE(NULLIF(LTRIM(RTRIM(full_name)),''), NULLIF(LTRIM(RTRIM(username)),'')) IS NOT NULL
		ORDER BY display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []inspectionUser
	for rows.Next() {
		var u inspectionUser
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func inspectionDuration(start, end string) (any, int, error) {
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	if start == "" && end == "" {
		return nil, 0, fmt.Errorf("both start and end times are required")
	}
	parse := func(v string) (int, error) {
		t, err := time.Parse("15:04", v)
		if err != nil {
			return 0, fmt.Errorf("invalid time")
		}
		return t.Hour()*60 + t.Minute(), nil
	}
	if start == "" || end == "" {
		return nil, 0, fmt.Errorf("both start and end times are required")
	}
	s, err := parse(start)
	if err != nil {
		return nil, 0, err
	}
	e, err := parse(end)
	if err != nil {
		return nil, 0, err
	}
	if e < s {
		e += 24 * 60
	}
	if e == s {
		return nil, 0, fmt.Errorf("duration must be greater than zero")
	}
	return e - s, e - s, nil
}

func legacyBool(r *http.Request, key string) int {
	if r.FormValue(key) != "" {
		return 1
	}
	return 0
}

func parseLegacyHours(v string) float64 {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if strings.Contains(v, ":") {
		p := strings.Split(v, ":")
		if len(p) < 2 {
			return 0
		}
		h, errH := strconv.ParseFloat(strings.TrimSpace(p[0]), 64)
		m, errM := strconv.ParseFloat(strings.TrimSpace(p[1]), 64)
		if errH != nil || errM != nil || math.IsNaN(h) || math.IsInf(h, 0) || math.IsNaN(m) || math.IsInf(m, 0) {
			return 0
		}
		return h + m/60
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func (h LegacyPageHandler) DailyNew(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	// pooled: do not close company DB
	if !legacyAllowed(s, "repair.daily_inspection") {
		http.Error(w, "forbidden", 403)
		return
	}

	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
		return
	}
	checklist := []struct{ Key, Label string }{
		{"ravankari", "روانکاری مناسب"}, {"seday_ghyrmoadi", "صدای غیرعادی"}, {"nashti", "نشتی"}, {"hefazha_imeni", "حفاظ‌های ایمنی"},
		{"sim_keshi_bargh", "سیم‌کشی و برق"}, {"tamizi_mohit", "تمیزی محیط"}, {"feshar_hava_roghan", "فشار هوا / روغن"},
		{"stop_ezterari", "استاپ اضطراری"}, {"abzar_janebi", "ابزار جانبی"}, {"damaye_dastgah", "دمای دستگاه"},
	}
	if r.Method == http.MethodPost {
		cod := strings.TrimSpace(r.FormValue("codedastgah"))
		name := strings.TrimSpace(r.FormValue("namdastgah"))
		date := strings.TrimSpace(r.FormValue("tarikh"))
		visitor := strings.TrimSpace(r.FormValue("bazresh_konande"))
		if s.Role != "admin" {
			visitor = s.FullName
			if visitor == "" {
				visitor = s.Username
			}
		}
		if cod == "" || name == "" || date == "" {
			http.Error(w, "اطلاعات دستگاه و تاریخ الزامی است", 400)
			return
		}
		var registeredName string
		var isMachine bool
		if err := db.QueryRowContext(r.Context(), "SELECT name,ISNULL(is_machine,1) FROM dbo.dastgahjadid WHERE cod=@p1", cod).Scan(&registeredName, &isMachine); err != nil || !isMachine || registeredName != name {
			http.Error(w, "بازدید روزانه فقط برای مواردی که به‌عنوان دستگاه تعریف شده‌اند مجاز است", 400)
			return
		}
		args := []any{cod, name, date}
		for _, item := range checklist {
			args = append(args, legacyBool(r, "chk_"+item.Key))
		}
		args = append(args, visitor, strings.TrimSpace(r.FormValue("tozihat")), time.Now().UTC().Format(time.RFC3339))
		_, err = db.ExecContext(r.Context(), "INSERT INTO bazdid_rozane(kod_dastgah,nam_dastgah,tarikh,ravankari,seday_ghyrmoadi,nashti,hefazha_imeni,sim_keshi_bargh,tamizi_mohit,feshar_hava_roghan,stop_ezterari,abzar_janebi,damaye_dastgah,bazresh_konande,tozihat,created_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,@p16)", args...)
		if err != nil {
			http.Error(w, "ثبت بازدید روزانه ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/inspections/daily", http.StatusSeeOther)
		return
	}
	web.Render(w, "daily_inspection_new.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken,
		"Today": jalali.TodayString(), "Checklist": checklist,
	})
}

func (h LegacyPageHandler) DailyList(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	// pooled: do not close company DB
	if !legacyAllowed(s, "repair.daily_inspection") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
		return
	}
	where := []string{"1=1"}
	args := []any{}
	if v := strings.TrimSpace(r.URL.Query().Get("device")); v != "" {
		where = append(where, "kod_dastgah LIKE ?")
		args = append(args, "%"+v+"%")
	}
	if v := strings.TrimSpace(r.URL.Query().Get("device_name")); v != "" {
		where = append(where, "nam_dastgah LIKE ?")
		args = append(args, "%"+v+"%")
	}
	if v := strings.TrimSpace(r.URL.Query().Get("from")); v != "" {
		where = append(where, "tarikh>=?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(r.URL.Query().Get("to")); v != "" {
		where = append(where, "tarikh<=?")
		args = append(args, v)
	}
	q := "SELECT TOP 500 id,kod_dastgah,nam_dastgah,tarikh,ravankari,seday_ghyrmoadi,nashti,hefazha_imeni,sim_keshi_bargh,tamizi_mohit,feshar_hava_roghan,stop_ezterari,abzar_janebi,damaye_dastgah,bazresh_konande,tozihat,CONVERT(VARCHAR(40),created_at,126) FROM bazdid_rozane WHERE EXISTS (SELECT 1 FROM dbo.dastgahjadid d WHERE d.cod=bazdid_rozane.kod_dastgah AND ISNULL(d.is_machine,1)=1) AND " + strings.Join(where, " AND ") + " ORDER BY id DESC"
	rows, err := db.QueryContext(r.Context(), q, args...)
	if err != nil {
		http.Error(w, "خطا در خواندن بازدیدها", 500)
		return
	}
	defer rows.Close()
	type Entry struct {
		ID                                    int64
		Cod, Name, Date, Time, Visitor, Notes string
		Problems                              []string
	}
	var entries []Entry
	labels := []struct{ Name string }{{"روانکاری"}, {"صدای غیرعادی"}, {"نشتی"}, {"حفاظ ایمنی"}, {"سیم‌کشی برق"}, {"تمیزی محیط"}, {"فشار هوا/روغن"}, {"استاپ اضطراری"}, {"ابزار جانبی"}, {"دمای دستگاه"}}
	for rows.Next() {
		var e Entry
		var flags [10]int64
		var createdAt sql.NullString
		if err := rows.Scan(&e.ID, &e.Cod, &e.Name, &e.Date, &flags[0], &flags[1], &flags[2], &flags[3], &flags[4], &flags[5], &flags[6], &flags[7], &flags[8], &flags[9], &e.Visitor, &e.Notes, &createdAt); err != nil {
			http.Error(w, "خطا در خواندن بازدیدها", 500)
			return
		}
		for i, v := range flags {
			if v == 0 {
				e.Problems = append(e.Problems, labels[i].Name)
			}
		}
		e.Time = formatDailyInspectionTime(createdAt)
		entries = append(entries, e)
	}
	web.Render(w, "daily_inspection_list.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken, "Entries": entries, "Device": r.URL.Query().Get("device"), "DeviceName": r.URL.Query().Get("device_name"), "From": r.URL.Query().Get("from"), "To": r.URL.Query().Get("to")})
}

func formatDailyInspectionTime(value sql.NullString) string {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return "-"
	}
	raw := strings.TrimSpace(value.String)
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.9999999", "2006-01-02T15:04:05", "2006-01-02 15:04:05.9999999", "2006-01-02 15:04:05"}
	var parsed time.Time
	var err error
	for _, layout := range layouts {
		parsed, err = time.Parse(layout, raw)
		if err == nil {
			break
		}
	}
	if err != nil {
		for _, layout := range layouts[2:] {
			parsed, err = time.ParseInLocation(layout, raw, time.UTC)
			if err == nil {
				break
			}
		}
	}
	if err != nil {
		return "-"
	}
	return parsed.In(time.FixedZone("Iran", 3*60*60+30*60)).Format("15:04:05")
}

func (h LegacyPageHandler) DailyDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// Only administrators may delete daily inspections; enforce this on the server.
	if s.Role != "admin" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	idPart := strings.TrimSuffix(strings.TrimPrefix(path, "/inspections/daily/"), "/delete")
	id, err := strconv.ParseInt(idPart, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "شناسه بازدید نامعتبر است", http.StatusBadRequest)
		return
	}
	result, err := db.ExecContext(r.Context(), "DELETE FROM bazdid_rozane WHERE id=@p1", id)
	if err != nil {
		log.Printf("daily inspection delete failed: id=%d err=%v", id, err)
		http.Error(w, "حذف بازدید روزانه ناموفق بود", http.StatusInternalServerError)
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "بررسی نتیجه حذف ناموفق بود", http.StatusInternalServerError)
		return
	}
	if n == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/inspections/daily", http.StatusSeeOther)
}

func (h LegacyPageHandler) DailyEdit(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if !legacyAllowed(s, "repair.daily_inspection") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	idPart := strings.TrimSuffix(strings.TrimPrefix(path, "/inspections/daily/"), "/edit")
	id, err := strconv.ParseInt(idPart, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "شناسه بازدید نامعتبر است", http.StatusBadRequest)
		return
	}
	type checklistItem struct {
		Key, Label string
		Checked    bool
	}
	checklist := []checklistItem{
		{"ravankari", "روانکاری مناسب", false}, {"seday_ghyrmoadi", "صدای غیرعادی", false},
		{"nashti", "نشتی", false}, {"hefazha_imeni", "حفاظ‌های ایمنی", false},
		{"sim_keshi_bargh", "سیم‌کشی و برق", false}, {"tamizi_mohit", "تمیزی محیط", false},
		{"feshar_hava_roghan", "فشار هوا / روغن", false}, {"stop_ezterari", "استاپ اضطراری", false},
		{"abzar_janebi", "ابزار جانبی", false}, {"damaye_dastgah", "دمای دستگاه", false},
	}
	type record struct {
		Cod, Name, Date, Visitor, Notes string
		Flags                           [10]int64
	}
	load := func() (record, error) {
		var x record
		err := db.QueryRowContext(r.Context(), "SELECT kod_dastgah,nam_dastgah,tarikh,ravankari,seday_ghyrmoadi,nashti,hefazha_imeni,sim_keshi_bargh,tamizi_mohit,feshar_hava_roghan,stop_ezterari,abzar_janebi,damaye_dastgah,bazresh_konande,tozihat FROM bazdid_rozane WHERE id=@p1 AND EXISTS (SELECT 1 FROM dbo.dastgahjadid d WHERE d.cod=bazdid_rozane.kod_dastgah AND ISNULL(d.is_machine,1)=1)", id).Scan(
			&x.Cod, &x.Name, &x.Date, &x.Flags[0], &x.Flags[1], &x.Flags[2], &x.Flags[3], &x.Flags[4], &x.Flags[5], &x.Flags[6], &x.Flags[7], &x.Flags[8], &x.Flags[9], &x.Visitor, &x.Notes)
		return x, err
	}
	if r.Method == http.MethodPost {
		if strings.TrimSpace(r.FormValue("codedastgah")) == "" || strings.TrimSpace(r.FormValue("namdastgah")) == "" || strings.TrimSpace(r.FormValue("tarikh")) == "" {
			http.Error(w, "اطلاعات دستگاه و تاریخ الزامی است", http.StatusBadRequest)
			return
		}
		current, err := load()
		if err != nil {
			if err == sql.ErrNoRows {
				http.NotFound(w, r)
				return
			}
			log.Printf("daily inspection edit load failed: id=%d err=%v", id, err)
			http.Error(w, "خواندن بازدید ناموفق بود", http.StatusInternalServerError)
			return
		}
		visitor := strings.TrimSpace(r.FormValue("bazresh_konande"))
		if s.Role != "admin" {
			visitor = current.Visitor
		}
		args := []any{strings.TrimSpace(r.FormValue("codedastgah")), strings.TrimSpace(r.FormValue("namdastgah")), strings.TrimSpace(r.FormValue("tarikh"))}
		for _, item := range checklist {
			args = append(args, legacyBool(r, "chk_"+item.Key))
		}
		args = append(args, visitor, strings.TrimSpace(r.FormValue("tozihat")), id)
		_, err = db.ExecContext(r.Context(), "UPDATE bazdid_rozane SET kod_dastgah=@p1,nam_dastgah=@p2,tarikh=@p3,ravankari=@p4,seday_ghyrmoadi=@p5,nashti=@p6,hefazha_imeni=@p7,sim_keshi_bargh=@p8,tamizi_mohit=@p9,feshar_hava_roghan=@p10,stop_ezterari=@p11,abzar_janebi=@p12,damaye_dastgah=@p13,bazresh_konande=@p14,tozihat=@p15 WHERE id=@p16", args...)
		if err != nil {
			log.Printf("daily inspection edit failed: id=%d err=%v", id, err)
			http.Error(w, "ویرایش بازدید روزانه ناموفق بود", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/inspections/daily", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	x, err := load()
	if err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		log.Printf("daily inspection edit load failed: id=%d err=%v", id, err)
		http.Error(w, "خواندن بازدید ناموفق بود", http.StatusInternalServerError)
		return
	}
	for i := range checklist {
		checklist[i].Checked = x.Flags[i] != 0
	}
	web.Render(w, "daily_inspection_edit.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken,
		"ID": id, "Cod": x.Cod, "Name": x.Name, "Date": x.Date, "Visitor": x.Visitor, "Notes": x.Notes, "Checklist": checklist,
	})
}

func (h LegacyPageHandler) PreventiveNew(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	// pooled: do not close company DB
	if !legacyAllowed(s, "repair.preventive") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
		return
	}
	if err := ensurePreventiveInspectionColumns(r, db); err != nil {
		http.Error(w, "آماده‌سازی ساختار بازدیدها ناموفق بود", 500)
		return
	}
	if err := ensureDeviceInspectionEligibility(r, db); err != nil {
		http.Error(w, "آماده‌سازی تنظیمات بازدید دستگاه ناموفق بود", 500)
		return
	}
	users, err := loadInspectionUsers(r, db)
	if err != nil {
		http.Error(w, "خواندن فهرست کاربران ناموفق بود", 500)
		return
	}
	checklist := []struct{ Key, Label string }{
		{"bearing_motor", "یاتاقان موتور"}, {"tasme_coupling", "تسمه / کوپلینگ"}, {"filter_roghan", "فیلتر روغن"}, {"filter_hava", "فیلتر هوا"},
		{"larzesh_motor", "لرزش موتور"}, {"damaye_motor", "دمای موتور"}, {"ettesalat_bargh", "اتصالات برق"}, {"roghan_gearbox", "روغن گیربکس"},
		{"sistem_hydrolic", "سیستم هیدرولیک"}, {"calibration_sensor", "کالیبراسیون سنسورها"}, {"limit_switch_imeni", "لیمیت‌سوئیچ و ایمنی"},
		{"zanjir_tasme_naghale", "زنجیر / تسمه نقاله"}, {"tamizkari_gireskari", "تمیزکاری و گریس‌کاری"}, {"panel_bargh_control", "تابلو برق و کنترل"},
	}
	if r.Method == http.MethodPost {
		scheduleIDs := make([]int64, 0)
		rawScheduleIDs := append([]string(nil), r.Form["schedule_ids"]...)
		if single := strings.TrimSpace(r.FormValue("schedule_id")); single != "" && len(rawScheduleIDs) == 0 {
			rawScheduleIDs = append(rawScheduleIDs, single)
		}
		seenScheduleIDs := make(map[int64]bool)
		for _, raw := range rawScheduleIDs {
			id, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if parseErr != nil || id <= 0 || seenScheduleIDs[id] {
				http.Error(w, "شناسه برنامه بازدید نامعتبر است", http.StatusBadRequest)
				return
			}
			seenScheduleIDs[id] = true
			scheduleIDs = append(scheduleIDs, id)
		}
		scheduleID := int64(0)
		if len(scheduleIDs) > 0 {
			scheduleID = scheduleIDs[0]
		}
		cod, name, date := strings.TrimSpace(r.FormValue("codedastgah")), strings.TrimSpace(r.FormValue("namdastgah")), strings.TrimSpace(r.FormValue("tarikh"))
		typ := strings.TrimSpace(r.FormValue("noe_bazdid"))
		userID, parseErr := strconv.ParseInt(strings.TrimSpace(r.FormValue("bazresh_user_id")), 10, 64)
		if cod == "" || name == "" || date == "" || parseErr != nil || userID <= 0 || (typ != "پیشگیرانه" && typ != "پیش‌بینانه") {
			http.Error(w, "اطلاعات دستگاه، نوع بازدید، تاریخ و مسئول بازدید الزامی است", 400)
			return
		}
		var registeredDeviceName string
		var isMachine bool
		var inspectionEnabled bool
		if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
			http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
			return
		}
		if err := db.QueryRowContext(r.Context(), `SELECT name, ISNULL(is_machine,1), CASE WHEN @p2=N'پیشگیرانه' THEN ISNULL(inspection_preventive_enabled,0) WHEN @p2=N'پیش‌بینانه' THEN ISNULL(inspection_predictive_enabled,0) ELSE 0 END FROM dastgahjadid WHERE cod=@p1`, cod, typ).Scan(&registeredDeviceName, &isMachine, &inspectionEnabled); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "دستگاه انتخاب‌شده در فهرست دستگاه‌ها وجود ندارد", 400)
				return
			}
			http.Error(w, "بررسی مجوز بازدید دستگاه ناموفق بود", 500)
			return
		}
		if !isMachine || registeredDeviceName != name || !isRecommendationMachine(cod, registeredDeviceName) {
			http.Error(w, "فقط دستگاه واقعی را از فهرست دستگاه‌ها انتخاب کنید", 400)
			return
		}
		if !inspectionEnabled {
			http.Error(w, "این دستگاه برای نوع بازدید انتخاب‌شده فعال نشده است؛ تنظیمات را در شناسنامه دستگاه بررسی کنید", 400)
			return
		}
		var visitor string
		if err = db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(LTRIM(RTRIM(full_name)),''),NULLIF(LTRIM(RTRIM(username)),'')) FROM dbo.users WHERE id=@p1", userID).Scan(&visitor); err != nil {
			http.Error(w, "مسئول انتخاب‌شده معتبر نیست", 400)
			return
		}
		startTime, endTime := strings.TrimSpace(r.FormValue("saat_shoro")), strings.TrimSpace(r.FormValue("saat_payan"))
		durationValue, _, durationErr := inspectionDuration(startTime, endTime)
		if durationErr != nil {
			http.Error(w, "ساعت شروع و پایان را درست وارد کنید", 400)
			return
		}
		if err := ensureDeviceComponents(r, db); err != nil {
			http.Error(w, "آماده سازی موارد بازدید ناموفق بود", 500)
			return
		}
		components, err := listDeviceComponents(r, db, cod)
		if err != nil {
			http.Error(w, "خواندن موارد بازدید ناموفق بود", 500)
			return
		}
		activeComponents := make([]DeviceComponent, 0, len(components))
		requestedDiscipline := strings.TrimSpace(r.FormValue("inspection_discipline"))
		if requestedDiscipline != "" && requestedDiscipline != "برق" && requestedDiscipline != "مکانیک" && requestedDiscipline != "هر دو" {
			http.Error(w, "واحد تخصصی بازدید نامعتبر است", http.StatusBadRequest)
			return
		}
		for _, component := range components {
			typeMatches := component.InspectionType == "هر دو" || component.InspectionType == typ
			disciplineMatches := requestedDiscipline == "" || requestedDiscipline == "هر دو" || component.Discipline == "هر دو" || component.Discipline == requestedDiscipline
			if typeMatches && disciplineMatches {
				activeComponents = append(activeComponents, component)
			}
		}
		// A grouped recommendation submits only the component IDs shown in that
		// row. Manual device visits (without component_ids) keep the full checklist.
		componentSelection := strings.TrimSpace(r.FormValue("component_ids"))
		if componentSelection != "" {
			requested := make(map[int64]bool)
			for _, rawID := range strings.Split(componentSelection, ",") {
				id, parseErr := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
				if parseErr != nil || id <= 0 || requested[id] {
					http.Error(w, "فهرست موارد بازدید نامعتبر است", http.StatusBadRequest)
					return
				}
				requested[id] = true
			}
			selected := make([]DeviceComponent, 0, len(requested))
			for _, component := range activeComponents {
				if requested[component.ID] {
					selected = append(selected, component)
					delete(requested, component.ID)
				}
			}
			if len(requested) != 0 || len(selected) == 0 {
				http.Error(w, "موارد انتخاب‌شده با دستگاه یا نوع بازدید مطابقت ندارند", http.StatusBadRequest)
				return
			}
			activeComponents = selected
		}
		if strings.TrimSpace(r.FormValue("inspection_scope")) == "failure" {
			activeComponents = nil
		}
		args := []any{cod, name, date, typ}
		// The fixed legacy checklist is no longer accepted for new visits.
		// Keep its columns zero; historical records remain unchanged.
		for range checklist {
			args = append(args, 0)
		}
		notes := strings.TrimSpace(r.FormValue("tozihat"))
		if strings.TrimSpace(r.FormValue("inspection_scope")) == "failure" {
			targets := r.Form["inspection_target"]
			if len(targets) == 0 && strings.TrimSpace(r.FormValue("inspection_target")) != "" {
				targets = []string{strings.TrimSpace(r.FormValue("inspection_target"))}
			}
			if len(targets) == 0 || len(scheduleIDs) != len(targets) {
				http.Error(w, "فهرست خرابی‌ها یا برنامه‌های بازدید ناقص است", http.StatusBadRequest)
				return
			}
			for i, rawTarget := range targets {
				target := strings.TrimSpace(rawTarget)
				status := strings.TrimSpace(r.FormValue(fmt.Sprintf("target_status_%d", i)))
				if status == "" && i == 0 {
					status = strings.TrimSpace(r.FormValue("target_status"))
				}
				if target == "" || len([]rune(target)) > 200 {
					http.Error(w, "مورد بازدید خرابی نامعتبر است", http.StatusBadRequest)
					return
				}
				switch status {
				case "نیاز به بررسی", "سالم", "نیاز به تعمیر", "خرابی بحرانی":
				default:
					http.Error(w, "وضعیت یکی از موارد بازدید نامعتبر است", http.StatusBadRequest)
					return
				}
				if notes != "" {
					notes += "\n"
				}
				notes += "نتیجه بازدید مورد «" + target + "»: " + status
			}
		}
		args = append(args, strings.TrimSpace(r.FormValue("vaziat_kolli")), strings.TrimSpace(r.FormValue("tarikh_bazdid_badi")), visitor, notes, time.Now().UTC().Format(time.RFC3339), startTime, endTime, durationValue, userID)
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "خطای شروع ثبت بازدید", 500)
			return
		}
		defer tx.Rollback()
		var inspectionID int64
		err = tx.QueryRowContext(r.Context(), "INSERT INTO bazdid_pishgirane(kod_dastgah,nam_dastgah,tarikh,noe_bazdid,bearing_motor,tasme_coupling,filter_roghan,filter_hava,larzesh_motor,damaye_motor,ettesalat_bargh,roghan_gearbox,sistem_hydrolic,calibration_sensor,limit_switch_imeni,zanjir_tasme_naghale,tamizkari_gireskari,panel_bargh_control,vaziat_kolli,tarikh_bazdid_badi,bazresh_konande,tozihat,created_at,saat_shoro,saat_payan,modat_daghighe,bazresh_user_id) OUTPUT INSERTED.id VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,@p16,@p17,@p18,@p19,@p20,@p21,@p22,@p23,@p24,@p25,@p26,@p27)", args...).Scan(&inspectionID)
		if err == nil {
			for _, component := range activeComponents {
				status := strings.TrimSpace(r.FormValue(fmt.Sprintf("component_status_%d", component.ID)))
				switch status {
				case "سالم", "نیاز به تعمیر", "خرابی بحرانی", "نیاز به بررسی":
				default:
					status = "نیاز به بررسی"
					if r.FormValue(fmt.Sprintf("component_checked_%d", component.ID)) != "" {
						status = "سالم"
					}
				}
				notes := strings.TrimSpace(r.FormValue(fmt.Sprintf("component_notes_%d", component.ID)))
				if len([]rune(notes)) > 1000 {
					err = fmt.Errorf("component notes too long")
					break
				}
				_, err = tx.ExecContext(r.Context(), `INSERT INTO dbo.device_component_inspections(inspection_id,component_id,component_name,status,notes) VALUES(@p1,@p2,@p3,@p4,@p5)`, inspectionID, component.ID, component.Name, status, notes)
				if err == nil && status == "خرابی بحرانی" {
					_, err = tx.ExecContext(r.Context(), "UPDATE dbo.device_components SET is_critical=1 WHERE id=@p1 AND device_cod=@p2", component.ID, cod)
				}
				if err != nil {
					break
				}
			}
		}
		if err == nil && len(scheduleIDs) > 0 {
			for _, id := range scheduleIDs {
				var res sql.Result
				res, err = tx.ExecContext(r.Context(), "UPDATE dbo.device_inspection_schedule SET status=N'completed',completed_inspection_id=@p1,completed_at=SYSUTCDATETIME() WHERE id=@p2 AND device_cod=@p3 AND status IN (N'planned',N'due')", inspectionID, id, cod)
				if err != nil {
					break
				}
				affected, rowsErr := res.RowsAffected()
				if rowsErr != nil {
					err = rowsErr
					break
				}
				if affected == 0 {
					err = fmt.Errorf("schedule %d is not active or does not belong to device", id)
					break
				}
			}
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			http.Error(w, "ثبت بازدید پیشگیرانه یا تکمیل برنامه بازدید ناموفق بود", 500)
			return
		}
		if err := syncDeviceInspectionSchedule(r.Context(), db); err != nil {
			log.Printf("inspection schedule refresh after inspection failed for device %q: %v", cod, err)
		}
		if scheduleID > 0 {
			http.Redirect(w, r, "/devices/"+url.PathEscape(cod)+"/profile", http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/inspections/preventive", http.StatusSeeOther)
		}
		return
	}
	web.Render(w, "preventive_inspection_new.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken, "Today": jalali.TodayString(), "Checklist": checklist, "Users": users, "PrefillCod": r.URL.Query().Get("cod"), "PrefillName": r.URL.Query().Get("name"), "PrefillType": r.URL.Query().Get("type"), "PrefillComponentIDs": r.URL.Query().Get("components"), "PrefillScope": r.URL.Query().Get("scope"), "PrefillDiscipline": r.URL.Query().Get("discipline"), "PrefillTarget": r.URL.Query().Get("target"), "PrefillTargets": r.URL.Query()["target"], "PrefillVisitor": r.URL.Query().Get("visitor"), "PrefillScheduleID": r.URL.Query().Get("schedule_id"), "PrefillScheduleIDs": r.URL.Query()["schedule_id"], "PrefillNotes": r.URL.Query().Get("notes"), "StatusOptions": []string{"سالم", "نیاز به تعمیر", "متوقف", "مشروط"}})
}

// appendPreventiveInspectionProblem adds only inspection outcomes that require follow-up.
func appendPreventiveInspectionProblem(problems []string, name, status string) []string {
	name = strings.TrimSpace(name)
	status = strings.TrimSpace(status)
	if name == "" {
		return problems
	}
	switch status {
	case "نیاز به بررسی", "نیاز به تعمیر", "خرابی بحرانی":
		return append(problems, name)
	default:
		return problems
	}
}

func (h LegacyPageHandler) PreventiveList(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.preventive") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensureDeviceTypeSchema(r.Context(), db); err != nil {
		http.Error(w, "آماده‌سازی نوع مورد ناموفق بود", 500)
		return
	}
	if err := ensurePreventiveInspectionColumns(r, db); err != nil {
		http.Error(w, "آماده‌سازی ساختار بازدیدها ناموفق بود", 500)
		return
	}
	if err := ensureDeviceComponents(r, db); err != nil {
		log.Printf("preventive inspection list component schema failed: %v", err)
		http.Error(w, "آماده‌سازی نتایج قطعات بازدید ناموفق بود", 500)
		return
	}
	where := []string{"1=1"}
	args := []any{}
	addFilter := func(column, operator, value string) {
		args = append(args, value)
		where = append(where, fmt.Sprintf("%s %s @p%d", column, operator, len(args)))
	}
	if v := strings.TrimSpace(r.URL.Query().Get("device")); v != "" {
		addFilter("kod_dastgah", "LIKE", "%"+v+"%")
	}
	if v := strings.TrimSpace(r.URL.Query().Get("device_name")); v != "" {
		addFilter("nam_dastgah", "LIKE", "%"+v+"%")
	}
	if v := strings.TrimSpace(r.URL.Query().Get("from")); v != "" {
		addFilter("tarikh", ">=", v)
	}
	if v := strings.TrimSpace(r.URL.Query().Get("to")); v != "" {
		addFilter("tarikh", "<=", v)
	}
	q := "SELECT TOP 500 id,kod_dastgah,nam_dastgah,tarikh,noe_bazdid,vaziat_kolli,tarikh_bazdid_badi,bazresh_konande,tozihat,ISNULL(saat_shoro,''),ISNULL(saat_payan,''),modat_daghighe FROM dbo.bazdid_pishgirane WHERE EXISTS (SELECT 1 FROM dbo.dastgahjadid d WHERE d.cod=dbo.bazdid_pishgirane.kod_dastgah AND ISNULL(d.is_machine,1)=1) AND " + strings.Join(where, " AND ") + " ORDER BY id DESC"
	rows, err := db.QueryContext(r.Context(), q, args...)
	if err != nil {
		log.Printf("preventive inspection list query failed: %v", err)
		http.Error(w, "خطا در خواندن بازدیدها", 500)
		return
	}
	type Entry struct {
		ID                                                                                int64
		Cod, Name, Date, Type, Status, Next, Visitor, Notes, StartTime, EndTime, Duration string
		Problems                                                                          []string
	}
	var entries []Entry
	ids := make([]int64, 0, 500)
	byID := make(map[int64]int, 500)
	for rows.Next() {
		var e Entry
		var cod, name, date, typ, status, next, visitor, notes, startTime, endTime sql.NullString
		var duration sql.NullInt64
		if err := rows.Scan(&e.ID, &cod, &name, &date, &typ, &status, &next, &visitor, &notes, &startTime, &endTime, &duration); err != nil {
			rows.Close()
			log.Printf("preventive inspection list scan failed: %v", err)
			http.Error(w, "خطا در خواندن بازدیدها", 500)
			return
		}
		e.Cod, e.Name, e.Date, e.Type = cod.String, name.String, date.String, typ.String
		e.Status, e.Next, e.Visitor, e.Notes = status.String, next.String, visitor.String, notes.String
		e.StartTime, e.EndTime = startTime.String, endTime.String
		if duration.Valid {
			e.Duration = fmt.Sprintf("%02d:%02d", duration.Int64/60, duration.Int64%60)
		}
		_, targetResults := splitInspectionTargetResults(e.Notes)
		for _, result := range targetResults {
			e.Problems = appendPreventiveInspectionProblem(e.Problems, result.Target, result.Status)
		}
		byID[e.ID] = len(entries)
		ids = append(ids, e.ID)
		entries = append(entries, e)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		log.Printf("preventive inspection list iteration failed: %v", rowsErr)
		http.Error(w, "خطا در خواندن بازدیدها", 500)
		return
	}

	// Load all component outcomes for the visible page in one query (TOP 500
	// visits, safely below SQL Server's 2,100-parameter limit). Empty lists skip
	// the query, so a tenant with no visits is handled without special SQL.
	if len(ids) > 0 {
		placeholders := make([]string, len(ids))
		componentArgs := make([]any, len(ids))
		for i, id := range ids {
			placeholders[i] = fmt.Sprintf("@p%d", i+1)
			componentArgs[i] = id
		}
		componentQuery := "SELECT inspection_id,component_name,status FROM dbo.device_component_inspections WHERE inspection_id IN (" + strings.Join(placeholders, ",") + ") ORDER BY inspection_id,id"
		componentRows, queryErr := db.QueryContext(r.Context(), componentQuery, componentArgs...)
		if queryErr != nil {
			log.Printf("preventive inspection list component results query failed: %v", queryErr)
			http.Error(w, "خطا در خواندن نتایج قطعات بازدید", 500)
			return
		}
		for componentRows.Next() {
			var inspectionID int64
			var componentName, status sql.NullString
			if scanErr := componentRows.Scan(&inspectionID, &componentName, &status); scanErr != nil {
				componentRows.Close()
				log.Printf("preventive inspection list component scan failed: %v", scanErr)
				http.Error(w, "خطا در خواندن نتایج قطعات بازدید", 500)
				return
			}
			if index, ok := byID[inspectionID]; ok {
				entries[index].Problems = appendPreventiveInspectionProblem(entries[index].Problems, componentName.String, status.String)
			}
		}
		componentErr := componentRows.Err()
		componentRows.Close()
		if componentErr != nil {
			log.Printf("preventive inspection list component iteration failed: %v", componentErr)
			http.Error(w, "خطا در خواندن نتایج قطعات بازدید", 500)
			return
		}
	}
	web.Render(w, "preventive_inspection_list.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken, "Entries": entries, "Device": r.URL.Query().Get("device"), "DeviceName": r.URL.Query().Get("device_name"), "From": r.URL.Query().Get("from"), "To": r.URL.Query().Get("to")})
}
func (h LegacyPageHandler) PreventiveDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// Deleting inspection history is an administrator-only destructive action.
	if s.Role != "admin" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	idPart := strings.TrimSuffix(strings.TrimPrefix(path, "/inspections/preventive/"), "/delete")
	id, err := strconv.ParseInt(idPart, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "شناسه بازدید نامعتبر است", http.StatusBadRequest)
		return
	}
	if err := ensureDeviceComponents(r, db); err != nil {
		http.Error(w, "آماده‌سازی اطلاعات قطعات ناموفق بود", http.StatusInternalServerError)
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "شروع عملیات حذف ناموفق بود", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var cod, name, date, typ sql.NullString
	if err := tx.QueryRowContext(r.Context(), "SELECT kod_dastgah,nam_dastgah,tarikh,noe_bazdid FROM bazdid_pishgirane WHERE id=@p1", id).Scan(&cod, &name, &date, &typ); err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		log.Printf("preventive inspection delete lookup failed: id=%d err=%v", id, err)
		http.Error(w, "خواندن اطلاعات بازدید برای حذف ناموفق بود", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM dbo.device_component_inspections WHERE inspection_id=@p1", id); err != nil {
		log.Printf("preventive inspection component delete failed: id=%d err=%v", id, err)
		http.Error(w, "حذف نتایج قطعات بازدید ناموفق بود", http.StatusInternalServerError)
		return
	}
	result, err := tx.ExecContext(r.Context(), "DELETE FROM dbo.bazdid_pishgirane WHERE id=@p1", id)
	if err != nil {
		log.Printf("preventive inspection delete failed: id=%d err=%v", id, err)
		http.Error(w, "حذف بازدید ناموفق بود", http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "بررسی نتیجه حذف ناموفق بود", http.StatusInternalServerError)
		return
	}
	if affected == 0 {
		http.NotFound(w, r)
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("preventive inspection delete commit failed: id=%d err=%v", id, err)
		http.Error(w, "ثبت نهایی حذف ناموفق بود", http.StatusInternalServerError)
		return
	}
	log.Printf("audit event=preventive_inspection_deleted company=%q user_id=%d inspection_id=%d device_code=%q device_name=%q inspection_type=%q date=%q",
		s.CompanyName, s.UserID, id, cod.String, name.String, typ.String, date.String)
	http.Redirect(w, r, "/inspections/preventive", http.StatusSeeOther)
}

func (h LegacyPageHandler) PreventiveRecord(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.preventive") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensurePreventiveInspectionColumns(r, db); err != nil {
		http.Error(w, "آماده‌سازی ساختار بازدیدها ناموفق بود", 500)
		return
	}
	users, err := loadInspectionUsers(r, db)
	if err != nil {
		http.Error(w, "خواندن فهرست کاربران ناموفق بود", 500)
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/inspections/preventive/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	edit := len(parts) > 1 && parts[1] == "edit"
	if edit && s.Role != "admin" && s.Role != "reviewer" {
		http.Error(w, "forbidden", 403)
		return
	}
	if len(parts) > 1 && !edit {
		http.NotFound(w, r)
		return
	}
	checklist := []struct{ Key, Label string }{
		{"bearing_motor", "یاتاقان موتور"}, {"tasme_coupling", "تسمه / کوپلینگ"}, {"filter_roghan", "فیلتر روغن"}, {"filter_hava", "فیلتر هوا"},
		{"larzesh_motor", "لرزش موتور"}, {"damaye_motor", "دمای موتور"}, {"ettesalat_bargh", "اتصالات برق"}, {"roghan_gearbox", "روغن گیربکس"},
		{"sistem_hydrolic", "سیستم هیدرولیک"}, {"calibration_sensor", "کالیبراسیون سنسورها"}, {"limit_switch_imeni", "لیمیت‌سوئیچ و ایمنی"},
		{"zanjir_tasme_naghale", "زنجیر / تسمه نقاله"}, {"tamizkari_gireskari", "تمیزکاری و گریس‌کاری"}, {"panel_bargh_control", "تابلو برق و کنترل"},
	}
	if r.Method == http.MethodPost && edit {
		cod, name, date := strings.TrimSpace(r.FormValue("codedastgah")), strings.TrimSpace(r.FormValue("namdastgah")), strings.TrimSpace(r.FormValue("tarikh"))
		if cod == "" || name == "" || date == "" {
			http.Error(w, "کد دستگاه، نام دستگاه و تاریخ بازدید الزامی است", 400)
			return
		}
		var isMachine bool
		if err := db.QueryRowContext(r.Context(), "SELECT ISNULL(is_machine,1) FROM dbo.dastgahjadid WHERE cod=@p1", cod).Scan(&isMachine); err != nil || !isMachine {
			http.Error(w, "ویرایش بازدید فقط برای دستگاه‌های فعال مجاز است", 400)
			return
		}
		userID, parseErr := strconv.ParseInt(strings.TrimSpace(r.FormValue("bazresh_user_id")), 10, 64)
		if parseErr != nil || userID <= 0 {
			http.Error(w, "مسئول بازدید را از فهرست انتخاب کنید", 400)
			return
		}
		var visitor string
		if err = db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(LTRIM(RTRIM(full_name)),''),NULLIF(LTRIM(RTRIM(username)),'')) FROM dbo.users WHERE id=@p1", userID).Scan(&visitor); err != nil {
			http.Error(w, "مسئول انتخاب‌شده معتبر نیست", 400)
			return
		}
		startTime, endTime := strings.TrimSpace(r.FormValue("saat_shoro")), strings.TrimSpace(r.FormValue("saat_payan"))
		durationValue, _, durationErr := inspectionDuration(startTime, endTime)
		if durationErr != nil {
			http.Error(w, "ساعت شروع و پایان را درست وارد کنید", 400)
			return
		}
		args := []any{cod, name, date, strings.TrimSpace(r.FormValue("noe_bazdid"))}
		assignments := []string{"kod_dastgah=@p1", "nam_dastgah=@p2", "tarikh=@p3", "noe_bazdid=@p4"}
		args = append(args, strings.TrimSpace(r.FormValue("vaziat_kolli")), strings.TrimSpace(r.FormValue("tarikh_bazdid_badi")), visitor, strings.TrimSpace(r.FormValue("tozihat")), startTime, endTime, durationValue, userID, id)
		assignments = append(assignments,
			fmt.Sprintf("vaziat_kolli=@p%d", len(args)-8),
			fmt.Sprintf("tarikh_bazdid_badi=@p%d", len(args)-7),
			fmt.Sprintf("bazresh_konande=@p%d", len(args)-6),
			fmt.Sprintf("tozihat=@p%d", len(args)-5),
			fmt.Sprintf("saat_shoro=@p%d", len(args)-4),
			fmt.Sprintf("saat_payan=@p%d", len(args)-3),
			fmt.Sprintf("modat_daghighe=@p%d", len(args)-2),
			fmt.Sprintf("bazresh_user_id=@p%d", len(args)-1))
		_, err = db.ExecContext(r.Context(), "UPDATE bazdid_pishgirane SET "+strings.Join(assignments, ",")+" WHERE id=@p"+strconv.Itoa(len(args)), args...)
		if err != nil {
			http.Error(w, "ویرایش بازدید ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/inspections/preventive", http.StatusSeeOther)
		return
	}
	var entry = map[string]any{"VisitorUserID": int64(0)}
	var entryID int64
	var cod, name, date, typ, status, next, visitor, notes, startTime, endTime sql.NullString
	var duration, visitorUserID sql.NullInt64
	var flags [14]int64
	err = db.QueryRowContext(r.Context(), "SELECT id,kod_dastgah,nam_dastgah,tarikh,noe_bazdid,bearing_motor,tasme_coupling,filter_roghan,filter_hava,larzesh_motor,damaye_motor,ettesalat_bargh,roghan_gearbox,sistem_hydrolic,calibration_sensor,limit_switch_imeni,zanjir_tasme_naghale,tamizkari_gireskari,panel_bargh_control,vaziat_kolli,tarikh_bazdid_badi,bazresh_konande,tozihat,ISNULL(saat_shoro,''),ISNULL(saat_payan,''),modat_daghighe,bazresh_user_id FROM bazdid_pishgirane WHERE id=@p1 AND EXISTS (SELECT 1 FROM dbo.dastgahjadid d WHERE d.cod=bazdid_pishgirane.kod_dastgah AND ISNULL(d.is_machine,1)=1)", id).Scan(&entryID, &cod, &name, &date, &typ, &flags[0], &flags[1], &flags[2], &flags[3], &flags[4], &flags[5], &flags[6], &flags[7], &flags[8], &flags[9], &flags[10], &flags[11], &flags[12], &flags[13], &status, &next, &visitor, &notes, &startTime, &endTime, &duration, &visitorUserID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "خطا در خواندن بازدید", 500)
		return
	}
	entry["ID"] = entryID
	entry["Cod"], entry["Name"], entry["Date"], entry["Type"] = cod.String, name.String, date.String, typ.String
	entry["Status"], entry["Next"], entry["Visitor"] = status.String, next.String, visitor.String
	description, targetResults := splitInspectionTargetResults(notes.String)
	entry["Notes"] = description
	entry["StartTime"], entry["EndTime"] = startTime.String, endTime.String
	if duration.Valid {
		entry["Duration"] = fmt.Sprintf("%02d:%02d", duration.Int64/60, duration.Int64%60)
	}
	if visitorUserID.Valid {
		entry["VisitorUserID"] = visitorUserID.Int64
	} else {
		for _, u := range users {
			if u.Name == visitor.String {
				entry["VisitorUserID"] = u.ID
				break
			}
		}
	}
	for i, item := range checklist {
		entry[item.Key] = flags[i] != 0
	}
	if edit {
		web.Render(w, "preventive_inspection_edit.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "CSRFToken": s.CSRFToken, "Entry": entry, "Users": users, "Checklist": checklist, "StatusOptions": []string{"سالم", "نیاز به تعمیر", "متوقف", "مشروط"}})
		return
	}
	componentResults := []struct{ Name, Status, Notes string }{}
	if err := ensureDeviceComponents(r, db); err == nil {
		rows, qerr := db.QueryContext(r.Context(), "SELECT component_name,status,notes FROM dbo.device_component_inspections WHERE inspection_id=@p1 ORDER BY id", id)
		if qerr == nil {
			for rows.Next() {
				var x struct{ Name, Status, Notes string }
				if rows.Scan(&x.Name, &x.Status, &x.Notes) == nil {
					componentResults = append(componentResults, x)
				}
			}
			rows.Close()
		}
	}
	web.Render(w, "preventive_inspection_detail.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Entry": entry, "ComponentResults": componentResults, "TargetResults": targetResults, "Checklist": checklist, "CanEdit": s.Role == "admin" || s.Role == "reviewer", "CanDelete": s.Role == "admin"})
}

func (h LegacyPageHandler) PreventiveExport(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.preventive") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensurePreventiveInspectionColumns(r, db); err != nil {
		http.Error(w, "آماده‌سازی ساختار بازدیدها ناموفق بود", 500)
		return
	}
	where := []string{"1=1"}
	args := []any{}
	for _, f := range []struct{ Query, Column string }{{"device", "kod_dastgah"}, {"device_name", "nam_dastgah"}, {"from", "tarikh>="}, {"to", "tarikh<="}} {
		if v := strings.TrimSpace(r.URL.Query().Get(f.Query)); v != "" {
			column := f.Column
			if f.Query == "from" {
				column = "tarikh>="
			}
			if f.Query == "to" {
				column = "tarikh<="
			}
			if f.Query == "device" {
				column = "kod_dastgah"
			}
			if f.Query == "device_name" {
				column = "nam_dastgah"
			}
			if f.Query == "device" || f.Query == "device_name" {
				where = append(where, column+" LIKE @p"+strconv.Itoa(len(args)+1))
				args = append(args, "%"+v+"%")
			} else {
				where = append(where, column+" @p"+strconv.Itoa(len(args)+1))
				args = append(args, v)
			}
		}
	}
	cols := "id,tarikh,noe_bazdid,kod_dastgah,nam_dastgah,bearing_motor,tasme_coupling,filter_roghan,filter_hava,larzesh_motor,damaye_motor,ettesalat_bargh,roghan_gearbox,sistem_hydrolic,calibration_sensor,limit_switch_imeni,zanjir_tasme_naghale,tamizkari_gireskari,panel_bargh_control,vaziat_kolli,tarikh_bazdid_badi,bazresh_konande,tozihat,ISNULL(saat_shoro,''),ISNULL(saat_payan,''),modat_daghighe"
	rows, err := db.QueryContext(r.Context(), "SELECT "+cols+" FROM bazdid_pishgirane WHERE "+strings.Join(where, " AND ")+" ORDER BY tarikh ASC,id ASC", args...)
	if err != nil {
		http.Error(w, "خطا در آماده‌سازی خروجی", 500)
		return
	}
	defer rows.Close()
	headers := []string{"شناسه", "تاریخ", "نوع بازدید", "کد دستگاه", "نام دستگاه", "یاتاقان موتور", "تسمه / کوپلینگ", "فیلتر روغن", "فیلتر هوا", "لرزش موتور", "دمای موتور", "اتصالات برق", "روغن گیربکس", "سیستم هیدرولیک", "کالیبراسیون سنسورها", "لیمیت‌سوئیچ و ایمنی", "زنجیر / تسمه نقاله", "تمیزکاری و گریس‌کاری", "تابلو برق و کنترل", "وضعیت کلی", "تاریخ بازدید بعدی", "مسئول بازدید", "توضیحات", "ساعت شروع", "ساعت پایان", "مدت بازدید"}
	data := [][]string{}
	for rows.Next() {
		var id int64
		var date, typ, cod, name, status, next, visitor, notes, startTime, endTime sql.NullString
		var duration sql.NullInt64
		var flags [14]int64
		if err := rows.Scan(&id, &date, &typ, &cod, &name, &flags[0], &flags[1], &flags[2], &flags[3], &flags[4], &flags[5], &flags[6], &flags[7], &flags[8], &flags[9], &flags[10], &flags[11], &flags[12], &flags[13], &status, &next, &visitor, &notes, &startTime, &endTime, &duration); err != nil {
			http.Error(w, "خطا در خواندن خروجی", 500)
			return
		}
		row := []string{strconv.FormatInt(id, 10), date.String, typ.String, cod.String, name.String}
		for _, v := range flags {
			if v != 0 {
				row = append(row, "✓")
			} else {
				row = append(row, "")
			}
		}
		durationText := ""
		if duration.Valid {
			durationText = fmt.Sprintf("%02d:%02d", duration.Int64/60, duration.Int64%60)
		}
		row = append(row, status.String, next.String, visitor.String, notes.String, startTime.String, endTime.String, durationText)
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "خطا در خواندن خروجی", 500)
		return
	}
	xlsx, err := buildPassportXLSX(headers, data)
	if err != nil {
		http.Error(w, "ساخت فایل Excel ناموفق بود", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=preventive_inspections.xlsx")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xlsx)
}

func (h LegacyPageHandler) Contractors(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.contractors") {
		http.Error(w, "forbidden", 403)
		return
	}
	if r.Method == http.MethodPost {
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			http.Error(w, "نام مجری الزامی است", 400)
			return
		}
		var next int64
		if err = db.QueryRowContext(r.Context(), "SELECT ISNULL(MAX(cod),0)+1 FROM mojryjadid").Scan(&next); err != nil {
			http.Error(w, "خطا در تولید کد مجری", 500)
			return
		}
		if _, err = db.ExecContext(r.Context(), "INSERT INTO mojryjadid(cod,name) VALUES(@p1,@p2)", next, name); err != nil {
			http.Error(w, "ثبت مجری ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/contractors", http.StatusSeeOther)
		return
	}
	rows, err := db.QueryContext(r.Context(), "SELECT cod,name FROM mojryjadid ORDER BY cod")
	if err != nil {
		http.Error(w, "خطا در خواندن مجری‌ها", 500)
		return
	}
	defer rows.Close()
	type C struct {
		Cod  int64
		Name string
	}
	var cs []C
	var next int64
	for rows.Next() {
		var c C
		if rows.Scan(&c.Cod, &c.Name) == nil {
			cs = append(cs, c)
		}
	}
	_ = db.QueryRowContext(r.Context(), "SELECT ISNULL(MAX(cod),0)+1 FROM mojryjadid").Scan(&next)
	web.Render(w, "contractors.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Contractors": cs, "NextCod": next})
}

// seedCommonGoods adds a starter catalog once per company database. Existing goods are
// preserved; names already present are skipped and new numeric codes avoid all occupied codes.
func seedCommonGoods(r *http.Request, db *sql.DB) error {
	type seedItem struct{ Name, Unit string }
	items := []seedItem{
		{"بلبرینگ 6000", "عدد"},
		{"بلبرینگ 6001", "عدد"},
		{"بلبرینگ 6002", "عدد"},
		{"بلبرینگ 6003", "عدد"},
		{"بلبرینگ 6004", "عدد"},
		{"بلبرینگ 6005", "عدد"},
		{"بلبرینگ 6006", "عدد"},
		{"بلبرینگ 6007", "عدد"},
		{"بلبرینگ 6008", "عدد"},
		{"بلبرینگ 6009", "عدد"},
		{"بلبرینگ 6010", "عدد"},
		{"بلبرینگ 6200", "عدد"},
		{"بلبرینگ 6201", "عدد"},
		{"بلبرینگ 6202", "عدد"},
		{"بلبرینگ 6203", "عدد"},
		{"بلبرینگ 6204", "عدد"},
		{"بلبرینگ 6205", "عدد"},
		{"بلبرینگ 6206", "عدد"},
		{"بلبرینگ 6207", "عدد"},
		{"بلبرینگ 6208", "عدد"},
		{"بلبرینگ 6209", "عدد"},
		{"بلبرینگ 6210", "عدد"},
		{"بلبرینگ 6300", "عدد"},
		{"بلبرینگ 6301", "عدد"},
		{"بلبرینگ 6302", "عدد"},
		{"بلبرینگ 6303", "عدد"},
		{"بلبرینگ 6304", "عدد"},
		{"بلبرینگ 6305", "عدد"},
		{"بلبرینگ 6306", "عدد"},
		{"بلبرینگ 6307", "عدد"},
		{"بلبرینگ 6308", "عدد"},
		{"بلبرینگ 6309", "عدد"},
		{"بلبرینگ 6310", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7204", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7205", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7206", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7207", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7208", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7304", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7305", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7306", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7307", "عدد"},
		{"بلبرینگ تماس زاویه‌ای 7308", "عدد"},
		{"رولبرینگ مخروطی 32004", "عدد"},
		{"رولبرینگ مخروطی 32005", "عدد"},
		{"رولبرینگ مخروطی 32006", "عدد"},
		{"رولبرینگ مخروطی 32007", "عدد"},
		{"رولبرینگ مخروطی 32008", "عدد"},
		{"رولبرینگ مخروطی 32009", "عدد"},
		{"رولبرینگ مخروطی 30204", "عدد"},
		{"رولبرینگ مخروطی 30205", "عدد"},
		{"رولبرینگ مخروطی 30206", "عدد"},
		{"رولبرینگ مخروطی 30207", "عدد"},
		{"رولبرینگ مخروطی 30208", "عدد"},
		{"رولبرینگ مخروطی 30209", "عدد"},
		{"رولبرینگ NU204", "عدد"},
		{"رولبرینگ NU205", "عدد"},
		{"رولبرینگ NU206", "عدد"},
		{"رولبرینگ NU207", "عدد"},
		{"رولبرینگ NU208", "عدد"},
		{"رولبرینگ NU209", "عدد"},
		{"رولبرینگ NJ204", "عدد"},
		{"رولبرینگ NJ205", "عدد"},
		{"رولبرینگ NJ206", "عدد"},
		{"رولبرینگ NJ207", "عدد"},
		{"رولبرینگ N204", "عدد"},
		{"رولبرینگ N205", "عدد"},
		{"رولبرینگ N206", "عدد"},
		{"رولبرینگ بشکه‌ای 22205", "عدد"},
		{"رولبرینگ بشکه‌ای 22206", "عدد"},
		{"رولبرینگ بشکه‌ای 22207", "عدد"},
		{"رولبرینگ بشکه‌ای 22208", "عدد"},
		{"رولبرینگ بشکه‌ای 22209", "عدد"},
		{"رولبرینگ بشکه‌ای 22308", "عدد"},
		{"رولبرینگ بشکه‌ای 22309", "عدد"},
		{"رولبرینگ بشکه‌ای 22310", "عدد"},
		{"بلبرینگ 6202 2RS", "عدد"},
		{"بلبرینگ 6203 2RS", "عدد"},
		{"بلبرینگ 6204 2RS", "عدد"},
		{"بلبرینگ 6205 2RS", "عدد"},
		{"بلبرینگ 6206 2RS", "عدد"},
		{"بلبرینگ 6207 2RS", "عدد"},
		{"بلبرینگ 6208 2RS", "عدد"},
		{"بلبرینگ 6304 2RS", "عدد"},
		{"بلبرینگ 6305 2RS", "عدد"},
		{"بلبرینگ 6306 2RS", "عدد"},
		{"اورینگ NBR سایز 10", "عدد"},
		{"اورینگ NBR سایز 12", "عدد"},
		{"اورینگ NBR سایز 14", "عدد"},
		{"اورینگ NBR سایز 16", "عدد"},
		{"اورینگ NBR سایز 18", "عدد"},
		{"اورینگ NBR سایز 20", "عدد"},
		{"اورینگ NBR سایز 22", "عدد"},
		{"اورینگ NBR سایز 25", "عدد"},
		{"اورینگ NBR سایز 28", "عدد"},
		{"اورینگ NBR سایز 30", "عدد"},
		{"اورینگ NBR سایز 32", "عدد"},
		{"اورینگ NBR سایز 35", "عدد"},
		{"اورینگ NBR سایز 40", "عدد"},
		{"اورینگ NBR سایز 45", "عدد"},
		{"اورینگ NBR سایز 50", "عدد"},
		{"اورینگ NBR سایز 60", "عدد"},
		{"اورینگ وایتون سایز 10", "عدد"},
		{"اورینگ وایتون سایز 12", "عدد"},
		{"اورینگ وایتون سایز 16", "عدد"},
		{"اورینگ وایتون سایز 20", "عدد"},
		{"اورینگ وایتون سایز 25", "عدد"},
		{"اورینگ وایتون سایز 30", "عدد"},
		{"اورینگ وایتون سایز 35", "عدد"},
		{"اورینگ وایتون سایز 40", "عدد"},
		{"اورینگ وایتون سایز 50", "عدد"},
		{"کاسه نمد 20×35×7", "عدد"},
		{"کاسه نمد 25×40×7", "عدد"},
		{"کاسه نمد 30×42×7", "عدد"},
		{"کاسه نمد 30×47×7", "عدد"},
		{"کاسه نمد 35×52×7", "عدد"},
		{"کاسه نمد 40×55×7", "عدد"},
		{"کاسه نمد 40×62×8", "عدد"},
		{"کاسه نمد 45×65×8", "عدد"},
		{"کاسه نمد 50×72×8", "عدد"},
		{"کاسه نمد 55×80×8", "عدد"},
		{"کاسه نمد 60×80×8", "عدد"},
		{"کاسه نمد 60×85×10", "عدد"},
		{"کاسه نمد 70×90×10", "عدد"},
		{"کاسه نمد 80×100×10", "عدد"},
		{"پکینگ هیدرولیک قطر 20 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 25 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 32 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 40 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 50 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 63 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 80 میلی‌متر", "عدد"},
		{"پکینگ هیدرولیک قطر 100 میلی‌متر", "عدد"},
		{"پیچ آلن M6", "عدد"},
		{"پیچ آلن M8", "عدد"},
		{"پیچ آلن M10", "عدد"},
		{"پیچ آلن M12", "عدد"},
		{"پیچ آلن M14", "عدد"},
		{"پیچ آلن M16", "عدد"},
		{"پیچ آلن M20", "عدد"},
		{"پیچ آلن M24", "عدد"},
		{"مهره M6", "عدد"},
		{"مهره M8", "عدد"},
		{"مهره M10", "عدد"},
		{"مهره M12", "عدد"},
		{"مهره M14", "عدد"},
		{"مهره M16", "عدد"},
		{"مهره M20", "عدد"},
		{"مهره M24", "عدد"},
		{"واشر تخت M6", "عدد"},
		{"واشر تخت M8", "عدد"},
		{"واشر تخت M10", "عدد"},
		{"واشر تخت M12", "عدد"},
		{"واشر تخت M16", "عدد"},
		{"واشر تخت M20", "عدد"},
		{"واشر فنری M6", "عدد"},
		{"واشر فنری M8", "عدد"},
		{"واشر فنری M10", "عدد"},
		{"واشر فنری M12", "عدد"},
		{"واشر فنری M16", "عدد"},
		{"واشر فنری M20", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 6", "عدد"},
		{"فیتینگ زانویی پنوماتیک 6", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 6", "عدد"},
		{"فیتینگ Y پنوماتیک 6", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 6 به 4", "عدد"},
		{"مغزی پنوماتیک دنده 6", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 8", "عدد"},
		{"فیتینگ زانویی پنوماتیک 8", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 8", "عدد"},
		{"فیتینگ Y پنوماتیک 8", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 8 به 6", "عدد"},
		{"مغزی پنوماتیک دنده 8", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 10", "عدد"},
		{"فیتینگ زانویی پنوماتیک 10", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 10", "عدد"},
		{"فیتینگ Y پنوماتیک 10", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 10 به 8", "عدد"},
		{"مغزی پنوماتیک دنده 10", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 12", "عدد"},
		{"فیتینگ زانویی پنوماتیک 12", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 12", "عدد"},
		{"فیتینگ Y پنوماتیک 12", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 12 به 10", "عدد"},
		{"مغزی پنوماتیک دنده 12", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 14", "عدد"},
		{"فیتینگ زانویی پنوماتیک 14", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 14", "عدد"},
		{"فیتینگ Y پنوماتیک 14", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 14 به 12", "عدد"},
		{"مغزی پنوماتیک دنده 14", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 16", "عدد"},
		{"فیتینگ زانویی پنوماتیک 16", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 16", "عدد"},
		{"فیتینگ Y پنوماتیک 16", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 16 به 12", "عدد"},
		{"مغزی پنوماتیک دنده 16", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/8 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/8 به 8", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/8 به 10", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/8 به 12", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/4 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/4 به 8", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/4 به 10", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/4 به 12", "عدد"},
		{"فیتینگ پنوماتیک دنده 3/8 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده 3/8 به 8", "عدد"},
		{"فیتینگ پنوماتیک دنده 3/8 به 10", "عدد"},
		{"فیتینگ پنوماتیک دنده 3/8 به 12", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/2 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/2 به 8", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/2 به 10", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/2 به 12", "عدد"},
		{"فیتینگ هیدرولیک دنده 1/8", "عدد"},
		{"فیتینگ هیدرولیک دنده 1/4", "عدد"},
		{"فیتینگ هیدرولیک دنده 3/8", "عدد"},
		{"فیتینگ هیدرولیک دنده 1/2", "عدد"},
		{"فیتینگ هیدرولیک دنده 3/4", "عدد"},
		{"فیتینگ هیدرولیک دنده 1 اینچ", "عدد"},
		{"فیتینگ هیدرولیک 1/4 به 6", "عدد"},
		{"فیتینگ هیدرولیک 1/4 به 8", "عدد"},
		{"فیتینگ هیدرولیک 1/4 به 10", "عدد"},
		{"فیتینگ هیدرولیک 1/4 به 12", "عدد"},
		{"فیتینگ هیدرولیک 3/8 به 6", "عدد"},
		{"فیتینگ هیدرولیک 3/8 به 8", "عدد"},
		{"فیتینگ هیدرولیک 3/8 به 10", "عدد"},
		{"فیتینگ هیدرولیک 3/8 به 12", "عدد"},
		{"فیتینگ هیدرولیک 1/2 به 6", "عدد"},
		{"فیتینگ هیدرولیک 1/2 به 8", "عدد"},
		{"فیتینگ هیدرولیک 1/2 به 10", "عدد"},
		{"فیتینگ هیدرولیک 1/2 به 12", "عدد"},
		{"شلنگ پنوماتیک 6 میلی‌متر", "متر"},
		{"شلنگ پنوماتیک 8 میلی‌متر", "متر"},
		{"شلنگ پنوماتیک 10 میلی‌متر", "متر"},
		{"شلنگ پنوماتیک 12 میلی‌متر", "متر"},
		{"شیر برقی پنوماتیک 1/4 دوحالته 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 1/4 5/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 1/4 3/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 1/4 دوحالته 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 1/4 5/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 1/4 3/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 3/8 دوحالته 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 3/8 5/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 3/8 3/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 3/8 دوحالته 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 3/8 5/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 3/8 3/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 1/2 دوحالته 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 1/2 5/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 1/2 3/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 1/2 دوحالته 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 1/2 5/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 1/2 3/2 220 ولت AC", "عدد"},
		{"شیر برقی هیدرولیک 1/4 24 ولت DC", "عدد"},
		{"شیر برقی هیدرولیک 1/4 220 ولت AC", "عدد"},
		{"شیر برقی هیدرولیک 3/8 24 ولت DC", "عدد"},
		{"شیر برقی هیدرولیک 3/8 220 ولت AC", "عدد"},
		{"شیر برقی هیدرولیک 1/2 24 ولت DC", "عدد"},
		{"شیر برقی هیدرولیک 1/2 220 ولت AC", "عدد"},
		{"شیر برقی هیدرولیک 3/4 24 ولت DC", "عدد"},
		{"شیر برقی هیدرولیک 3/4 220 ولت AC", "عدد"},
		{"شیر برقی هیدرولیک 1 اینچ 24 ولت DC", "عدد"},
		{"شیر برقی هیدرولیک 1 اینچ 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 3/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 3/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 5/2 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 5/2 220 ولت AC", "عدد"},
		{"شیر برقی پنوماتیک 5/3 24 ولت DC", "عدد"},
		{"شیر برقی پنوماتیک 5/3 220 ولت AC", "عدد"},
		{"کنتاکتور 9 آمپر", "عدد"},
		{"کنتاکتور 12 آمپر", "عدد"},
		{"کنتاکتور 18 آمپر", "عدد"},
		{"کنتاکتور 25 آمپر", "عدد"},
		{"کنتاکتور 32 آمپر", "عدد"},
		{"کنتاکتور 40 آمپر", "عدد"},
		{"کنتاکتور 50 آمپر", "عدد"},
		{"کنتاکتور 65 آمپر", "عدد"},
		{"کنتاکتور 80 آمپر", "عدد"},
		{"کنتاکتور 95 آمپر", "عدد"},
		{"رله حرارتی 1-1.6 آمپر", "عدد"},
		{"رله حرارتی 1.6-2.5 آمپر", "عدد"},
		{"رله حرارتی 2.5-4 آمپر", "عدد"},
		{"رله حرارتی 4-6 آمپر", "عدد"},
		{"رله حرارتی 5.5-8 آمپر", "عدد"},
		{"رله حرارتی 7-10 آمپر", "عدد"},
		{"رله حرارتی 9-13 آمپر", "عدد"},
		{"رله حرارتی 12-18 آمپر", "عدد"},
		{"رله حرارتی 17-25 آمپر", "عدد"},
		{"رله حرارتی 23-32 آمپر", "عدد"},
		{"رله کمکی 24 ولت DC", "عدد"},
		{"رله کمکی 220 ولت AC", "عدد"},
		{"فیوز مینیاتوری 1 پل 6 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 10 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 16 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 20 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 32 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 16 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 25 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 32 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 40 آمپر", "عدد"},
		{"سنسور القایی M12 PNP NO", "عدد"},
		{"سنسور القایی M12 PNP NC", "عدد"},
		{"سنسور القایی M12 NPN NO", "عدد"},
		{"سنسور القایی M12 NPN NC", "عدد"},
		{"سنسور القایی M18 PNP NO", "عدد"},
		{"سنسور القایی M18 PNP NC", "عدد"},
		{"سنسور القایی M18 NPN NO", "عدد"},
		{"سنسور القایی M18 NPN NC", "عدد"},
		{"سنسور القایی M30 PNP NO", "عدد"},
		{"سنسور القایی M30 PNP NC", "عدد"},
		{"سنسور القایی M30 NPN NO", "عدد"},
		{"سنسور القایی M30 NPN NC", "عدد"},
		{"شاسی قرمز", "عدد"},
		{"شاسی سبز", "عدد"},
		{"شاسی زرد", "عدد"},
		{"شاسی مشکی", "عدد"},
		{"شاسی اضطراری قارچی", "عدد"},
		{"لیمیت سوئیچ اهرمی", "عدد"},
		{"لیمیت سوئیچ غلطکی", "عدد"},
		{"میکروسوئیچ اهرمی", "عدد"},
		{"میکروسوئیچ غلطکی", "عدد"},
		{"فن تابلو برق 24 ولت DC", "عدد"},
		{"فن تابلو برق 220 ولت AC", "عدد"},
		{"کابل برق مسی 6 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 10 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 16 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 25 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 35 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 50 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 70 میلی‌متر مربع", "متر"},
		{"کابل برق مسی 95 میلی‌متر مربع", "متر"},
		{"سیم افشان 0.75 میلی‌متر مربع", "متر"},
		{"سیم افشان 1 میلی‌متر مربع", "متر"},
		{"سیم افشان 1.5 میلی‌متر مربع", "متر"},
		{"سیم افشان 2.5 میلی‌متر مربع", "متر"},
		{"سیم افشان 4 میلی‌متر مربع", "متر"},
		{"سیم افشان 6 میلی‌متر مربع", "متر"},
		{"سیم افشان 10 میلی‌متر مربع", "متر"},
		{"تسمه تایمینگ عرض 6 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 8 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 10 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 13 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 16 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 20 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 25 میلی‌متر", "عدد"},
		{"تسمه تایمینگ عرض 32 میلی‌متر", "عدد"},
		{"تسمه صنعتی A-32", "عدد"},
		{"تسمه صنعتی A-40", "عدد"},
		{"تسمه صنعتی A-45", "عدد"},
		{"تسمه صنعتی A-50", "عدد"},
		{"تسمه صنعتی B-32", "عدد"},
		{"تسمه صنعتی B-40", "عدد"},
		{"تسمه صنعتی B-45", "عدد"},
		{"تسمه صنعتی B-50", "عدد"},
		{"تسمه صنعتی C-50", "عدد"},
		{"تسمه صنعتی C-60", "عدد"},
		{"کوپلینگ انعطاف‌پذیر سایز 6", "عدد"},
		{"کوپلینگ انعطاف‌پذیر سایز 8", "عدد"},
		{"کوپلینگ انعطاف‌پذیر سایز 10", "عدد"},
		{"کوپلینگ انعطاف‌پذیر سایز 12", "عدد"},
		{"کوپلینگ انعطاف‌پذیر سایز 16", "عدد"},
		{"کوپلینگ انعطاف‌پذیر سایز 20", "عدد"},
		{"فیلتر روغن هیدرولیک", "عدد"},
		{"فیلتر هوای کمپرسور", "عدد"},
		{"فیلتر پنوماتیک 1/4", "عدد"},
		{"فیلتر پنوماتیک 1/2", "عدد"},
		{"رگلاتور پنوماتیک 1/4", "عدد"},
		{"رگلاتور پنوماتیک 1/2", "عدد"},
		{"واحد مراقبت پنوماتیک 1/4", "عدد"},
		{"واحد مراقبت پنوماتیک 1/2", "عدد"},
		{"گریس صنعتی", "کیلوگرم"},
		{"روغن هیدرولیک", "لیتر"},
		{"روغن راهنما ماشین ابزار", "لیتر"},
		{"روغن اسپیندل", "لیتر"},
		{"نوار تفلون", "عدد"},
		{"الکترود جوشکاری 2.5", "کیلوگرم"},
		{"الکترود جوشکاری 3.2", "کیلوگرم"},
		{"صفحه برش 115", "عدد"},
		{"صفحه ساب 115", "عدد"},
		{"سنگ سنباده 200", "عدد"},
		{"پیچ هواگیری هیدرولیک 6", "عدد"},
		{"پیچ هواگیری هیدرولیک 8", "عدد"},
		{"پیچ هواگیری هیدرولیک 10", "عدد"},
		{"پیچ هواگیری هیدرولیک 12", "عدد"},
		{"پیچ هواگیری هیدرولیک 16", "عدد"},
		{"کاسه گریس‌خور مستقیم", "عدد"},
		{"گریس‌خور زاویه‌ای", "عدد"},
		{"خار فنری داخلی", "عدد"},
		{"خار فنری خارجی", "عدد"},
		{"خار شفت", "عدد"},
		{"خار داخل شیار", "عدد"},
		{"شیر یک‌طرفه هیدرولیک", "عدد"},
		{"شیر کنترل دبی هیدرولیک", "عدد"},
		{"شیر فشارشکن هیدرولیک", "عدد"},
		{"مانومتر هیدرولیک 0 تا 100 بار", "عدد"},
		{"مانومتر هیدرولیک 0 تا 250 بار", "عدد"},
		{"مانومتر پنوماتیک 0 تا 10 بار", "عدد"},
		{"اتصال سریع پنوماتیک", "عدد"},
		{"کوپلینگ سریع هیدرولیک", "عدد"},
		{"شلنگ هیدرولیک فشارقوی", "متر"},
		{"بست شلنگ هیدرولیک", "عدد"},
		{"بست کمربندی پلاستیکی", "عدد"},
		{"ترمینال برق", "عدد"},
		{"فیوز شیشه‌ای", "عدد"},
		{"رله حالت جامد SSR", "عدد"},
		{"منبع تغذیه 24 ولت DC", "عدد"},
		{"پل دیود", "عدد"},
		{"مقاومت ترمز درایو", "عدد"},
		{"باتری PLC", "عدد"},
		{"کانکتور سنسور M12", "عدد"},
		{"کانکتور سنسور M8", "عدد"},
		{"بلبرینگ 6000 ZZ", "عدد"},
		{"بلبرینگ 6001 ZZ", "عدد"},
		{"بلبرینگ 6002 ZZ", "عدد"},
		{"بلبرینگ 6003 ZZ", "عدد"},
		{"بلبرینگ 6004 ZZ", "عدد"},
		{"بلبرینگ 6005 ZZ", "عدد"},
		{"بلبرینگ 6006 ZZ", "عدد"},
		{"بلبرینگ 6007 ZZ", "عدد"},
		{"بلبرینگ 6008 ZZ", "عدد"},
		{"بلبرینگ 6009 ZZ", "عدد"},
		{"بلبرینگ 6010 ZZ", "عدد"},
		{"بلبرینگ 6200 ZZ", "عدد"},
		{"بلبرینگ 6201 ZZ", "عدد"},
		{"بلبرینگ 6202 ZZ", "عدد"},
		{"بلبرینگ 6203 ZZ", "عدد"},
		{"بلبرینگ 6204 ZZ", "عدد"},
		{"بلبرینگ 6205 ZZ", "عدد"},
		{"بلبرینگ 6206 ZZ", "عدد"},
		{"بلبرینگ 6207 ZZ", "عدد"},
		{"بلبرینگ 6208 ZZ", "عدد"},
		{"بلبرینگ 6209 ZZ", "عدد"},
		{"بلبرینگ 6210 ZZ", "عدد"},
		{"بلبرینگ 6300 ZZ", "عدد"},
		{"بلبرینگ 6301 ZZ", "عدد"},
		{"بلبرینگ 6302 ZZ", "عدد"},
		{"بلبرینگ 6303 ZZ", "عدد"},
		{"بلبرینگ 6304 ZZ", "عدد"},
		{"بلبرینگ 6305 ZZ", "عدد"},
		{"بلبرینگ 6306 ZZ", "عدد"},
		{"بلبرینگ 6307 ZZ", "عدد"},
		{"بلبرینگ 6308 ZZ", "عدد"},
		{"بلبرینگ 6309 ZZ", "عدد"},
		{"بلبرینگ 6310 ZZ", "عدد"},
		{"بلبرینگ خودتنظیم 1204", "عدد"},
		{"بلبرینگ خودتنظیم 1205", "عدد"},
		{"بلبرینگ خودتنظیم 1206", "عدد"},
		{"بلبرینگ خودتنظیم 1207", "عدد"},
		{"بلبرینگ خودتنظیم 1208", "عدد"},
		{"بلبرینگ خودتنظیم 1304", "عدد"},
		{"بلبرینگ خودتنظیم 1305", "عدد"},
		{"بلبرینگ خودتنظیم 1306", "عدد"},
		{"بلبرینگ خودتنظیم 1307", "عدد"},
		{"بلبرینگ کف‌گرد 51104", "عدد"},
		{"بلبرینگ کف‌گرد 51105", "عدد"},
		{"بلبرینگ کف‌گرد 51106", "عدد"},
		{"بلبرینگ کف‌گرد 51107", "عدد"},
		{"بلبرینگ کف‌گرد 51108", "عدد"},
		{"بلبرینگ کف‌گرد 51204", "عدد"},
		{"بلبرینگ کف‌گرد 51205", "عدد"},
		{"بلبرینگ کف‌گرد 51206", "عدد"},
		{"بلبرینگ کف‌گرد 51207", "عدد"},
		{"رولبرینگ سوزنی HK0810", "عدد"},
		{"رولبرینگ سوزنی HK1010", "عدد"},
		{"رولبرینگ سوزنی HK1210", "عدد"},
		{"رولبرینگ سوزنی HK1512", "عدد"},
		{"رولبرینگ سوزنی HK2016", "عدد"},
		{"رولبرینگ سوزنی NK15/16", "عدد"},
		{"رولبرینگ سوزنی NK20/16", "عدد"},
		{"رولبرینگ سوزنی NK25/20", "عدد"},
		{"رولبرینگ سوزنی NK30/20", "عدد"},
		{"بوش برنزی قطر 10", "عدد"},
		{"بوش برنزی قطر 12", "عدد"},
		{"بوش برنزی قطر 15", "عدد"},
		{"بوش برنزی قطر 20", "عدد"},
		{"بوش برنزی قطر 25", "عدد"},
		{"بوش برنزی قطر 30", "عدد"},
		{"بوش برنزی قطر 35", "عدد"},
		{"بوش برنزی قطر 40", "عدد"},
		{"بوش برنزی قطر 50", "عدد"},
		{"بوش گرافیتی قطر 20", "عدد"},
		{"بوش گرافیتی قطر 25", "عدد"},
		{"بوش گرافیتی قطر 30", "عدد"},
		{"بوش راهنمای قالب قطر 10", "عدد"},
		{"بوش راهنمای قالب قطر 12", "عدد"},
		{"بوش راهنمای قالب قطر 16", "عدد"},
		{"بوش راهنمای قالب قطر 20", "عدد"},
		{"بوش راهنمای قالب قطر 25", "عدد"},
		{"کوپلینگ فلزی فک‌دار", "عدد"},
		{"کوپلینگ آلومینیومی انعطاف‌پذیر", "عدد"},
		{"کوپلینگ زنجیری", "عدد"},
		{"کوپلینگ دنده‌ای", "عدد"},
		{"کوپلینگ لاستیکی", "عدد"},
		{"توپی کوپلینگ سایز 6", "عدد"},
		{"توپی کوپلینگ سایز 8", "عدد"},
		{"توپی کوپلینگ سایز 10", "عدد"},
		{"توپی کوپلینگ سایز 12", "عدد"},
		{"توپی کوپلینگ سایز 14", "عدد"},
		{"توپی کوپلینگ سایز 16", "عدد"},
		{"توپی کوپلینگ سایز 20", "عدد"},
		{"مغزی شفت کلیدخور", "عدد"},
		{"خار فنری شفت 10", "عدد"},
		{"خار فنری شفت 12", "عدد"},
		{"خار فنری شفت 15", "عدد"},
		{"خار فنری شفت 20", "عدد"},
		{"خار فنری شفت 25", "عدد"},
		{"پولی تسمه A تک‌شیار", "عدد"},
		{"پولی تسمه A دوشیار", "عدد"},
		{"پولی تسمه B تک‌شیار", "عدد"},
		{"پولی تسمه B دوشیار", "عدد"},
		{"پولی تایمینگ HTD 5M", "عدد"},
		{"پولی تایمینگ HTD 8M", "عدد"},
		{"زنجیر صنعتی شماره 40", "عدد"},
		{"زنجیر صنعتی شماره 50", "عدد"},
		{"زنجیر صنعتی شماره 60", "عدد"},
		{"لینک زنجیر صنعتی شماره 40", "عدد"},
		{"لینک زنجیر صنعتی شماره 50", "عدد"},
		{"لینک زنجیر صنعتی شماره 60", "عدد"},
		{"پیچ آلن M3", "عدد"},
		{"پیچ آلن M4", "عدد"},
		{"پیچ آلن M5", "عدد"},
		{"پیچ آلن M18", "عدد"},
		{"پیچ آلن M22", "عدد"},
		{"پیچ آلن M30", "عدد"},
		{"پیچ شش‌گوش M6", "عدد"},
		{"پیچ شش‌گوش M8", "عدد"},
		{"پیچ شش‌گوش M10", "عدد"},
		{"پیچ شش‌گوش M12", "عدد"},
		{"پیچ شش‌گوش M16", "عدد"},
		{"پیچ شش‌گوش M20", "عدد"},
		{"پیچ شش‌گوش M24", "عدد"},
		{"پیچ شش‌گوش M30", "عدد"},
		{"پیچ مغزی آلن M4", "عدد"},
		{"پیچ مغزی آلن M5", "عدد"},
		{"پیچ مغزی آلن M6", "عدد"},
		{"پیچ مغزی آلن M8", "عدد"},
		{"پیچ مغزی آلن M10", "عدد"},
		{"پیچ مغزی آلن M12", "عدد"},
		{"پیچ دوسر رزوه M8", "عدد"},
		{"پیچ دوسر رزوه M10", "عدد"},
		{"پیچ دوسر رزوه M12", "عدد"},
		{"مهره قفلی M6", "عدد"},
		{"مهره قفلی M8", "عدد"},
		{"مهره قفلی M10", "عدد"},
		{"مهره قفلی M12", "عدد"},
		{"مهره قفلی M16", "عدد"},
		{"مهره فلنج‌دار M8", "عدد"},
		{"مهره فلنج‌دار M10", "عدد"},
		{"مهره فلنج‌دار M12", "عدد"},
		{"واشر تخت M3", "عدد"},
		{"واشر تخت M4", "عدد"},
		{"واشر تخت M5", "عدد"},
		{"واشر تخت M14", "عدد"},
		{"واشر تخت M24", "عدد"},
		{"واشر فنری M3", "عدد"},
		{"واشر فنری M4", "عدد"},
		{"واشر فنری M5", "عدد"},
		{"واشر فنری M14", "عدد"},
		{"واشر فنری M24", "عدد"},
		{"رول‌پلاک صنعتی 6", "عدد"},
		{"رول‌پلاک صنعتی 8", "عدد"},
		{"رول‌پلاک صنعتی 10", "عدد"},
		{"مهره پرچی M4", "عدد"},
		{"مهره پرچی M5", "عدد"},
		{"مهره پرچی M6", "عدد"},
		{"مهره پرچی M8", "عدد"},
		{"اورینگ NBR سایز 6", "عدد"},
		{"اورینگ NBR سایز 8", "عدد"},
		{"اورینگ NBR سایز 9", "عدد"},
		{"اورینگ NBR سایز 11", "عدد"},
		{"اورینگ NBR سایز 13", "عدد"},
		{"اورینگ NBR سایز 15", "عدد"},
		{"اورینگ NBR سایز 17", "عدد"},
		{"اورینگ NBR سایز 19", "عدد"},
		{"اورینگ NBR سایز 21", "عدد"},
		{"اورینگ NBR سایز 24", "عدد"},
		{"اورینگ NBR سایز 26", "عدد"},
		{"اورینگ NBR سایز 27", "عدد"},
		{"اورینگ NBR سایز 29", "عدد"},
		{"اورینگ NBR سایز 33", "عدد"},
		{"اورینگ NBR سایز 38", "عدد"},
		{"اورینگ NBR سایز 42", "عدد"},
		{"اورینگ NBR سایز 48", "عدد"},
		{"اورینگ NBR سایز 55", "عدد"},
		{"اورینگ NBR سایز 65", "عدد"},
		{"اورینگ وایتون سایز 15", "عدد"},
		{"اورینگ وایتون سایز 18", "عدد"},
		{"اورینگ وایتون سایز 22", "عدد"},
		{"اورینگ وایتون سایز 28", "عدد"},
		{"اورینگ وایتون سایز 32", "عدد"},
		{"اورینگ وایتون سایز 45", "عدد"},
		{"کاسه نمد 12×22×5", "عدد"},
		{"کاسه نمد 15×24×5", "عدد"},
		{"کاسه نمد 17×30×7", "عدد"},
		{"کاسه نمد 20×30×7", "عدد"},
		{"کاسه نمد 25×35×7", "عدد"},
		{"کاسه نمد 25×42×7", "عدد"},
		{"کاسه نمد 28×40×7", "عدد"},
		{"کاسه نمد 30×40×7", "عدد"},
		{"کاسه نمد 35×47×7", "عدد"},
		{"کاسه نمد 35×50×8", "عدد"},
		{"کاسه نمد 40×60×8", "عدد"},
		{"کاسه نمد 45×60×8", "عدد"},
		{"کاسه نمد 50×65×8", "عدد"},
		{"کاسه نمد 50×70×8", "عدد"},
		{"کاسه نمد 55×75×8", "عدد"},
		{"کاسه نمد 60×90×10", "عدد"},
		{"کاسه نمد 65×90×10", "عدد"},
		{"کاسه نمد 70×95×10", "عدد"},
		{"کاسه نمد 75×100×10", "عدد"},
		{"کاسه نمد 80×110×10", "عدد"},
		{"واشر مسی آب‌بندی M8", "عدد"},
		{"واشر مسی آب‌بندی M10", "عدد"},
		{"واشر مسی آب‌بندی M12", "عدد"},
		{"واشر مسی آب‌بندی M14", "عدد"},
		{"واشر مسی آب‌بندی M16", "عدد"},
		{"نوار آب‌بندی تفلون صنعتی", "عدد"},
		{"چسب آب‌بندی رزوه", "عدد"},
		{"چسب قفل رزوه متوسط", "عدد"},
		{"چسب قفل رزوه قوی", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/8 به 4", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/8 به 5", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/4 به 4", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/4 به 5", "عدد"},
		{"فیتینگ پنوماتیک دنده 3/8 به 4", "عدد"},
		{"فیتینگ پنوماتیک دنده 3/8 به 5", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/2 به 4", "عدد"},
		{"فیتینگ پنوماتیک دنده 1/2 به 5", "عدد"},
		{"فیتینگ پنوماتیک دنده M5 به 4", "عدد"},
		{"فیتینگ پنوماتیک دنده M5 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده M6 به 4", "عدد"},
		{"فیتینگ پنوماتیک دنده M6 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده M10 به 6", "عدد"},
		{"فیتینگ پنوماتیک دنده M10 به 8", "عدد"},
		{"فیتینگ پنوماتیک دنده M12 به 8", "عدد"},
		{"فیتینگ پنوماتیک دنده M12 به 10", "عدد"},
		{"فیتینگ پنوماتیک دنده M14 به 10", "عدد"},
		{"فیتینگ پنوماتیک دنده M14 به 12", "عدد"},
		{"فیتینگ مستقیم پنوماتیک 4", "عدد"},
		{"فیتینگ زانویی پنوماتیک 4", "عدد"},
		{"فیتینگ سه‌راهی پنوماتیک 4", "عدد"},
		{"فیتینگ Y پنوماتیک 4", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 8 به 4", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 10 به 6", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 12 به 6", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 12 به 8", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 16 به 8", "عدد"},
		{"فیتینگ تبدیل پنوماتیک 16 به 10", "عدد"},
		{"شیر دستی قطع و وصل پنوماتیک 1/4", "عدد"},
		{"شیر دستی قطع و وصل پنوماتیک 3/8", "عدد"},
		{"شیر دستی قطع و وصل پنوماتیک 1/2", "عدد"},
		{"شیر یک‌طرفه پنوماتیک 1/4", "عدد"},
		{"شیر یک‌طرفه پنوماتیک 3/8", "عدد"},
		{"شیر یک‌طرفه پنوماتیک 1/2", "عدد"},
		{"صداخفه‌کن پنوماتیک 1/8", "عدد"},
		{"صداخفه‌کن پنوماتیک 1/4", "عدد"},
		{"صداخفه‌کن پنوماتیک 3/8", "عدد"},
		{"صداخفه‌کن پنوماتیک 1/2", "عدد"},
		{"شیر تخلیه اتوماتیک فیلتر پنوماتیک", "عدد"},
		{"جک پنوماتیک قطر 16 کورس 50", "عدد"},
		{"جک پنوماتیک قطر 20 کورس 50", "عدد"},
		{"جک پنوماتیک قطر 25 کورس 100", "عدد"},
		{"جک پنوماتیک قطر 32 کورس 100", "عدد"},
		{"جک پنوماتیک قطر 40 کورس 100", "عدد"},
		{"جک پنوماتیک قطر 50 کورس 100", "عدد"},
		{"جک پنوماتیک کامپکت قطر 20", "عدد"},
		{"جک پنوماتیک کامپکت قطر 32", "عدد"},
		{"جک پنوماتیک راهنما‌دار قطر 25", "عدد"},
		{"جک پنوماتیک راهنما‌دار قطر 32", "عدد"},
		{"بوبین شیر برقی پنوماتیک 24 ولت DC", "عدد"},
		{"بوبین شیر برقی پنوماتیک 220 ولت AC", "عدد"},
		{"شلنگ پنوماتیک 4 میلی‌متر", "متر"},
		{"شلنگ پنوماتیک 5 میلی‌متر", "متر"},
		{"شلنگ پنوماتیک 14 میلی‌متر", "متر"},
		{"شلنگ پنوماتیک 16 میلی‌متر", "متر"},
		{"پمپ هیدرولیک دنده‌ای", "عدد"},
		{"پمپ هیدرولیک پیستونی", "عدد"},
		{"پمپ هیدرولیک پره‌ای", "عدد"},
		{"پمپ روغن‌کاری مرکزی", "عدد"},
		{"پمپ خنک‌کار ماشین ابزار", "عدد"},
		{"فیلتر برگشت هیدرولیک", "عدد"},
		{"فیلتر مکش هیدرولیک", "عدد"},
		{"فیلتر فشار هیدرولیک", "عدد"},
		{"المنت فیلتر هیدرولیک 10 میکرون", "عدد"},
		{"المنت فیلتر هیدرولیک 25 میکرون", "عدد"},
		{"المنت فیلتر هیدرولیک برگشت", "عدد"},
		{"شیر کنترل جهت هیدرولیک 4/3", "عدد"},
		{"شیر کنترل جهت هیدرولیک 4/2", "عدد"},
		{"شیر کنترل جهت هیدرولیک 4/3 سایز NG6", "عدد"},
		{"شیر کنترل جهت هیدرولیک 4/3 سایز NG10", "عدد"},
		{"شیر تناسبی هیدرولیک", "عدد"},
		{"شیر کنترل دبی یک‌طرفه هیدرولیک", "عدد"},
		{"شیر نگهدارنده بار هیدرولیک", "عدد"},
		{"شیر ضدضربه هیدرولیک", "عدد"},
		{"آکومولاتور هیدرولیک", "عدد"},
		{"کیسه آکومولاتور هیدرولیک", "عدد"},
		{"مانومتر هیدرولیک 0 تا 400 بار", "عدد"},
		{"مانومتر هیدرولیک 0 تا 600 بار", "عدد"},
		{"ترانسمیتر فشار هیدرولیک 0 تا 250 بار", "عدد"},
		{"سوئیچ فشار هیدرولیک", "عدد"},
		{"سنسور سطح روغن هیدرولیک", "عدد"},
		{"نشانگر سطح روغن مخزن", "عدد"},
		{"دماسنج روغن هیدرولیک", "عدد"},
		{"رادیاتور روغن هیدرولیک", "عدد"},
		{"خنک‌کن روغن آب‌خنک", "عدد"},
		{"جک هیدرولیک قطر 32", "عدد"},
		{"جک هیدرولیک قطر 40", "عدد"},
		{"جک هیدرولیک قطر 50", "عدد"},
		{"جک هیدرولیک قطر 63", "عدد"},
		{"جک هیدرولیک قطر 80", "عدد"},
		{"جک هیدرولیک قطر 100", "عدد"},
		{"سرشیلنگ هیدرولیک 1/4", "عدد"},
		{"سرشیلنگ هیدرولیک 3/8", "عدد"},
		{"سرشیلنگ هیدرولیک 1/2", "عدد"},
		{"سرشیلنگ هیدرولیک 3/4", "عدد"},
		{"مهره و سرشیلنگ هیدرولیک", "عدد"},
		{"کوپلینگ سریع هیدرولیک 1/4", "عدد"},
		{"کوپلینگ سریع هیدرولیک 3/8", "عدد"},
		{"کوپلینگ سریع هیدرولیک 1/2", "عدد"},
		{"آب‌بند جک هیدرولیک قطر 40", "عدد"},
		{"آب‌بند جک هیدرولیک قطر 50", "عدد"},
		{"آب‌بند جک هیدرولیک قطر 63", "عدد"},
		{"آب‌بند جک هیدرولیک قطر 80", "عدد"},
		{"شیلنگ هیدرولیک 1/4 فشارقوی", "متر"},
		{"شیلنگ هیدرولیک 3/8 فشارقوی", "متر"},
		{"شیلنگ هیدرولیک 1/2 فشارقوی", "متر"},
		{"شیلنگ هیدرولیک 3/4 فشارقوی", "متر"},
		{"روغن هیدرولیک ISO VG 32", "لیتر"},
		{"روغن هیدرولیک ISO VG 46", "لیتر"},
		{"روغن هیدرولیک ISO VG 68", "لیتر"},
		{"روغن اسلایدوی ISO VG 220", "لیتر"},
		{"روغن دنده صنعتی ISO VG 150", "لیتر"},
		{"روغن دنده صنعتی ISO VG 220", "لیتر"},
		{"روغن دنده صنعتی ISO VG 320", "لیتر"},
		{"روغن کمپرسور", "لیتر"},
		{"روغن پنوماتیک", "لیتر"},
		{"روغن برش", "لیتر"},
		{"مایع آب‌صابون ماشین‌کاری", "لیتر"},
		{"ضدیخ صنعتی مدار خنک‌کاری", "لیتر"},
		{"کنتاکتور 6 آمپر", "عدد"},
		{"کنتاکتور 16 آمپر", "عدد"},
		{"کنتاکتور 22 آمپر", "عدد"},
		{"کنتاکتور 38 آمپر", "عدد"},
		{"کنتاکتور 100 آمپر", "عدد"},
		{"کنتاکتور 115 آمپر", "عدد"},
		{"کنتاکتور 150 آمپر", "عدد"},
		{"بلوک کمکی کنتاکتور 1NO+1NC", "عدد"},
		{"بلوک کمکی کنتاکتور 2NO", "عدد"},
		{"بوبین کنتاکتور 24 ولت DC", "عدد"},
		{"بوبین کنتاکتور 24 ولت AC", "عدد"},
		{"بوبین کنتاکتور 110 ولت AC", "عدد"},
		{"بوبین کنتاکتور 220 ولت AC", "عدد"},
		{"رله حرارتی 0.4-0.63 آمپر", "عدد"},
		{"رله حرارتی 0.63-1 آمپر", "عدد"},
		{"رله حرارتی 32-40 آمپر", "عدد"},
		{"رله حرارتی 37-50 آمپر", "عدد"},
		{"رله کنترل فاز", "عدد"},
		{"رله کنترل سطح مایعات", "عدد"},
		{"رله تایمر مولتی‌رنج", "عدد"},
		{"رله زمانی تأخیر در وصل", "عدد"},
		{"رله زمانی تأخیر در قطع", "عدد"},
		{"رله واسط 24 ولت DC 8 پایه", "عدد"},
		{"رله واسط 24 ولت DC 14 پایه", "عدد"},
		{"پایه رله 8 پایه", "عدد"},
		{"پایه رله 14 پایه", "عدد"},
		{"فیوز مینیاتوری 1 پل 2 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 4 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 25 آمپر", "عدد"},
		{"فیوز مینیاتوری 1 پل 40 آمپر", "عدد"},
		{"فیوز مینیاتوری 2 پل 10 آمپر", "عدد"},
		{"فیوز مینیاتوری 2 پل 16 آمپر", "عدد"},
		{"فیوز مینیاتوری 2 پل 32 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 10 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 20 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 50 آمپر", "عدد"},
		{"فیوز مینیاتوری 3 پل 63 آمپر", "عدد"},
		{"کلید حرارتی موتور 1.6-2.5 آمپر", "عدد"},
		{"کلید حرارتی موتور 4-6.3 آمپر", "عدد"},
		{"کلید حرارتی موتور 6-10 آمپر", "عدد"},
		{"کلید حرارتی موتور 9-14 آمپر", "عدد"},
		{"کلید حرارتی موتور 13-18 آمپر", "عدد"},
		{"کلید حرارتی موتور 17-23 آمپر", "عدد"},
		{"کلید محافظ جان 2 پل 25 آمپر", "عدد"},
		{"کلید محافظ جان 2 پل 40 آمپر", "عدد"},
		{"کلید محافظ جان 4 پل 40 آمپر", "عدد"},
		{"کلید محافظ جان 4 پل 63 آمپر", "عدد"},
		{"فیوز سیلندری 10×38", "عدد"},
		{"پایه فیوز سیلندری 10×38", "عدد"},
		{"فیوز NH00", "عدد"},
		{"پایه فیوز NH00", "عدد"},
		{"محافظ اضافه ولتاژ تابلو برق", "عدد"},
		{"چراغ سیگنال سبز 22 میلی‌متر", "عدد"},
		{"چراغ سیگنال قرمز 22 میلی‌متر", "عدد"},
		{"چراغ سیگنال زرد 22 میلی‌متر", "عدد"},
		{"چراغ سیگنال سفید 22 میلی‌متر", "عدد"},
		{"کلید سلکتوری دوحالته", "عدد"},
		{"کلید سلکتوری سه‌حالته", "عدد"},
		{"کلید گردان اصلی تابلو", "عدد"},
		{"شستی استارت سبز", "عدد"},
		{"شستی استپ قرمز", "عدد"},
		{"کنتاکت کمکی NO شستی", "عدد"},
		{"کنتاکت کمکی NC شستی", "عدد"},
		{"ترمینال ریلی 2.5 میلی‌متر", "عدد"},
		{"ترمینال ریلی 4 میلی‌متر", "عدد"},
		{"ترمینال ارت", "عدد"},
		{"ترمینال نول", "عدد"},
		{"ریل مینیاتوری تابلو", "عدد"},
		{"داکت سیم‌کشی 25×25", "عدد"},
		{"داکت سیم‌کشی 40×40", "عدد"},
		{"داکت سیم‌کشی 60×60", "عدد"},
		{"گلند کابل M16", "عدد"},
		{"گلند کابل M20", "عدد"},
		{"گلند کابل M25", "عدد"},
		{"گلند کابل M32", "عدد"},
		{"سرسیم وایرشو 0.75", "عدد"},
		{"سرسیم وایرشو 1.5", "عدد"},
		{"سرسیم وایرشو 2.5", "عدد"},
		{"سرسیم وایرشو 4", "عدد"},
		{"سرسیم حلقوی M4", "عدد"},
		{"سرسیم حلقوی M6", "عدد"},
		{"سرسیم دوشاخ M4", "عدد"},
		{"سرسیم دوشاخ M6", "عدد"},
		{"بست انتهایی ترمینال", "عدد"},
		{"شمش مسی تابلو برق", "عدد"},
		{"سنسور القایی M8 PNP NO", "عدد"},
		{"سنسور القایی M8 PNP NC", "عدد"},
		{"سنسور القایی M8 NPN NO", "عدد"},
		{"سنسور القایی M8 NPN NC", "عدد"},
		{"سنسور خازنی M18 PNP", "عدد"},
		{"سنسور خازنی M30 PNP", "عدد"},
		{"سنسور نوری رفلکتوری 24 ولت", "عدد"},
		{"سنسور نوری یک‌طرفه 24 ولت", "عدد"},
		{"رفلکتور سنسور نوری", "عدد"},
		{"سنسور مغناطیسی جک پنوماتیک", "عدد"},
		{"سنسور فشار پنوماتیک 0 تا 10 بار", "عدد"},
		{"سنسور فشار دیجیتال پنوماتیک", "عدد"},
		{"سنسور دما PT100", "عدد"},
		{"ترموکوپل نوع K", "عدد"},
		{"ترموستات تابلو برق", "عدد"},
		{"انکودر افزایشی 1024 پالس", "عدد"},
		{"انکودر افزایشی 2500 پالس", "عدد"},
		{"کانکتور انکودر 12 پین", "عدد"},
		{"کابل انکودر شیلددار", "عدد"},
		{"کابل پروفی‌باس", "عدد"},
		{"کانکتور پروفی‌باس", "عدد"},
		{"کابل شبکه صنعتی اترنت", "عدد"},
		{"کانکتور RJ45 صنعتی", "عدد"},
		{"سوئیچ شبکه صنعتی 5 پورت", "عدد"},
		{"منبع تغذیه 24 ولت DC 2.5 آمپر", "عدد"},
		{"منبع تغذیه 24 ولت DC 5 آمپر", "عدد"},
		{"منبع تغذیه 24 ولت DC 10 آمپر", "عدد"},
		{"باتری PLC لیتیمی 3 ولت", "عدد"},
		{"باتری PLC 3.6 ولت", "عدد"},
		{"باتری بکاپ CNC", "عدد"},
		{"کارت رله PLC", "عدد"},
		{"کارت ورودی دیجیتال PLC", "عدد"},
		{"کارت خروجی دیجیتال PLC", "عدد"},
		{"کارت ورودی آنالوگ PLC", "عدد"},
		{"کارت خروجی آنالوگ PLC", "عدد"},
		{"فن درایو 24 ولت DC", "عدد"},
		{"فن درایو 48 ولت DC", "عدد"},
		{"فن درایو 220 ولت AC", "عدد"},
		{"فیلتر فن تابلو برق", "عدد"},
		{"مقاومت ترمز درایو 1 کیلووات", "عدد"},
		{"مقاومت ترمز درایو 2 کیلووات", "عدد"},
		{"مقاومت ترمز درایو 5 کیلووات", "عدد"},
		{"کابل سروو موتور", "عدد"},
		{"کانکتور سروو موتور", "عدد"},
		{"کانکتور پاور CNC", "عدد"},
		{"فیوز سریع نیمه‌هادی", "عدد"},
		{"ماژول IGBT درایو", "عدد"},
		{"رله ایمنی دوکاناله", "عدد"},
		{"کلید ایمنی درب دستگاه", "عدد"},
		{"سوئیچ مغناطیسی ایمنی", "عدد"},
		{"چراغ برجکی سبز", "عدد"},
		{"چراغ برجکی زرد", "عدد"},
		{"چراغ برجکی قرمز", "عدد"},
		{"بیزر 24 ولت DC", "عدد"},
		{"مبدل 24 به 5 ولت DC", "عدد"},
		{"مته HSS قطر 3 میلی‌متر", "عدد"},
		{"مته HSS قطر 4 میلی‌متر", "عدد"},
		{"مته HSS قطر 5 میلی‌متر", "عدد"},
		{"مته HSS قطر 6 میلی‌متر", "عدد"},
		{"مته HSS قطر 8 میلی‌متر", "عدد"},
		{"مته HSS قطر 10 میلی‌متر", "عدد"},
		{"مته HSS قطر 12 میلی‌متر", "عدد"},
		{"مته HSS قطر 14 میلی‌متر", "عدد"},
		{"مته HSS قطر 16 میلی‌متر", "عدد"},
		{"مته کبالت قطر 4 میلی‌متر", "عدد"},
		{"مته کبالت قطر 6 میلی‌متر", "عدد"},
		{"مته کبالت قطر 8 میلی‌متر", "عدد"},
		{"مته کبالت قطر 10 میلی‌متر", "عدد"},
		{"مته کبالت قطر 12 میلی‌متر", "عدد"},
		{"مته مرغک شماره 1", "عدد"},
		{"مته مرغک شماره 2", "عدد"},
		{"مته مرغک شماره 3", "عدد"},
		{"قلاویز دستی M4", "عدد"},
		{"قلاویز دستی M5", "عدد"},
		{"قلاویز دستی M6", "عدد"},
		{"قلاویز دستی M8", "عدد"},
		{"قلاویز دستی M10", "عدد"},
		{"قلاویز دستی M12", "عدد"},
		{"قلاویز ماشینی M4", "عدد"},
		{"قلاویز ماشینی M5", "عدد"},
		{"قلاویز ماشینی M6", "عدد"},
		{"قلاویز ماشینی M8", "عدد"},
		{"قلاویز ماشینی M10", "عدد"},
		{"قلاویز ماشینی M12", "عدد"},
		{"حدیده M6", "عدد"},
		{"حدیده M8", "عدد"},
		{"حدیده M10", "عدد"},
		{"حدیده M12", "عدد"},
		{"قلم تراشکاری CNMG", "عدد"},
		{"قلم تراشکاری TNMG", "عدد"},
		{"قلم تراشکاری DNMG", "عدد"},
		{"قلم تراشکاری VNMG", "عدد"},
		{"قلم تراشکاری WNMG", "عدد"},
		{"اینسرت فرزکاری APKT", "عدد"},
		{"اینسرت فرزکاری SEKT", "عدد"},
		{"اینسرت فرزکاری RPMT", "عدد"},
		{"اینسرت رزوه‌زنی 16ER", "عدد"},
		{"اینسرت رزوه‌زنی 16IR", "عدد"},
		{"هلدر تراشکاری خارجی", "عدد"},
		{"هلدر تراشکاری داخلی", "عدد"},
		{"هلدر اینسرت رزوه‌زنی", "عدد"},
		{"هلدر فرز انگشتی", "عدد"},
		{"کولت ER16", "عدد"},
		{"کولت ER20", "عدد"},
		{"کولت ER25", "عدد"},
		{"کولت ER32", "عدد"},
		{"کولت ER40", "عدد"},
		{"مهره کولت ER32", "عدد"},
		{"مهره کولت ER40", "عدد"},
		{"آچار کولت ER32", "عدد"},
		{"تیغچه برشکاری CNC", "عدد"},
		{"تیغچه شیارزنی CNC", "عدد"},
		{"فرز انگشتی HSS قطر 6", "عدد"},
		{"فرز انگشتی HSS قطر 8", "عدد"},
		{"فرز انگشتی HSS قطر 10", "عدد"},
		{"فرز انگشتی کارباید قطر 6", "عدد"},
		{"فرز انگشتی کارباید قطر 8", "عدد"},
		{"فرز انگشتی کارباید قطر 10", "عدد"},
		{"فرز انگشتی کارباید قطر 12", "عدد"},
		{"مته مرغک CNC", "عدد"},
		{"سه‌نظام تراشکاری 160 میلی‌متر", "عدد"},
		{"سه‌نظام تراشکاری 200 میلی‌متر", "عدد"},
		{"فک سه‌نظام نرم", "عدد"},
		{"فک سه‌نظام سخت", "عدد"},
		{"دنباله مورس MT2", "عدد"},
		{"دنباله مورس MT3", "عدد"},
		{"دنباله مورس MT4", "عدد"},
		{"آچار سه‌نظام", "عدد"},
		{"سنگ سنباده 150", "عدد"},
		{"سنگ سنباده 250", "عدد"},
		{"سنگ سنباده 300", "عدد"},
		{"صفحه برش 180", "عدد"},
		{"صفحه ساب 180", "عدد"},
		{"صفحه برش استیل 115", "عدد"},
		{"صفحه پولیش نمدی", "عدد"},
		{"نمد پولیش", "عدد"},
		{"سنباده نواری عرض 50", "عدد"},
		{"سنباده نواری عرض 75", "عدد"},
		{"سنباده دیسکی قطر 150", "عدد"},
		{"فرچه سیمی کاسه‌ای", "عدد"},
		{"فرچه سیمی تخت", "عدد"},
		{"اسپری روان‌کننده صنعتی", "عدد"},
		{"اسپری تمیزکننده کنتاکت", "عدد"},
		{"اسپری زنگ‌بر", "عدد"},
		{"تسمه صنعتی A-25", "عدد"},
		{"تسمه صنعتی A-28", "عدد"},
		{"تسمه صنعتی A-35", "عدد"},
		{"تسمه صنعتی A-55", "عدد"},
		{"تسمه صنعتی A-60", "عدد"},
		{"تسمه صنعتی B-25", "عدد"},
		{"تسمه صنعتی B-28", "عدد"},
		{"تسمه صنعتی B-35", "عدد"},
		{"تسمه صنعتی B-55", "عدد"},
		{"تسمه صنعتی B-60", "عدد"},
		{"تسمه صنعتی C-40", "عدد"},
		{"تسمه صنعتی C-45", "عدد"},
		{"تسمه صنعتی C-55", "عدد"},
		{"تسمه صنعتی C-65", "عدد"},
		{"تسمه صنعتی C-70", "عدد"},
		{"تسمه تایمینگ HTD 5M عرض 15", "عدد"},
		{"تسمه تایمینگ HTD 5M عرض 20", "عدد"},
		{"تسمه تایمینگ HTD 8M عرض 20", "عدد"},
		{"تسمه تایمینگ HTD 8M عرض 30", "عدد"},
		{"تسمه تایمینگ PU عرض 10", "عدد"},
		{"تسمه تایمینگ PU عرض 15", "عدد"},
		{"تسمه نقاله صنعتی", "عدد"},
		{"تسمه تخت انتقال نیرو", "عدد"},
		{"زنجیر صنعتی شماره 08B", "عدد"},
		{"زنجیر صنعتی شماره 10B", "عدد"},
		{"زنجیر صنعتی شماره 12B", "عدد"},
		{"لینک زنجیر صنعتی 08B", "عدد"},
		{"لینک زنجیر صنعتی 10B", "عدد"},
		{"لینک زنجیر صنعتی 12B", "عدد"},
		{"چرخ‌دنده ساده مدول 2", "عدد"},
		{"چرخ‌دنده ساده مدول 3", "عدد"},
		{"چرخ‌دنده ساده مدول 4", "عدد"},
		{"چرخ‌دنده حلزونی", "عدد"},
		{"ماردون گیربکس", "عدد"},
		{"بلبرینگ گیربکس", "عدد"},
		{"کاسه نمد گیربکس", "عدد"},
		{"واشر درپوش گیربکس", "عدد"},
		{"روغن گیربکس صنعتی", "عدد"},
		{"گریس نسوز پایه لیتیوم", "عدد"},
		{"گریس پایه کلسیم", "عدد"},
		{"گریس مولیبدن", "عدد"},
		{"گریس بلبرینگ دور بالا", "عدد"},
		{"روغن کمپرسور اسکرو", "عدد"},
		{"فیلتر روغن کمپرسور", "عدد"},
		{"فیلتر هوا کمپرسور", "عدد"},
		{"فیلتر سپراتور کمپرسور", "عدد"},
		{"تسمه کمپرسور", "عدد"},
		{"شیر تخلیه کندانس کمپرسور", "عدد"},
		{"شیر یک‌طرفه کمپرسور", "عدد"},
		{"شلنگ تخلیه کمپرسور", "عدد"},
		{"سیم افشان 0.5 میلی‌متر مربع", "عدد"},
		{"سیم افشان 16 میلی‌متر مربع", "عدد"},
		{"کابل برق 4×1.5 میلی‌متر مربع", "عدد"},
		{"کابل برق 4×2.5 میلی‌متر مربع", "عدد"},
		{"کابل برق 4×4 میلی‌متر مربع", "عدد"},
		{"کابل برق 4×6 میلی‌متر مربع", "عدد"},
		{"کابل برق 4×10 میلی‌متر مربع", "عدد"},
		{"کابل فرمان 4 رشته", "عدد"},
		{"کابل فرمان 8 رشته", "عدد"},
		{"کابل فرمان 12 رشته", "عدد"},
		{"کابل شیلددار 2 رشته", "عدد"},
		{"کابل شیلددار 4 رشته", "عدد"},
		{"کابل سنسور 3 رشته", "عدد"},
		{"کابل سنسور 4 رشته", "عدد"},
		{"کابل نسوز سیلیکونی", "عدد"},
		{"لوله فلکسی سایز 16", "عدد"},
		{"لوله فلکسی سایز 20", "عدد"},
		{"لوله فلکسی سایز 25", "عدد"},
		{"لوله فلکسی سایز 32", "عدد"},
		{"گلند فلکسی سایز 16", "عدد"},
		{"گلند فلکسی سایز 20", "عدد"},
		{"گلند فلکسی سایز 25", "عدد"},
		{"نوار چسب برق", "عدد"},
		{"نوار آپارات", "عدد"},
		{"وایرشو دوبل 1.5", "عدد"},
		{"وایرشو دوبل 2.5", "عدد"},
		{"سرسیم سوزنی 1.5", "عدد"},
		{"سرسیم سوزنی 2.5", "عدد"},
		{"سرکابل مسی 16", "عدد"},
		{"سرکابل مسی 25", "عدد"},
		{"سرکابل مسی 35", "عدد"},
		{"سرکابل مسی 50", "عدد"},
		{"شینه ارت مسی", "عدد"},
		{"فنر تابلو برق", "عدد"},
		{"قفل درب تابلو برق", "عدد"},
		{"فیلتر هواکش CNC", "عدد"},
		{"فیلتر روغن اسپیندل", "عدد"},
		{"فیلتر مایع خنک‌کار CNC", "عدد"},
		{"فیلتر جداکننده روغن و آب", "عدد"},
		{"پمپ لیفت روغن‌گیر", "عدد"},
		{"اسکیمر روغن سطحی", "عدد"},
		{"نازل آب‌صابون قابل تنظیم", "عدد"},
		{"نازل خنک‌کاری فلزی", "عدد"},
		{"تیغه برف‌پاک‌کن کاور CNC", "عدد"},
		{"تیغه وایپر راهنمای خطی", "عدد"},
		{"روغن روانکاری ریل CNC", "عدد"},
		{"گریس روانکاری ریل خطی", "عدد"},
		{"واحد روانکاری مرکزی CNC", "عدد"},
		{"پمپ روانکاری CNC", "عدد"},
		{"توزیع‌کننده روغن‌کاری چندخروجی", "عدد"},
		{"میکروسوئیچ درب CNC", "عدد"},
		{"لامپ LED داخل دستگاه CNC", "عدد"},
		{"لامپ سیگنال ماشین ابزار", "عدد"},
		{"باتری انکودر سروو", "عدد"},
		{"کابل موتور اسپیندل", "عدد"},
		{"فن خنک‌کن موتور اسپیندل", "عدد"},
		{"بلبرینگ اسپیندل دقیق", "عدد"},
		{"کولت اسپیندل", "عدد"},
		{"مهره کشش ابزار CNC", "عدد"},
		{"فنر دیسکی ابزارگیر", "عدد"},
		{"چنگک ابزارگیر CNC", "عدد"},
		{"سنسور حضور ابزار", "عدد"},
		{"سنسور موقعیت محور CNC", "عدد"},
		{"پوشش تلسکوپی راهنمای خطی", "عدد"},
		{"واشر آب‌بندی پمپ خنک‌کار", "عدد"},
		{"پمپ خنک‌کار غوطه‌ور", "عدد"},
		{"نازل شست‌وشوی قطعه", "عدد"},
		{"شلنگ آب صنعتی 1/2", "متر"},
		{"شلنگ آب صنعتی 3/4", "متر"},
		{"شلنگ آب صنعتی 1 اینچ", "متر"},
		{"شیر توپی برنجی 1/4", "عدد"},
		{"شیر توپی برنجی 1/2", "عدد"},
		{"شیر توپی برنجی 3/4", "عدد"},
		{"شیر توپی برنجی 1 اینچ", "عدد"},
		{"شیر یک‌طرفه برنجی 1/2", "عدد"},
		{"شیر یک‌طرفه برنجی 3/4", "عدد"},
		{"شیر فلکه 1/2", "عدد"},
		{"شیر فلکه 3/4", "عدد"},
		{"شیر فلکه 1 اینچ", "عدد"},
		{"صافی آب 1/2", "عدد"},
		{"صافی آب 3/4", "عدد"},
		{"صافی آب 1 اینچ", "عدد"},
		{"اتصال گالوانیزه مغزی 1/2", "عدد"},
		{"اتصال گالوانیزه زانویی 1/2", "عدد"},
		{"اتصال گالوانیزه سه‌راهی 1/2", "عدد"},
		{"اتصال گالوانیزه مغزی 3/4", "عدد"},
		{"اتصال گالوانیزه زانویی 3/4", "عدد"},
		{"اتصال گالوانیزه سه‌راهی 3/4", "عدد"},
		{"بست لوله فلزی 1/2", "عدد"},
		{"بست لوله فلزی 3/4", "عدد"},
		{"بست لوله فلزی 1 اینچ", "عدد"},
		{"نوار درزگیر صنعتی", "عدد"},
		{"چسب سیلیکون صنعتی", "عدد"},
		{"چسب اپوکسی دوجزئی", "عدد"},
		{"چسب فوری صنعتی", "عدد"},
		{"اسپری روانکار زنجیر", "عدد"},
		{"پارچه تنظیف صنعتی", "عدد"},
		{"دستکش کار صنعتی", "عدد"},
		{"عینک ایمنی", "عدد"},
		{"ماسک تنفسی صنعتی", "عدد"},
		{"گوشی صداگیر", "عدد"},
		{"کفش ایمنی", "عدد"},
		{"شیلد محافظ صورت", "عدد"},
	}
	tx, err := db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `IF OBJECT_ID('dbo.industrial_goods_seed','U') IS NULL CREATE TABLE dbo.industrial_goods_seed (seed_key NVARCHAR(100) NOT NULL PRIMARY KEY, seeded_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME())`); err != nil {
		return err
	}
	var seeded int
	if err = tx.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM dbo.industrial_goods_seed WHERE seed_key=@p1", "common_parts_v3").Scan(&seeded); err != nil {
		return err
	}
	if seeded > 0 {
		return tx.Commit()
	}
	nextCode := 1001
	for _, item := range items {
		var exists int
		if err = tx.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM kalajadid WHERE LOWER(REPLACE(REPLACE(REPLACE(REPLACE(LTRIM(RTRIM(name)), N' ', N''), NCHAR(160), N''), N'ي', N'ی'), N'ك', N'ک'))=LOWER(REPLACE(REPLACE(REPLACE(REPLACE(LTRIM(RTRIM(@p1)), N' ', N''), NCHAR(160), N''), N'ي', N'ی'), N'ك', N'ک'))", item.Name).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		for {
			var occupied int
			code := strconv.Itoa(nextCode)
			if err = tx.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM kalajadid WHERE LTRIM(RTRIM(cod))=@p1", code).Scan(&occupied); err != nil {
				return err
			}
			if occupied == 0 {
				if _, err = tx.ExecContext(r.Context(), "INSERT INTO kalajadid(cod,name,vahed) VALUES(@p1,@p2,@p3)", code, item.Name, item.Unit); err != nil {
					return err
				}
				nextCode++
				break
			}
			nextCode++
		}
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO dbo.industrial_goods_seed(seed_key) VALUES(@p1)", "common_parts_v3"); err != nil {
		return err
	}
	return tx.Commit()
}

func nextGoodsCodeFromUsed(used []int64) string {
	candidate := int64(1001)
	sort.Slice(used, func(i, j int) bool { return used[i] < used[j] })
	for _, code := range used {
		if code < candidate {
			continue
		}
		if code == candidate {
			candidate++
			continue
		}
		if code > candidate {
			break
		}
	}
	return strconv.FormatInt(candidate, 10)
}

func nextGoodsCode(ctx context.Context, db *sql.DB) (string, error) {
	rows, err := db.QueryContext(ctx, "SELECT TRY_CONVERT(BIGINT, LTRIM(RTRIM(cod))) FROM kalajadid WHERE TRY_CONVERT(BIGINT, LTRIM(RTRIM(cod))) >= 1001 ORDER BY TRY_CONVERT(BIGINT, LTRIM(RTRIM(cod)))")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	used := make([]int64, 0)
	for rows.Next() {
		var code int64
		if err := rows.Scan(&code); err != nil {
			return "", err
		}
		used = append(used, code)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return nextGoodsCodeFromUsed(used), nil
}

func (h LegacyPageHandler) Goods(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.materials") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := seedCommonGoods(r, db); err != nil {
		log.Printf("seed common goods failed: %v", err)
		http.Error(w, "آماده‌سازی فهرست اولیه کالاها ناموفق بود", 500)
		return
	}
	const pageSize = 100
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	editCode := strings.TrimSpace(r.URL.Query().Get("edit"))
	if strings.HasSuffix(r.URL.Path, "/delete") && r.Method == http.MethodPost {
		cod := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/goods/"), "/delete"))
		if cod != "" {
			if _, err := db.ExecContext(r.Context(), "DELETE FROM kalajadid WHERE cod=@p1", cod); err != nil {
				http.Error(w, "حذف کالا ناموفق بود", 500)
				return
			}
		}
		http.Redirect(w, r, fmt.Sprintf("/goods?page=%d", page), http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodPost {
		cod, name, unit := strings.TrimSpace(r.FormValue("cod")), strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("vahed"))
		orig := strings.TrimSpace(r.FormValue("original_cod"))
		suggestedCode := strings.TrimSpace(r.FormValue("suggested_cod"))
		if orig == "" && (cod == "" || (suggestedCode != "" && cod == suggestedCode)) {
			cod, err = nextGoodsCode(r.Context(), db)
			if err != nil {
				http.Error(w, "خطا در تولید خودکار کد کالا", 500)
				return
			}
		}
		if cod == "" || name == "" {
			http.Error(w, "کد و نام کالا الزامی است", 400)
			return
		}
		var duplicates int
		if err = db.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM kalajadid WHERE (LOWER(LTRIM(RTRIM(cod)))=LOWER(LTRIM(RTRIM(@p1))) OR LOWER(REPLACE(REPLACE(REPLACE(REPLACE(LTRIM(RTRIM(name)), N' ', N''), NCHAR(160), N''), N'ي', N'ی'), N'ك', N'ک'))=LOWER(REPLACE(REPLACE(REPLACE(REPLACE(LTRIM(RTRIM(@p2)), N' ', N''), NCHAR(160), N''), N'ي', N'ی'), N'ك', N'ک'))) AND (@p3='' OR cod<>@p3)", cod, name, orig).Scan(&duplicates); err != nil {
			http.Error(w, "خطا در بررسی تکراری بودن کد و نام کالا", 500)
			return
		}
		if duplicates > 0 {
			http.Error(w, "کد یا نام کالا تکراری است؛ اطلاعات تکراری ثبت نشد.", 409)
			return
		}
		if orig != "" {
			if _, err = db.ExecContext(r.Context(), "UPDATE kalajadid SET cod=@p1,name=@p2,vahed=@p3 WHERE cod=@p4", cod, name, unit, orig); err != nil {
				http.Error(w, "ویرایش کالا ناموفق بود", 500)
				return
			}
			postPage, _ := strconv.Atoi(r.FormValue("page"))
			if postPage < 1 {
				postPage = page
			}
			http.Redirect(w, r, fmt.Sprintf("/goods?page=%d", postPage), http.StatusSeeOther)
		} else {
			if _, err = db.ExecContext(r.Context(), "INSERT INTO kalajadid(cod,name,vahed) VALUES(@p1,@p2,@p3)", cod, name, unit); err != nil {
				http.Error(w, "ثبت کالا ناموفق بود", 500)
				return
			}
			http.Redirect(w, r, "/goods?page=1", http.StatusSeeOther)
		}
		return
	}
	var total int
	if err = db.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM kalajadid").Scan(&total); err != nil {
		http.Error(w, "خطا در شمارش کالاها", 500)
		return
	}
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	// When editing, keep the selected row visible even if the user arrived without a page number.
	if editCode != "" && r.URL.Query().Get("page") == "" {
		var before int
		if err = db.QueryRowContext(r.Context(), "SELECT COUNT(1) FROM kalajadid WHERE cod < @p1", editCode).Scan(&before); err == nil {
			page = before/pageSize + 1
		}
	}
	offset := (page - 1) * pageSize
	rows, err := db.QueryContext(r.Context(), "SELECT cod,name,vahed FROM kalajadid ORDER BY cod OFFSET @p1 ROWS FETCH NEXT @p2 ROWS ONLY", offset, pageSize)
	if err != nil {
		http.Error(w, "خطا در خواندن کالاها", 500)
		return
	}
	defer rows.Close()
	type G struct{ Cod, Name, Unit string }
	var gs []G
	for rows.Next() {
		var g G
		if rows.Scan(&g.Cod, &g.Name, &g.Unit) == nil {
			gs = append(gs, g)
		}
	}
	if err = rows.Err(); err != nil {
		http.Error(w, "خطا در خواندن کالاها", 500)
		return
	}
	var edit *G
	if editCode != "" {
		for i := range gs {
			if gs[i].Cod == editCode {
				edit = &gs[i]
				break
			}
		}
	}
	nextCode, err := nextGoodsCode(r.Context(), db)
	if err != nil {
		http.Error(w, "خطا در تولید کد پیشنهادی کالا", 500)
		return
	}
	web.Render(w, "goods.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Goods": gs, "Edit": edit, "NextGoodsCode": nextCode, "Page": page, "PrevPage": page - 1, "NextPage": page + 1, "TotalPages": totalPages, "TotalGoods": total})
}

type reportHoursRow struct {
	ID              int64
	Date, Cod, Name string
	Flags           []bool
	Hours           float64
	HoursText       string
}

var reportHoursFlags = []struct{ Column, Title string }{
	{"etefaghi", "تعمیرات اتفاقی"},
	{"pishgirane", "پیشگیرانه"},
	{"asasy", "تعمیرات اساسی"},
	{"tekrary", "خرابی تکراری"},
	{"sayer", "سایر"},
	{"barghi", "برق"},
	{"mekanik", "مکانیک"},
	{"abzarsazi", "ابزارسازی"},
	{"taminghate", "تأمین قطعه"},
	{"kontrol", "کنترل"},
	{"tasisat", "تأسیسات"},
	{"tolid", "تولید"},
	{"sayertakhir", "سایر تأخیر"},
}

func reportHoursRows(r *http.Request, db *sql.DB) ([]reportHoursRow, float64, error) {
	where := []string{"1=1"}
	args := []any{}
	a := r.URL.Query()
	if v := strings.TrimSpace(a.Get("device")); v != "" {
		args = append(args, "%"+v+"%")
		where = append(where, fmt.Sprintf("d.codedastgah LIKE @p%d", len(args)))
	}
	if v := strings.TrimSpace(a.Get("device_name")); v != "" {
		args = append(args, "%"+v+"%")
		where = append(where, fmt.Sprintf("d.namdastgah LIKE @p%d", len(args)))
	}
	if v := strings.TrimSpace(a.Get("from")); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("d.tarikhdarkhast >= @p%d", len(args)))
	}
	if v := strings.TrimSpace(a.Get("to")); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("d.tarikhdarkhast <= @p%d", len(args)))
	}
	cols := []string{
		"d.id",
		"ISNULL(CAST(d.tarikhdarkhast AS NVARCHAR(100)),'')",
		"ISNULL(CAST(d.codedastgah AS NVARCHAR(100)),'')",
		"ISNULL(CAST(d.namdastgah AS NVARCHAR(200)),'')",
	}
	for _, flag := range reportHoursFlags {
		cols = append(cols, "ISNULL(CAST(d."+flag.Column+" AS NVARCHAR(50)),'')")
	}
	q := "SELECT " + strings.Join(cols, ",") + " FROM data d WHERE " + strings.Join(where, " AND ") + " ORDER BY d.id DESC"
	rows, err := db.QueryContext(r.Context(), q, args...)
	if err != nil {
		return nil, 0, err
	}
	var list []reportHoursRow
	for rows.Next() {
		var x reportHoursRow
		flagValues := make([]sql.NullString, len(reportHoursFlags))
		scanArgs := []any{&x.ID, &x.Date, &x.Cod, &x.Name}
		for i := range flagValues {
			scanArgs = append(scanArgs, &flagValues[i])
		}
		if err := rows.Scan(scanArgs...); err != nil {
			rows.Close()
			return nil, 0, err
		}
		x.Flags = make([]bool, len(flagValues))
		for i, v := range flagValues {
			value := strings.TrimSpace(strings.ToLower(v.String))
			x.Flags[i] = v.Valid && value != "" && value != "0" && value != "false" && value != "no"
		}
		list = append(list, x)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	rows.Close()

	// Fetch all matching executor-hour entries in one query instead of issuing
	// one additional SQL query for every request in the report.
	hoursByRequest := make(map[int64]float64, len(list))
	if len(list) > 0 {
		hoursQuery := "SELECT d.id, ISNULL(CAST(m.saat AS NVARCHAR(100)),'') FROM data d INNER JOIN mojry m ON m.shomare_darkhast=d.id WHERE " + strings.Join(where, " AND ")
		workRows, err := db.QueryContext(r.Context(), hoursQuery, args...)
		if err != nil {
			return nil, 0, err
		}
		for workRows.Next() {
			var id int64
			var value sql.NullString
			if err := workRows.Scan(&id, &value); err != nil {
				workRows.Close()
				return nil, 0, err
			}
			hoursByRequest[id] += parseLegacyHours(value.String)
		}
		if err := workRows.Err(); err != nil {
			workRows.Close()
			return nil, 0, err
		}
		workRows.Close()
	}

	total := 0.0
	for i := range list {
		list[i].Hours = hoursByRequest[list[i].ID]
		total += list[i].Hours
		list[i].Hours = math.Round(list[i].Hours*10) / 10
		list[i].HoursText = strconv.FormatFloat(list[i].Hours, 'f', -1, 64)
	}
	total = math.Round(total*10) / 10
	return list, total, nil
}

func (h LegacyPageHandler) ReportsHours(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.reports") {
		http.Error(w, "forbidden", 403)
		return
	}
	list, total, err := reportHoursRows(r, db)
	if err != nil {
		http.Error(w, "خطا در گزارش نفرساعت", 500)
		return
	}
	web.Render(w, "report_hours.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName,
		"Rows": list, "Total": strconv.FormatFloat(total, 'f', -1, 64),
		"Device": r.URL.Query().Get("device"), "DeviceName": r.URL.Query().Get("device_name"),
		"From": r.URL.Query().Get("from"), "To": r.URL.Query().Get("to"),
		"Flags": reportHoursFlags,
	})
}

func (h LegacyPageHandler) ReportsHoursExport(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.reports") {
		http.Error(w, "forbidden", 403)
		return
	}
	list, _, err := reportHoursRows(r, db)
	if err != nil {
		http.Error(w, "خطا در خروجی اکسل گزارش نفرساعت", 500)
		return
	}
	headers := []string{"شماره", "تاریخ درخواست", "کد دستگاه", "نام دستگاه"}
	for _, flag := range reportHoursFlags {
		headers = append(headers, flag.Title)
	}
	headers = append(headers, "جمع نفرساعت")
	data := make([][]string, 0, len(list))
	for _, x := range list {
		row := []string{strconv.FormatInt(x.ID, 10), x.Date, x.Cod, x.Name}
		for _, flag := range x.Flags {
			if flag {
				row = append(row, "✓")
			} else {
				row = append(row, "")
			}
		}
		row = append(row, x.HoursText)
		data = append(data, row)
	}
	file, err := buildPassportXLSX(headers, data)
	if err != nil {
		http.Error(w, "excel generation failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=report_hours.xlsx")
	_, _ = w.Write(file)
}

func (h LegacyPageHandler) ReportsMTBF(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !legacyAllowed(s, "repair.reports") {
		http.Error(w, "forbidden", 403)
		return
	}

	todayParts := strings.Split(jalali.TodayString(), "/")
	currentYear, currentMonth := 0, 1
	if len(todayParts) > 0 {
		currentYear, _ = strconv.Atoi(todayParts[0])
	}
	if len(todayParts) > 1 {
		if v, e := strconv.Atoi(todayParts[1]); e == nil && v >= 1 && v <= 12 {
			currentMonth = v
		}
	}

	// Repair treats date fields as optional filters. The historical month is UI metadata only.
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))
	if (from != "" && !validLegacyJalaliDate(from)) || (to != "" && !validLegacyJalaliDate(to)) {
		http.Error(w, "بازه تاریخ نامعتبر است؛ تاریخ شروع و پایان را بررسی کنید", http.StatusBadRequest)
		return
	}
	if from != "" && to != "" {
		d1, ok1 := jalali.ParseJalaliDate(from)
		d2, ok2 := jalali.ParseJalaliDate(to)
		if !ok1 || !ok2 || d2.Before(*d1) {
			http.Error(w, "بازه تاریخ نامعتبر است؛ تاریخ شروع و پایان را بررسی کنید", http.StatusBadRequest)
			return
		}
	}

	availableRaw := strings.TrimSpace(strings.ReplaceAll(r.URL.Query().Get("available"), ",", "."))
	dailyHours, hasDailyHours := 0.0, false
	if availableRaw != "" {
		if v, e := strconv.ParseFloat(availableRaw, 64); e == nil && v > 0 {
			dailyHours, hasDailyHours = v, true
		}
	}
	availableDays := jalali.JalaliDaysInMonth(currentYear, currentMonth)
	if from != "" && to != "" {
		d1, _ := jalali.ParseJalaliDate(from)
		d2, _ := jalali.ParseJalaliDate(to)
		availableDays = int(d2.Sub(*d1).Hours()/24) + 1
	}
	availableHours := float64(availableDays) * dailyHours
	hasAvailable := hasDailyHours && availableDays > 0

	historicalMonth := currentMonth
	if raw := strings.TrimSpace(r.URL.Query().Get("historical_month")); raw != "" {
		if v, e := strconv.Atoi(raw); e == nil && v >= 1 && v <= 12 {
			historicalMonth = v
		}
	} else if len(from) >= 7 {
		if v, e := strconv.Atoi(from[5:7]); e == nil && v >= 1 && v <= 12 {
			historicalMonth = v
		}
	}
	if from == "" || to == "" {
		availableDays = jalali.JalaliDaysInMonth(currentYear, historicalMonth)
		availableHours = float64(availableDays) * dailyHours
		hasAvailable = hasDailyHours && availableDays > 0
	}
	sortBy := r.URL.Query().Get("sort_by")
	if sortBy != "mtbf" {
		sortBy = "mttr"
	}

	type Row struct {
		Cod, Name                                                          string
		Count, Repeated                                                    int64
		Downtime                                                           float64
		MTTR, MTBF                                                         any
		TargetMTTR, AcceptMTTR, TargetMTBF, AcceptMTBF                     any
		MTTRStatus, MTBFStatus                                             string
		TargetFailures, AcceptedFailures, TargetDowntime, AcceptedDowntime any
		HistoricalYears                                                    int
		HistoricalMonth                                                    int
		MonthName                                                          string
		HasTargetMTTR, HasTargetMTBF                                       bool
		ProblemMTTRURL, ProblemMTBFURL                                     string
		ProblemMTTRStatus, ProblemMTBFStatus                               string
	}
	type Device struct {
		cod, name                                                          string
		targetFailures, acceptedFailures, targetDowntime, acceptedDowntime sql.NullFloat64
	}

	devices := []Device{}
	catalog, err := db.QueryContext(r.Context(), "SELECT cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid ORDER BY cod")
	if err != nil {
		log.Printf("MTBF device catalog query failed: %v", err)
		http.Error(w, "خطا در خواندن فهرست دستگاه‌ها", 500)
		return
	}
	for catalog.Next() {
		var d Device
		if err = catalog.Scan(&d.cod, &d.name, &d.targetFailures, &d.acceptedFailures, &d.targetDowntime, &d.acceptedDowntime); err != nil {
			catalog.Close()
			log.Printf("MTBF device catalog scan failed: %v", err)
			http.Error(w, "خطا در خواندن فهرست دستگاه‌ها", 500)
			return
		}
		devices = append(devices, d)
	}
	if err = catalog.Err(); err != nil {
		catalog.Close()
		log.Printf("MTBF device catalog iteration failed: %v", err)
		http.Error(w, "خطا در خواندن فهرست دستگاه‌ها", 500)
		return
	}
	catalog.Close()

	if len(devices) == 0 {
		fallback, fe := db.QueryContext(r.Context(), "SELECT codedastgah,MAX(ISNULL(namdastgah,'')) FROM data WHERE ISNULL(codedastgah,'')<>'' GROUP BY codedastgah ORDER BY codedastgah")
		if fe != nil {
			log.Printf("MTBF historical device fallback query failed: %v", fe)
			http.Error(w, "خطا در خواندن دستگاه‌های سابقه درخواست", 500)
			return
		}
		for fallback.Next() {
			var d Device
			if fe = fallback.Scan(&d.cod, &d.name); fe != nil {
				fallback.Close()
				log.Printf("MTBF fallback scan failed: %v", fe)
				http.Error(w, "خطا در خواندن دستگاه‌های سابقه درخواست", 500)
				return
			}
			devices = append(devices, d)
		}
		if fe = fallback.Err(); fe != nil {
			fallback.Close()
			log.Printf("MTBF fallback iteration failed: %v", fe)
			http.Error(w, "خطا در خواندن دستگاه‌های سابقه درخواست", 500)
			return
		}
		fallback.Close()
	}

	type ProblemReportSummary struct {
		ID                                             int64
		DeviceCod, DeviceName, MetricLabel, ReportDate string
		PeriodFrom, PeriodTo, Status                   string
	}
	problemReports := []ProblemReportSummary{}
	problemByKey := map[string]ProblemReportSummary{}
	problemRows, problemErr := db.QueryContext(r.Context(), `SELECT id,device_cod,ISNULL(device_name,''),metric_type,ISNULL(report_date,''),ISNULL(period_from,''),ISNULL(period_to,''),ISNULL(form_data,'')
		FROM dbo.mtbf_problem_reports
		WHERE (@p1='' AND @p2='') OR (ISNULL(period_from,'')<>'' AND ISNULL(period_to,'')<>'' AND (@p1='' OR period_to>=@p1) AND (@p2='' OR period_from<=@p2))
		ORDER BY created_at DESC`, from, to)
	if problemErr == nil {
		for problemRows.Next() {
			var item ProblemReportSummary
			var metricType, payload string
			if scanErr := problemRows.Scan(&item.ID, &item.DeviceCod, &item.DeviceName, &metricType, &item.ReportDate, &item.PeriodFrom, &item.PeriodTo, &payload); scanErr != nil {
				log.Printf("MTBF problem report history scan failed: %v", scanErr)
				continue
			}
			if !legacyJalaliPeriodsOverlap(item.PeriodFrom, item.PeriodTo, from, to) {
				continue
			}
			if metricType == "mttr" {
				item.MetricLabel = "MTTR"
			} else if metricType == "mtbf" {
				item.MetricLabel = "MTBF"
			} else {
				continue
			}
			fields := map[string]string{}
			_ = json.Unmarshal([]byte(payload), &fields)
			item.Status = strings.TrimSpace(fields["f_workflow_status"])
			if item.Status != "تکمیل‌شده" && item.Status != "در حال بررسی" {
				item.Status = "در حال بررسی"
			}
			problemReports = append(problemReports, item)
			key := legacyMTBFProblemPeriodKey(item.DeviceCod, metricType, item.PeriodFrom, item.PeriodTo)
			if _, exists := problemByKey[key]; !exists {
				problemByKey[key] = item
			}
		}
		if iterErr := problemRows.Err(); iterErr != nil {
			log.Printf("MTBF problem report history iteration failed: %v", iterErr)
		}
		problemRows.Close()
	} else {
		log.Printf("MTBF problem report history query failed: %v", problemErr)
	}

	list := make([]Row, 0, len(devices))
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
		currentRows, qe := db.QueryContext(r.Context(), currentQ, currentArgs...)
		if qe != nil {
			log.Printf("MTBF current-period query failed device=%s: %v", dev.cod, qe)
			continue
		}
		var count int64
		var downtime float64
		for currentRows.Next() {
			var dt, date string
			if qe = currentRows.Scan(&dt, &date); qe != nil {
				log.Printf("MTBF current-period scan failed device=%s: %v", dev.cod, qe)
				continue
			}
			count++
			downtime += parseLegacyHours(dt)
		}
		if qe = currentRows.Err(); qe != nil {
			log.Printf("MTBF current-period iteration failed device=%s: %v", dev.cod, qe)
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
		var repeated int64
		if qe = db.QueryRowContext(r.Context(), repeatedQ, repeatedArgs...).Scan(&repeated); qe != nil {
			log.Printf("MTBF repeated-failure count failed device=%s: %v", dev.cod, qe)
		}

		var mttr, mtbf any
		mttrStatus, mtbfStatus := "سابقه تاریخی کافی نیست", "سابقه تاریخی کافی نیست"
		if count > 0 {
			mttr = roundN(downtime/float64(count), 2)
			if hasAvailable {
				mtbf = roundN(math.Max(0, availableHours-downtime)/float64(count), 2)
			} else {
				mtbf = "-"
				mtbfStatus = "ساعت کارکرد تعریف نشده"
			}
		} else {
			mttr, mtbf = "بدون خرابی", "بدون خرابی"
		}

		// Repair baseline: monthly values from every prior Jalali year, excluding months without failures.
		histQ := "SELECT ISNULL(tarikhdarkhast,''),ISNULL(CONVERT(varchar(100),timetavaghofdastgah),'') FROM data WHERE codedastgah=@p1 AND (ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1) AND tarikhdarkhast<@p2"
		histRows, he := db.QueryContext(r.Context(), histQ, dev.cod, fmt.Sprintf("%04d/01/01", currentYear))
		monthly := map[string]legacyMTBFMonthlyValue{}
		if he != nil {
			log.Printf("MTBF historical query failed device=%s: %v", dev.cod, he)
		} else {
			for histRows.Next() {
				var date, dt string
				if he = histRows.Scan(&date, &dt); he != nil {
					log.Printf("MTBF historical scan failed device=%s: %v", dev.cod, he)
					continue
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
			if he = histRows.Err(); he != nil {
				log.Printf("MTBF historical iteration failed device=%s: %v", dev.cod, he)
			}
			histRows.Close()
		}

		baseline := legacyMTBFHistoricalBaseline(monthly, dailyHours, hasDailyHours)
		nMTTR, nMTBF := baseline.mttrMonths, baseline.mtbfMonths

		var targetMTTR, acceptMTTR, targetMTBF, acceptMTBF any
		hasPassportMTTR := false
		if nMTTR > 0 {
			avg := baseline.averageMTTR
			targetMTTR, acceptMTTR = roundN(avg*0.75, 2), roundN(avg*1.25, 2)
		} else {
			targetMTTR, acceptMTTR, hasPassportMTTR = legacyMTTRPassportTargets(
				dev.targetFailures, dev.acceptedFailures, dev.targetDowntime, dev.acceptedDowntime,
			)
		}
		if nMTBF > 0 {
			avg := baseline.averageMTBF
			targetMTBF, acceptMTBF = roundN(avg*1.25, 2), roundN(avg*0.75, 2)
		} else {
			targetMTBF, acceptMTBF = "—", "—"
		}
		mttrStatus, mtbfStatus = legacyMTBFMetricStatuses(count, mttr, mtbf, baseline, hasDailyHours)
		if nMTTR == 0 {
			mttrStatus = legacyMTTRStatusFromTargets(count, mttr, targetMTTR, acceptMTTR)
		}

		problemMTTRURL, problemMTBFURL := "", ""
		problemMTTRStatus, problemMTBFStatus := "", ""
		if saved, ok := problemByKey[legacyMTBFProblemPeriodKey(dev.cod, "mttr", from, to)]; ok {
			problemMTTRURL = fmt.Sprintf("/reports/mtbf/problem/%d", saved.ID)
			problemMTTRStatus = saved.Status
		} else if mttrStatus == "بالاتر از پذیرش" {
			q := url.Values{"device_cod": {dev.cod}, "metric": {"mttr"}, "metric_value": {fmt.Sprint(mttr)}, "target_value": {fmt.Sprint(targetMTTR)}, "acceptance_value": {fmt.Sprint(acceptMTTR)}, "period_from": {from}, "period_to": {to}, "daily_hours": {availableRaw}}
			problemMTTRURL = "/reports/mtbf/problem/new?" + q.Encode()
			problemMTTRStatus = "نیازمند تکمیل"
		}
		if saved, ok := problemByKey[legacyMTBFProblemPeriodKey(dev.cod, "mtbf", from, to)]; ok {
			problemMTBFURL = fmt.Sprintf("/reports/mtbf/problem/%d", saved.ID)
			problemMTBFStatus = saved.Status
		} else if mtbfStatus == "پایین‌تر از پذیرش" {
			q := url.Values{"device_cod": {dev.cod}, "metric": {"mtbf"}, "metric_value": {fmt.Sprint(mtbf)}, "target_value": {fmt.Sprint(targetMTBF)}, "acceptance_value": {fmt.Sprint(acceptMTBF)}, "period_from": {from}, "period_to": {to}, "daily_hours": {availableRaw}}
			problemMTBFURL = "/reports/mtbf/problem/new?" + q.Encode()
			problemMTBFStatus = "نیازمند تکمیل"
		}
		list = append(list, Row{
			Cod: dev.cod, Name: dev.name, Count: count, Repeated: repeated,
			Downtime: roundN(downtime, 2), MTTR: mttr, MTBF: mtbf,
			TargetMTTR: targetMTTR, AcceptMTTR: acceptMTTR, TargetMTBF: targetMTBF, AcceptMTBF: acceptMTBF,
			MTTRStatus: mttrStatus, MTBFStatus: mtbfStatus,
			TargetFailures: nullableLegacy(dev.targetFailures), AcceptedFailures: nullableLegacy(dev.acceptedFailures),
			TargetDowntime: nullableLegacy(dev.targetDowntime), AcceptedDowntime: nullableLegacy(dev.acceptedDowntime),
			HistoricalYears: baseline.years, HistoricalMonth: historicalMonth, MonthName: jalali.MonthNamesFA[historicalMonth-1],
			HasTargetMTTR: nMTTR > 0 || hasPassportMTTR, HasTargetMTBF: nMTBF > 0,
			ProblemMTTRURL: problemMTTRURL, ProblemMTBFURL: problemMTBFURL,
			ProblemMTTRStatus: problemMTTRStatus, ProblemMTBFStatus: problemMTBFStatus,
		})
	}
	sort.SliceStable(list, func(i, j int) bool {
		left, right := list[i].MTTR, list[j].MTTR
		if sortBy == "mtbf" {
			left, right = list[i].MTBF, list[j].MTBF
		}
		leftValue, leftOK := left.(float64)
		rightValue, rightOK := right.(float64)
		if leftOK != rightOK {
			return leftOK
		}
		if !leftOK || leftValue == rightValue {
			return list[i].Cod < list[j].Cod
		}
		return leftValue > rightValue
	})
	monthOptions := make([]map[string]any, 0, 12)
	for i, name := range jalali.MonthNamesFA {
		monthOptions = append(monthOptions, map[string]any{"Value": i + 1, "Name": name, "Selected": i+1 == historicalMonth})
	}
	web.Render(w, "report_mtbf.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "Rows": list, "ProblemReports": problemReports,
		"Available": r.URL.Query().Get("available"), "From": from, "To": to,
		"HistoricalMonth": historicalMonth, "Months": monthOptions, "SortBy": sortBy,
		"ExportURL": "/reports/mtbf/export?" + r.URL.Query().Encode(),
	})
}

// legacyJalaliPeriodsOverlap uses inclusive Jalali date ranges. An unfiltered
// report shows all saved forms; filtered reports include only saved forms with
// valid, complete periods that intersect the selected range.
func legacyJalaliPeriodsOverlap(reportFrom, reportTo, filterFrom, filterTo string) bool {
	reportFrom, reportTo = strings.TrimSpace(reportFrom), strings.TrimSpace(reportTo)
	filterFrom, filterTo = strings.TrimSpace(filterFrom), strings.TrimSpace(filterTo)
	if filterFrom == "" && filterTo == "" {
		return true
	}
	if reportFrom == "" || reportTo == "" || !validLegacyJalaliDate(reportFrom) || !validLegacyJalaliDate(reportTo) {
		return false
	}
	reportStart, okStart := jalali.ParseJalaliDate(reportFrom)
	reportEnd, okEnd := jalali.ParseJalaliDate(reportTo)
	if !okStart || !okEnd || reportEnd.Before(*reportStart) {
		return false
	}
	if filterFrom != "" {
		if !validLegacyJalaliDate(filterFrom) {
			return false
		}
		filterStart, ok := jalali.ParseJalaliDate(filterFrom)
		if !ok || reportEnd.Before(*filterStart) {
			return false
		}
	}
	if filterTo != "" {
		if !validLegacyJalaliDate(filterTo) {
			return false
		}
		filterEnd, ok := jalali.ParseJalaliDate(filterTo)
		if !ok || reportStart.After(*filterEnd) {
			return false
		}
	}
	return true
}

func legacyMTBFProblemPeriodKey(deviceCode, metric, from, to string) string {
	return strings.Join([]string{strings.TrimSpace(deviceCode), strings.TrimSpace(metric), strings.TrimSpace(from), strings.TrimSpace(to)}, "\x00")
}

func validLegacyJalaliDate(value string) bool {
	parts := strings.Split(strings.TrimSpace(value), "/")
	if len(parts) != 3 {
		return false
	}
	year, errY := strconv.Atoi(parts[0])
	month, errM := strconv.Atoi(parts[1])
	day, errD := strconv.Atoi(parts[2])
	if errY != nil || errM != nil || errD != nil || year < 1 || month < 1 || month > 12 || day < 1 {
		return false
	}
	return day <= jalali.JalaliDaysInMonth(year, month)
}

// legacyPeriodAvailableHours distributes the configured monthly operating
// hours over the actual Jalali months intersecting the selected date range.
// This avoids treating a multi-month range as a fraction of only the current month.
func legacyPeriodAvailableHours(from, to string, monthlyHours float64) (float64, bool) {
	if !validLegacyJalaliDate(from) || !validLegacyJalaliDate(to) {
		return 0, false
	}
	start, okStart := jalali.ParseJalaliDate(from)
	end, okEnd := jalali.ParseJalaliDate(to)
	if !okStart || !okEnd || end.Before(*start) || monthlyHours <= 0 {
		return 0, false
	}
	sy, sm, sd := jalali.GregorianToJalali(start.Year(), int(start.Month()), start.Day())
	ey, em, ed := jalali.GregorianToJalali(end.Year(), int(end.Month()), end.Day())
	if (ey-sy)*12+em-sm > 120 {
		return 0, false
	}
	total := 0.0
	for year, month := sy, sm; year < ey || (year == ey && month <= em); {
		daysInMonth := jalali.JalaliDaysInMonth(year, month)
		first, last := 1, daysInMonth
		if year == sy && month == sm {
			first = sd
		}
		if year == ey && month == em {
			last = ed
		}
		if daysInMonth <= 0 || first < 1 || last < first || last > daysInMonth {
			return 0, false
		}
		total += monthlyHours * float64(last-first+1) / float64(daysInMonth)
		month++
		if month > 12 {
			month = 1
			year++
		}
	}
	return total, true
}

func legacySortableMetric(v any) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64)
	if err != nil {
		return -1
	}
	return f
}

func maxLegacyFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func mathRoundLegacy(v float64) float64 { return float64(int(v*100+0.5)) / 100 }
func nullableLegacy(v sql.NullFloat64) any {
	if v.Valid {
		return v.Float64
	}
	return "—"
}

func (h LegacyPageHandler) Pending(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	// pooled: do not close company DB
	if !legacyAllowed(s, "repair.request_review") {
		http.Error(w, "forbidden", 403)
		return
	}

	qtxt := strings.TrimSpace(r.URL.Query().Get("q"))
	query := "SELECT TOP 500 id,shomare_darkhast,codedastgah,namdastgah,darkhastkonande,sharhenaghs,status,tarikhdarkhast,timedarkhast,device_operational_status FROM data WHERE ISNULL(is_completed,0)=0 AND (status IS NULL OR status<>'completed')"
	args := []any{}
	if qtxt != "" {
		query += " AND (CAST(shomare_darkhast AS NVARCHAR(50)) LIKE @p1 OR CAST(codedastgah AS NVARCHAR(255)) LIKE @p2 OR CAST(namdastgah AS NVARCHAR(255)) LIKE @p3 OR CAST(darkhastkonande AS NVARCHAR(255)) LIKE @p4 OR CAST(sharhenaghs AS NVARCHAR(MAX)) LIKE @p5)"
		p := "%" + qtxt + "%"
		args = append(args, p, p, p, p, p)
	}
	query += " ORDER BY CASE device_operational_status WHEN 'stopped' THEN 0 WHEN 'will_stop' THEN 1 WHEN 'running' THEN 2 ELSE 3 END, tarikhdarkhast DESC, timedarkhast DESC, id DESC"
	rs, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		http.Error(w, "request list query failed", 500)
		return
	}
	defer rs.Close()
	rowsData := []map[string]any{}
	for rs.Next() {
		var id, num int64
		var cod, name, user, desc, status, requestDate, requestTime, deviceStatus sql.NullString
		if err := rs.Scan(&id, &num, &cod, &name, &user, &desc, &status, &requestDate, &requestTime, &deviceStatus); err != nil {
			http.Error(w, "request list query failed", 500)
			return
		}
		rowsData = append(rowsData, map[string]any{"ID": id, "Number": num, "Cod": cod.String, "Name": name.String, "Requester": user.String, "Description": desc.String, "Status": status.String, "RequestDate": requestDate.String, "RequestTime": requestTime.String, "DeviceStatus": deviceStatus.String})
	}
	if err := rs.Err(); err != nil {
		http.Error(w, "request list query failed", 500)
		return
	}
	web.Render(w, "requests_pending.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Rows": rowsData, "Query": qtxt, "Searched": qtxt != "", "Role": s.Role, "CSRFToken": s.CSRFToken})
}
