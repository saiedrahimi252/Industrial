// Source synchronized from GitHub main.
package repair

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type RequestHandler struct {
	Config   config.Config
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

var workTypes = []struct{ Key, Label string }{{"etefaghi", "تعمیرات اتفاقی"}, {"pishgirane", "پیشگیرانه"}, {"asasy", "تعمیرات اساسی"}, {"tekrary", "خرابی تکراری"}, {"sayer", "سایر"}}
var operationalStatuses = []struct{ Key, Label string }{{"stopped", "دستگاه متوقف شده"}, {"will_stop", "دستگاه متوقف خواهد شد"}, {"running", "دستگاه در حال کار است"}}

func (h RequestHandler) db(r *http.Request) (*sql.DB, *auth.Session, error) {
	s, e := h.Sessions.Get(r)
	if e != nil || s.CompanyDB == "" {
		return nil, nil, fmt.Errorf("company database unavailable")
	}
	if d, ok := tenant.CompanyDBFromContext(r.Context()); ok {
		return d, &s, nil
	}
	d, e := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	return d, &s, e
}
func allowed(s *auth.Session, ps ...string) bool {
	if s.Role == "admin" {
		return true
	}
	for _, p := range ps {
		for _, x := range s.Permissions {
			if x == p {
				return true
			}
		}
	}
	return false
}
func nextRequestIDTx(tx *sql.Tx) (int64, error) {
	var n sql.NullInt64
	if e := tx.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data WITH (UPDLOCK,HOLDLOCK)").Scan(&n); e != nil {
		return 0, e
	}
	return n.Int64 + 1, nil
}
func validStatus(v string) bool {
	for _, x := range operationalStatuses {
		if x.Key == v {
			return true
		}
	}
	return false
}

func normalizeDigits(value string) string {
	return strings.NewReplacer(
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
		"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
		"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
		"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	).Replace(strings.TrimSpace(value))
}

func parseClock(value string) (int, bool) {
	value = normalizeDigits(value)
	if len(value) != 5 || value[2] != ':' {
		return 0, false
	}
	t, err := time.Parse("15:04", value)
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

func parseDowntime(value string) (int, bool) {
	value = strings.TrimSpace(normalizeDigits(value))
	if value == "" {
		return 0, false
	}

	var hours, minutes int
	if strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		if len(parts) != 2 || parts[0] == "" || len(parts[1]) != 2 {
			return 0, false
		}
		var errH, errM error
		hours, errH = strconv.Atoi(parts[0])
		minutes, errM = strconv.Atoi(parts[1])
		if errH != nil || errM != nil {
			return 0, false
		}
	} else {
		// Mobile numeric keyboards often do not offer a colon. Interpret the
		// final two digits as minutes: 230=02:30, 2730=27:30, 21600=216:00.
		for _, ch := range value {
			if ch < '0' || ch > '9' {
				return 0, false
			}
		}
		if len(value) <= 2 {
			minutes, _ = strconv.Atoi(value)
		} else {
			hours, _ = strconv.Atoi(value[:len(value)-2])
			minutes, _ = strconv.Atoi(value[len(value)-2:])
		}
	}
	if hours < 0 || minutes < 0 || minutes > 59 {
		return 0, false
	}
	return hours*60 + minutes, true
}

func validateCompletionReportFields(r *http.Request) string {
	missing := []string{}
	requestDate := strings.TrimSpace(r.FormValue("tarikhdarkhast"))
	requestTime := strings.TrimSpace(r.FormValue("timedarkhast"))
	if strings.TrimSpace(r.FormValue("darkhastkonande")) == "" {
		missing = append(missing, "نام درخواست‌کننده")
	}
	if _, ok := jalali.ParseJalaliDate(requestDate); !ok {
		missing = append(missing, "تاریخ درخواست معتبر")
	}
	if _, ok := parseClock(requestTime); !ok {
		missing = append(missing, "ساعت درخواست با قالب 08:30")
	}
	if strings.TrimSpace(r.FormValue("sharhekareanjamshode")) == "" {
		missing = append(missing, "شرح کار انجام‌شده")
	}

	startDate, startOK := jalali.ParseJalaliDate(r.FormValue("tarikhstart"))
	endDate, endOK := jalali.ParseJalaliDate(r.FormValue("tarikhend"))
	startMinutes, startTimeOK := parseClock(r.FormValue("timestart"))
	endMinutes, endTimeOK := parseClock(r.FormValue("timeEnd"))
	if !startOK || !startTimeOK {
		missing = append(missing, "تاریخ و ساعت شروع تعمیر معتبر")
	}
	if !endOK || !endTimeOK {
		missing = append(missing, "تاریخ و ساعت پایان تعمیر معتبر")
	}
	if startOK && startTimeOK && endOK && endTimeOK {
		startAt := startDate.Add(time.Duration(startMinutes) * time.Minute)
		endAt := endDate.Add(time.Duration(endMinutes) * time.Minute)
		if !endAt.After(startAt) {
			missing = append(missing, "پایان تعمیر بعد از شروع تعمیر")
		}
	}
	downtime, downtimeOK := parseDowntime(r.FormValue("timetavaghofdastgah"))
	if !downtimeOK || downtime <= 0 {
		missing = append(missing, "مدت توقف را به‌صورت ساعت و دقیقه وارد کنید؛ با گوشی عدد 230 یعنی 02:30 و 2730 یعنی 27:30")
	}

	hasDepartment := false
	for _, key := range []string{"barghi", "mekanik", "abzarsazi", "taminghate", "kontrol", "tasisat", "tolid", "sayertakhir"} {
		if r.FormValue("dep_"+key) != "" {
			hasDepartment = true
			break
		}
	}
	if !hasDepartment {
		missing = append(missing, "حداقل یک واحد مرتبط یا علت تأخیر")
	}
	if len(missing) == 0 {
		return ""
	}
	return "برای تکمیل نهایی، این موارد را اصلاح یا تکمیل کنید: " + strings.Join(missing, "، ") + "."
}
func norm(s string) string {
	r := strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "ة", "ه", "ۀ", "ه", "ؤ", "و", "إ", "ا", "أ", "ا", "‌", " ")
	return strings.ToLower(strings.TrimSpace(r.Replace(s)))
}
func tokenSet(s string) map[string]bool {
	out := map[string]bool{}
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out[b.String()] = true
			b.Reset()
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}
func editSimilarity(a, b string) float64 {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 && len(br) == 0 {
		return 1
	}
	if len(ar) == 0 || len(br) == 0 {
		return 0
	}
	prev := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, ra := range ar {
		cur := make([]int, len(br)+1)
		cur[0] = i + 1
		for j, rb := range br {
			cost := 0
			if ra != rb {
				cost = 1
			}
			cur[j+1] = min3(cur[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = cur
	}
	dist := prev[len(br)]
	return float64(len(ar)+len(br)-dist) / float64(len(ar)+len(br))
}
func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}
func similarity(a, b string) float64 {
	a = norm(a)
	b = norm(b)
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	ratio := editSimilarity(a, b)
	ta := map[string]bool{}
	tb := map[string]bool{}
	for x := range tokenSet(a) {
		ta[x] = true
	}
	for x := range tokenSet(b) {
		tb[x] = true
	}
	overlap := 0
	for x := range ta {
		if tb[x] {
			overlap++
		}
	}
	den := len(ta)
	if len(tb) < den {
		den = len(tb)
	}
	ov := 0.0
	if den > 0 {
		ov = float64(overlap) / float64(den)
	}
	if ov > ratio {
		return ov
	}
	return ratio
}
func duplicateRecent(d *sql.DB, cod, desc, date string) bool {
	date = strings.TrimSpace(date)
	t, ok := jalali.ParseJalaliDate(date)
	if !ok {
		return false
	}
	from := t.AddDate(0, -6, 0)
	fy, fm, fd := jalali.GregorianToJalali(from.Year(), int(from.Month()), from.Day())
	fromS := jalali.Format(fy, fm, fd)
	rows, e := d.Query("SELECT sharhenaghs FROM data WHERE codedastgah=@p1 AND tarikhdarkhast>=@p2 AND tarikhdarkhast<=@p3", cod, fromS, date)
	if e != nil {
		return false
	}
	defer rows.Close()
	if len(norm(desc)) < 5 {
		return false
	}
	for rows.Next() {
		var other sql.NullString
		if rows.Scan(&other) != nil {
			continue
		}
		if len(norm(other.String)) >= 5 && similarity(desc, other.String) >= 0.72 {
			return true
		}
	}
	return false
}
func enforcedDateTime(s *auth.Session, date, tm string) (string, string) {
	if s.Role == "admin" {
		return strings.TrimSpace(date), strings.TrimSpace(tm)
	}
	return jalali.TodayString(), jalali.NowTimeString()
}

func ensureRequestSideTables(tx *sql.Tx) {
	_, _ = tx.Exec(`IF OBJECT_ID('dbo.repair_request_events','U') IS NULL BEGIN
		CREATE TABLE dbo.repair_request_events (
			id INT IDENTITY(1,1) PRIMARY KEY,
			request_id INT NOT NULL,
			event_type NVARCHAR(100) NOT NULL,
			description NVARCHAR(MAX),
			user_id INT NULL,
			username NVARCHAR(255),
			event_time DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
		)
	END`)
	_, _ = tx.Exec(`IF OBJECT_ID('dbo.audit_log','U') IS NULL BEGIN
		CREATE TABLE dbo.audit_log (
			id INT IDENTITY(1,1) PRIMARY KEY,
			user_id BIGINT,
			username NVARCHAR(MAX),
			action NVARCHAR(MAX) NOT NULL,
			event_time NVARCHAR(MAX) NOT NULL,
			ip_address NVARCHAR(MAX),
			user_agent NVARCHAR(MAX)
		)
	END`)
	_, _ = tx.Exec(`IF OBJECT_ID('dbo.app_notifications','U') IS NULL BEGIN
		CREATE TABLE dbo.app_notifications (
			id INT IDENTITY(1,1) PRIMARY KEY,
			recipient_user_id INT NOT NULL,
			notification_type NVARCHAR(100) NOT NULL,
			title NVARCHAR(255) NOT NULL,
			message NVARCHAR(MAX) NOT NULL,
			url NVARCHAR(1000),
			is_read BIT NOT NULL DEFAULT 0,
			created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
		)
	END`)
}

func recordRequestEvent(tx *sql.Tx, requestID int64, s *auth.Session, eventType, description string) error {
	ensureRequestSideTables(tx)

	// Older company databases may have this table with a non-IDENTITY id column.
	// Keep the normal insert for IDENTITY schemas; otherwise allocate the next id
	// under serializable range locks within the caller's transaction.
	var identity sql.NullInt64
	err := tx.QueryRow(
		`SELECT COLUMNPROPERTY(OBJECT_ID('dbo.repair_request_events'), 'id', 'IsIdentity')`,
	).Scan(&identity)
	if err != nil {
		log.Printf("recordRequestEvent schema check failed: request_id=%d type=%s err=%v", requestID, eventType, err)
		return err
	}

	if identity.Valid && identity.Int64 == 1 {
		_, err = tx.Exec(
			`INSERT INTO dbo.repair_request_events(request_id,event_type,description,user_id,username,event_time)
			 VALUES(@p1,@p2,@p3,@p4,@p5,SYSUTCDATETIME())`,
			requestID, eventType, description, s.UserID, s.Username,
		)
	} else {
		var nextID int64
		err = tx.QueryRow(
			`SELECT ISNULL(MAX(id), 0) + 1
			 FROM dbo.repair_request_events WITH (UPDLOCK, HOLDLOCK)`,
		).Scan(&nextID)
		if err == nil {
			_, err = tx.Exec(
				`INSERT INTO dbo.repair_request_events(id,request_id,event_type,description,user_id,username,event_time)
				 VALUES(@p1,@p2,@p3,@p4,@p5,@p6,SYSUTCDATETIME())`,
				nextID, requestID, eventType, description, s.UserID, s.Username,
			)
		}
	}
	if err != nil {
		log.Printf("recordRequestEvent failed: request_id=%d type=%s err=%v", requestID, eventType, err)
	}
	return err
}

func auditRequest(tx *sql.Tx, requestID int64, s *auth.Session, action string) error {
	ensureRequestSideTables(tx)
	_, err := tx.Exec(
		`INSERT INTO audit_log(user_id,username,action,event_time,ip_address,user_agent)
		 VALUES(@p1,@p2,@p3,CONVERT(nvarchar(30),SYSUTCDATETIME(),126),'','')`,
		s.UserID, s.Username, action,
	)
	if err != nil {
		log.Printf("auditRequest failed: request_id=%d action=%s err=%v", requestID, action, err)
	}
	return err
}
func notifyReviewers(tx *sql.Tx, requestID int64, number int64, cod, kind string) {
	rows, e := tx.Query("SELECT id FROM users WHERE is_active=1 AND (role='admin' OR id IN (SELECT user_id FROM user_permissions WHERE permission_key='repair.request_review'))")
	if e != nil {
		return
	}
	defer rows.Close()
	msg := fmt.Sprintf("درخواست شماره %d برای دستگاه %s %s شد.", number, cod, kind)
	for rows.Next() {
		var uid int64
		if rows.Scan(&uid) == nil {
			_, _ = tx.Exec("INSERT INTO app_notifications(recipient_user_id,notification_type,title,message,url,is_read,created_at) VALUES(@p1,@p2,@p3,@p4,@p5,0,SYSUTCDATETIME())", uid, "request_"+kind, "وضعیت درخواست", msg, fmt.Sprintf("/requests/%d", requestID))
		}
	}
}

func (h RequestHandler) New(w http.ResponseWriter, r *http.Request) {
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.request_create") {
		http.Error(w, "forbidden", 403)
		return
	}
	if r.Method == "POST" {
		if e = r.ParseForm(); e != nil {
			http.Error(w, "invalid form", 400)
			return
		}
		cod, name, desc := strings.TrimSpace(r.FormValue("codedastgah")), strings.TrimSpace(r.FormValue("namdastgah")), strings.TrimSpace(r.FormValue("sharhenaghs"))
		date, tm := enforcedDateTime(s, r.FormValue("tarikhdarkhast"), r.FormValue("timedarkhast"))
		dup := duplicateRecent(d, cod, desc, date)
		hasType := dup
		flags := make([]int, 0, 5)
		for _, x := range workTypes {
			v := r.FormValue("wt_"+x.Key) != ""
			if x.Key != "tekrary" && v {
				hasType = true
			}
			flags = append(flags, 0)
		}
		if r.FormValue("wt_tekrary") != "" && r.FormValue("wt_etefaghi") == "" && !dup {
			http.Error(w, "برای انتخاب خرابی تکراری، ابتدا تعمیرات اتفاقی را انتخاب کنید.", 400)
			return
		}
		if !hasType && r.FormValue("wt_tekrary") == "" {
			http.Error(w, "یکی از انواع کار درخواستی را انتخاب کنید.", 400)
			return
		}
		if cod == "" || name == "" || desc == "" {
			http.Error(w, "کد، نام دستگاه و شرح خرابی الزامی است.", 400)
			return
		}
		var dn string
		if e = d.QueryRowContext(r.Context(), "SELECT name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&dn); e != nil || strings.TrimSpace(dn) != name {
			http.Error(w, "کد یا نام دستگاه معتبر نیست.", 400)
			return
		}
		status := strings.TrimSpace(r.FormValue("device_operational_status"))
		if !validStatus(status) {
			http.Error(w, "وضعیت فعلی دستگاه نامعتبر است.", 400)
			return
		}
		cods, names, dates, hours := r.Form["contractor_cod[]"], r.Form["contractor_name[]"], r.Form["contractor_date[]"], r.Form["contractor_hours[]"]
		if len(cods) != len(names) || len(cods) != len(dates) || len(cods) != len(hours) {
			http.Error(w, "ساختار اطلاعات مجری‌ها نامعتبر است.", 400)
			return
		}
		for i := range cods {
			if strings.TrimSpace(cods[i]) == "" && strings.TrimSpace(names[i]) == "" {
				continue
			}
			if strings.TrimSpace(cods[i]) == "" || strings.TrimSpace(names[i]) == "" || strings.TrimSpace(dates[i]) == "" || strings.TrimSpace(hours[i]) == "" {
				http.Error(w, "اطلاعات مجری ناقص است.", 400)
				return
			}
		}
		mc, mn, mq, mv := r.Form["material_cod[]"], r.Form["material_name[]"], r.Form["material_qty[]"], r.Form["material_vahed[]"]
		if len(mc) != len(mn) || len(mc) != len(mq) || len(mc) != len(mv) {
			http.Error(w, "ساختار اطلاعات مواد نامعتبر است.", 400)
			return
		}
		for i := range mc {
			mcode, mname, mqty := strings.TrimSpace(mc[i]), strings.TrimSpace(mn[i]), strings.TrimSpace(mq[i])
			if mcode == "" && mname == "" {
				continue
			}
			if mcode == "" || mname == "" || mqty == "" {
				http.Error(w, "اطلاعات ماده مصرفی ناقص است.", 400)
				return
			}
			if _, e := strconv.ParseFloat(mqty, 64); e != nil {
				http.Error(w, "تعداد ماده مصرفی نامعتبر است.", 400)
				return
			}
			var expected string
			if e = d.QueryRowContext(r.Context(), "SELECT name FROM kalajadid WHERE cod=@p1", mcode).Scan(&expected); e != nil || strings.TrimSpace(expected) != mname {
				http.Error(w, "این قطعه در فهرست کالاها وجود ندارد یا کد و نام آن مطابقت ندارند؛ درخواست ثبت نشد.", 400)
				return
			}
		}
		tx, e := d.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
		if e != nil {
			http.Error(w, "ثبت درخواست انجام نشد.", 500)
			return
		}
		defer tx.Rollback()
		n, e := nextRequestIDTx(tx)
		if e != nil {
			http.Error(w, "تولید شماره درخواست انجام نشد.", 500)
			return
		}
		for i, x := range workTypes {
			flags[i] = 0
			if r.FormValue("wt_"+x.Key) != "" {
				flags[i] = 1
			}
			if dup && (x.Key == "etefaghi" || x.Key == "tekrary") {
				flags[i] = 1
			}
		}
		requester := strings.TrimSpace(r.FormValue("darkhastkonande"))
		if s.Role != "admin" {
			requester = s.FullName
			if requester == "" {
				requester = s.Username
			}
		}
		var id int64
		e = tx.QueryRowContext(r.Context(), `INSERT INTO data(shomare_darkhast,etefaghi,pishgirane,asasy,tekrary,sayer,namdastgah,codedastgah,sharhenaghs,device_operational_status,darkhastkonande,tarikhdarkhast,timedarkhast,status,is_completed) OUTPUT INSERTED.id VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,'pending',0)`, n, flags[0], flags[1], flags[2], flags[3], flags[4], name, cod, desc, status, requester, date, tm).Scan(&id)
		if e != nil {
			http.Error(w, "ثبت درخواست انجام نشد.", 500)
			return
		}
		for i := range cods {
			if strings.TrimSpace(cods[i]) == "" {
				continue
			}
			if _, e = tx.ExecContext(r.Context(), "INSERT INTO mojry(kod_mojri,nam_mojri,shomare_darkhast,tarikh,saat,kod_dastgah) VALUES(@p1,@p2,@p3,@p4,@p5,@p6)", strings.TrimSpace(cods[i]), strings.TrimSpace(names[i]), id, strings.TrimSpace(dates[i]), strings.TrimSpace(hours[i]), cod); e != nil {
				http.Error(w, "ثبت مجری انجام نشد.", 500)
				return
			}
		}
		for i := range mc {
			if strings.TrimSpace(mc[i]) == "" {
				continue
			}
			if _, e = tx.ExecContext(r.Context(), "INSERT INTO mvademasrafi(code,name,qty,vahed,shomare_darkhast,kod_dastgah,tarikh) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7)", strings.TrimSpace(mc[i]), strings.TrimSpace(mn[i]), strings.TrimSpace(mq[i]), strings.TrimSpace(mv[i]), id, cod, date); e != nil {
				http.Error(w, "ثبت ماده مصرفی انجام نشد.", 500)
				return
			}
		}
		_ = recordRequestEvent(tx, id, s, "created", fmt.Sprintf("درخواست شماره %d ثبت شد.", n))
		_ = auditRequest(tx, id, s, fmt.Sprintf("ثبت درخواست شماره %d", n))
		notifyReviewers(tx, id, n, cod, "ثبت")
		if e = tx.Commit(); e != nil {
			http.Error(w, "ثبت درخواست انجام نشد.", 500)
			return
		}
		http.Redirect(w, r, "/requests/"+strconv.FormatInt(id, 10)+"?created=1", http.StatusSeeOther)
		return
	}
	rows, e := d.QueryContext(r.Context(), "SELECT cod,name FROM dastgahjadid ORDER BY name")
	if e != nil {
		http.Error(w, "device query failed", 500)
		return
	}
	defer rows.Close()
	type D struct{ Cod, Name string }
	ds := []D{}
	for rows.Next() {
		var x D
		if rows.Scan(&x.Cod, &x.Name) == nil {
			ds = append(ds, x)
		}
	}
	web.Render(w, "request_form.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "NextID": nextRequestIDDirect(d), "Today": jalali.TodayString(), "Now": jalali.NowTimeString(), "CSRFToken": s.CSRFToken, "Devices": ds, "WorkTypes": workTypes, "Statuses": operationalStatuses})
}
func nextRequestIDDirect(d *sql.DB) int64 {
	var n sql.NullInt64
	if d.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data").Scan(&n) != nil {
		return 1
	}
	return n.Int64 + 1
}

func (h RequestHandler) DeviceSearch(w http.ResponseWriter, r *http.Request) {
	d, s, e := h.db(r)
	if e != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"devices": []any{}, "error": "unauthorized"})
		return
	}
	// pooled: do not close company DB
	if !allowed(s, "repair.request_create", "repair.request_search", "repair.daily_inspection") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"devices": []any{}, "error": "forbidden"})
		return
	}
	q := norm(r.URL.Query().Get("q"))
	type D struct {
		Cod  string `json:"cod"`
		Name string `json:"name"`
	}
	rows, e := d.QueryContext(r.Context(), "SELECT cod,name FROM dastgahjadid ORDER BY name")
	if e != nil {
		log.Printf("device autocomplete SQL error: %v", e)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"devices": []D{}, "error": "device_query_failed"})
		return
	}
	defer rows.Close()
	out := []D{}
	for rows.Next() {
		var x D
		if rows.Scan(&x.Cod, &x.Name) != nil {
			continue
		}
		if q == "" || strings.Contains(norm(x.Name), q) || strings.Contains(norm(x.Cod), q) {
			out = append(out, x)
		}
	}
	if e = rows.Err(); e != nil {
		log.Printf("device autocomplete rows error: %v", e)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"devices": []D{}, "error": "device_read_failed"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}
func (h RequestHandler) DeviceHistory(w http.ResponseWriter, r *http.Request) {
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.request_create") {
		http.Error(w, "forbidden", 403)
		return
	}
	cod := strings.TrimSpace(r.URL.Query().Get("cod"))
	rows, e := d.QueryContext(r.Context(), "SELECT TOP 20 codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,sharhekareanjamshode FROM data WHERE codedastgah=@p1 ORDER BY id DESC", cod)
	if e != nil {
		http.Error(w, "history failed", 500)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var c, n, dt, ds, work sql.NullString
		if rows.Scan(&c, &n, &dt, &ds, &work) == nil {
			out = append(out, map[string]any{"codedastgah": c.String, "namdastgah": n.String, "tarikhdarkhast": dt.String, "sharhenaghs": ds.String, "sharhekareanjamshode": work.String})
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (h RequestHandler) Search(w http.ResponseWriter, r *http.Request) {
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	a := r.URL.Query()
	q := strings.TrimSpace(a.Get("q"))
	status := strings.TrimSpace(a.Get("status"))
	from := strings.TrimSpace(a.Get("from"))
	to := strings.TrimSpace(a.Get("to"))
	deviceCode := strings.TrimSpace(a.Get("device_code"))
	if deviceCode == "" {
		deviceCode = strings.TrimSpace(a.Get("device"))
	}
	deviceName := strings.TrimSpace(a.Get("device_name"))
	requester := strings.TrimSpace(a.Get("requester"))
	requestType := strings.TrimSpace(a.Get("type"))
	sqlq := "SELECT id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,CASE WHEN ISNULL(is_completed,0)=1 OR status='completed' THEN 'completed' WHEN status='in_progress' THEN 'in_progress' ELSE 'pending' END AS display_status FROM data WHERE 1=1"
	p := []any{}
	// The dashboard's repeated-failure link must show only requests explicitly
	// marked as repeated in the database, matching the dashboard counter.
	if requestType == "repeated" {
		sqlq += " AND ISNULL(tekrary,0)=1"
	}
	if q != "" {
		sqlq += " AND (CAST(shomare_darkhast AS NVARCHAR(50)) LIKE ? OR CAST(codedastgah AS NVARCHAR(255)) LIKE ? OR CAST(namdastgah AS NVARCHAR(255)) LIKE ? OR sharhenaghs LIKE ?)"
		v := "%" + q + "%"
		p = append(p, v, v, v, v)
	}
	if from != "" {
		sqlq += " AND tarikhdarkhast >= ?"
		p = append(p, from)
	}
	if to != "" {
		sqlq += " AND tarikhdarkhast <= ?"
		p = append(p, to)
	}
	if deviceCode != "" {
		sqlq += " AND CAST(codedastgah AS NVARCHAR(255)) LIKE ?"
		p = append(p, "%"+deviceCode+"%")
	}
	if deviceName != "" {
		sqlq += " AND CAST(namdastgah AS NVARCHAR(255)) LIKE ?"
		p = append(p, "%"+deviceName+"%")
	}
	if requester != "" {
		sqlq += " AND CAST(darkhastkonande AS NVARCHAR(255)) LIKE ?"
		p = append(p, "%"+requester+"%")
	}
	if status == "pending" || status == "in_progress" {
		sqlq += " AND status=?"
		p = append(p, status)
	} else if status == "completed" {
		sqlq += " AND (status=? OR is_completed=1)"
		p = append(p, status)
	}
	countSQL := strings.Replace(sqlq, "SELECT id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,CASE WHEN ISNULL(is_completed,0)=1 OR status='completed' THEN 'completed' WHEN status='in_progress' THEN 'in_progress' ELSE 'pending' END AS display_status FROM data WHERE 1=1", "SELECT COUNT_BIG(1) FROM data WHERE 1=1", 1)
	for i := 1; strings.Contains(countSQL, "?"); i++ {
		countSQL = strings.Replace(countSQL, "?", fmt.Sprintf("@p%d", i), 1)
	}
	var total int64
	if e = d.QueryRowContext(r.Context(), countSQL, p...).Scan(&total); e != nil {
		log.Printf("request search count SQL error: %v | query=%s | params=%v", e, countSQL, p)
		http.Error(w, "search failed", 500)
		return
	}
	const pageSize = 100
	page, _ := strconv.Atoi(a.Get("page"))
	if page < 1 {
		page = 1
	}
	totalPages := int((total + pageSize - 1) / pageSize)
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	offset := (page - 1) * pageSize
	queryArgs := append(append([]any{}, p...), offset, pageSize)
	sqlq += " ORDER BY id DESC OFFSET ? ROWS FETCH NEXT ? ROWS ONLY"
	for i := 1; strings.Contains(sqlq, "?"); i++ {
		sqlq = strings.Replace(sqlq, "?", fmt.Sprintf("@p%d", i), 1)
	}
	rows, e := d.QueryContext(r.Context(), sqlq, queryArgs...)
	if e != nil {
		log.Printf("request search SQL error: %v | query=%s | params=%v", e, sqlq, p)
		http.Error(w, "search failed", 500)
		return
	}
	defer rows.Close()
	type R struct {
		ID, Number                     int64
		Code, Name, Date, Desc, Status string
	}
	rs := []R{}
	for rows.Next() {
		var x R
		if e = rows.Scan(&x.ID, &x.Number, &x.Code, &x.Name, &x.Date, &x.Desc, &x.Status); e != nil {
			log.Printf("request search row scan error: %v", e)
			http.Error(w, "search failed", 500)
			return
		}
		rs = append(rs, x)
	}
	if e = rows.Err(); e != nil {
		log.Printf("request search row iteration error: %v", e)
		http.Error(w, "search failed", 500)
		return
	}
	prevURL, nextURL := "", ""
	values := url.Values{}
	for key, vals := range a {
		if key != "page" {
			for _, value := range vals {
				values.Add(key, value)
			}
		}
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page-1))
		prevURL = "/requests/search?" + values.Encode()
	}
	if page < totalPages {
		values.Set("page", strconv.Itoa(page+1))
		nextURL = "/requests/search?" + values.Encode()
	}
	web.Render(w, "request_search.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "Rows": rs, "Query": q, "Status": status, "From": from, "To": to, "DeviceCode": deviceCode, "DeviceName": deviceName, "Requester": requester, "CSRFToken": s.CSRFToken, "Page": page, "PageSize": pageSize, "Total": total, "TotalPages": totalPages, "PrevURL": prevURL, "NextURL": nextURL})
}

func (h RequestHandler) Delete(w http.ResponseWriter, r *http.Request) {
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if s.Role != "admin" {
		http.Error(w, "forbidden", 403)
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/requests/")
	idStr = strings.TrimSuffix(idStr, "/delete")
	id, e := strconv.ParseInt(idStr, 10, 64)
	if e != nil {
		http.Error(w, "invalid request id", 400)
		return
	}
	tx, e := d.BeginTx(r.Context(), nil)
	if e != nil {
		http.Error(w, "delete failed", 500)
		return
	}
	defer tx.Rollback()
	var number sql.NullInt64
	var code sql.NullString
	if e = tx.QueryRowContext(r.Context(), "SELECT shomare_darkhast,codedastgah FROM data WHERE id=@p1", id).Scan(&number, &code); e != nil {
		if e == sql.ErrNoRows {
			http.Error(w, "request not found", 404)
			return
		}
		http.Error(w, "delete failed", 500)
		return
	}
	desc := fmt.Sprintf("درخواست شماره %d حذف شد.", number.Int64)
	_ = recordRequestEvent(tx, id, s, "deleted", desc)
	_ = auditRequest(tx, id, s, fmt.Sprintf("حذف درخواست شماره %d", number.Int64))
	if _, e = tx.ExecContext(r.Context(), "DELETE FROM mojry WHERE shomare_darkhast IN (@p1,@p2)", id, number); e != nil {
		http.Error(w, "delete failed", 500)
		return
	}
	if _, e = tx.ExecContext(r.Context(), "DELETE FROM mvademasrafi WHERE shomare_darkhast IN (@p1,@p2)", id, number); e != nil {
		http.Error(w, "delete failed", 500)
		return
	}
	if _, e = tx.ExecContext(r.Context(), "DELETE FROM data WHERE id=@p1", id); e != nil {
		http.Error(w, "delete failed", 500)
		return
	}
	if e = tx.Commit(); e != nil {
		http.Error(w, "delete failed", 500)
		return
	}
	http.Redirect(w, r, auth.SafeNextURL(r.FormValue("next"), "/requests"), http.StatusSeeOther)
}

const requestEditLockLeaseSeconds = 90

func ensureRequestEditLockTable(db *sql.DB) error {
	_, err := db.Exec(`IF OBJECT_ID('dbo.repair_request_locks','U') IS NULL
	BEGIN
		BEGIN TRY
			CREATE TABLE dbo.repair_request_locks (
				request_id BIGINT NOT NULL PRIMARY KEY,
				user_id BIGINT NOT NULL,
				username NVARCHAR(255) NOT NULL,
				lock_token NVARCHAR(128) NOT NULL,
				expires_at DATETIME2 NOT NULL
			)
		END TRY
		BEGIN CATCH
			IF OBJECT_ID('dbo.repair_request_locks','U') IS NULL THROW;
		END CATCH
	END`)
	return err
}

func acquireRequestEditLock(db *sql.DB, requestID int64, s *auth.Session) (string, error) {
	if strings.TrimSpace(s.CSRFToken) == "" {
		return "", fmt.Errorf("session lock token unavailable")
	}
	if err := ensureRequestEditLockTable(db); err != nil {
		return "", err
	}
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var owner, token string
	var userID int64
	var active int
	err = tx.QueryRow(`SELECT user_id, username, lock_token,
		CASE WHEN expires_at > SYSUTCDATETIME() THEN 1 ELSE 0 END
		FROM dbo.repair_request_locks WITH (UPDLOCK,HOLDLOCK) WHERE request_id=@p1`, requestID).
		Scan(&userID, &owner, &token, &active)
	if err == sql.ErrNoRows {
		owner = strings.TrimSpace(s.FullName)
		if owner == "" {
			owner = s.Username
		}
		_, err = tx.Exec(`INSERT INTO dbo.repair_request_locks(request_id,user_id,username,lock_token,expires_at)
			VALUES(@p1,@p2,@p3,@p4,DATEADD(SECOND,@p5,SYSUTCDATETIME()))`,
			requestID, s.UserID, owner, s.CSRFToken, requestEditLockLeaseSeconds)
		if err != nil {
			return "", err
		}
		return "", tx.Commit()
	}
	if err != nil {
		return "", err
	}
	if active == 0 || (userID == s.UserID && token == s.CSRFToken) {
		owner = strings.TrimSpace(s.FullName)
		if owner == "" {
			owner = s.Username
		}
		_, err = tx.Exec(`UPDATE dbo.repair_request_locks SET user_id=@p2, username=@p3, lock_token=@p4,
			expires_at=DATEADD(SECOND,@p5,SYSUTCDATETIME()) WHERE request_id=@p1`,
			requestID, s.UserID, owner, s.CSRFToken, requestEditLockLeaseSeconds)
		if err != nil {
			return "", err
		}
		return "", tx.Commit()
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	if strings.TrimSpace(owner) == "" {
		owner = "کاربر دیگر"
	}
	return owner, nil
}

func ownsRequestEditLock(db *sql.DB, requestID int64, s *auth.Session) (bool, error) {
	if err := ensureRequestEditLockTable(db); err != nil {
		return false, err
	}
	var n int
	err := db.QueryRow(`SELECT COUNT(1) FROM dbo.repair_request_locks
		WHERE request_id=@p1 AND user_id=@p2 AND lock_token=@p3 AND expires_at > SYSUTCDATETIME()`,
		requestID, s.UserID, s.CSRFToken).Scan(&n)
	return n == 1, err
}

func releaseRequestEditLock(db *sql.DB, requestID int64, s *auth.Session) error {
	if err := ensureRequestEditLockTable(db); err != nil {
		return err
	}
	_, err := db.Exec(`DELETE FROM dbo.repair_request_locks WHERE request_id=@p1 AND user_id=@p2 AND lock_token=@p3`,
		requestID, s.UserID, s.CSRFToken)
	return err
}

// RequestEditLock handles the lease heartbeat and best-effort release sent when
// the editor navigates away or the browser closes. Expiration is the fallback.
func (h RequestHandler) RequestEditLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusUnauthorized)
		return
	}
	if !allowed(s, "repair.request_create", "repair.request_review", "repair.request_search") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err = r.ParseForm(); err != nil || !auth.ValidCSRFToken(s.CSRFToken, r.FormValue("csrf_token")) {
		http.Error(w, "invalid csrf token", http.StatusForbidden)
		return
	}
	idText := strings.TrimPrefix(r.URL.Path, "/api/request-lock/")
	id, err := strconv.ParseInt(strings.TrimSuffix(idText, "/"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid request id", http.StatusBadRequest)
		return
	}
	switch r.FormValue("action") {
	case "heartbeat":
		if err = ensureRequestEditLockTable(db); err != nil {
			http.Error(w, "lock storage unavailable", http.StatusInternalServerError)
			return
		}
		res, e := db.ExecContext(r.Context(), `UPDATE dbo.repair_request_locks
			SET expires_at=DATEADD(SECOND,@p4,SYSUTCDATETIME())
			WHERE request_id=@p1 AND user_id=@p2 AND lock_token=@p3 AND expires_at > SYSUTCDATETIME()`,
			id, s.UserID, s.CSRFToken, requestEditLockLeaseSeconds)
		if e != nil {
			http.Error(w, "lock heartbeat failed", http.StatusInternalServerError)
			return
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			http.Error(w, "قفل این درخواست منقضی شده است؛ صفحه را دوباره باز کنید.", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "release":
		if err = releaseRequestEditLock(db, id, s); err != nil {
			http.Error(w, "lock release failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "invalid lock action", http.StatusBadRequest)
	}
}

func (h RequestHandler) MaterialSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	d, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusUnauthorized)
		return
	}
	if !allowed(s, "repair.request_create", "repair.request_review", "repair.request_search") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte("[]"))
		return
	}
	rows, err := d.QueryContext(r.Context(), `
		SELECT TOP 30 CAST(cod AS NVARCHAR(100)), name, vahed
		FROM kalajadid
		WHERE CAST(cod AS NVARCHAR(100)) LIKE @p1 OR name LIKE @p2
		ORDER BY CASE WHEN CAST(cod AS NVARCHAR(100))=@p3 THEN 0 WHEN name=@p4 THEN 1 ELSE 2 END, name
	`, "%"+q+"%", "%"+q+"%", q, q)
	if err != nil {
		log.Printf("material search failed: %v", err)
		http.Error(w, "material search failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type item struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Unit string `json:"unit"`
	}
	items := make([]item, 0, 30)
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.Code, &x.Name, &x.Unit); err != nil {
			http.Error(w, "material search failed", http.StatusInternalServerError)
			return
		}
		items = append(items, x)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "material search failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(items)
}

func (h RequestHandler) Edit(w http.ResponseWriter, r *http.Request) {
	editStarted := time.Now()
	editStage := editStarted
	defer func() { log.Printf("request_edit_timing path=%q total=%s", r.URL.Path, time.Since(editStarted)) }()
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.request_review", "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensureRequestDetailIndexes(d); err != nil {
		log.Printf("request edit index initialization failed: %v", err)
	}
	log.Printf("request_edit_timing path=%q stage=index_check elapsed=%s", r.URL.Path, time.Since(editStage))
	editStage = time.Now()
	path := strings.TrimPrefix(r.URL.Path, "/requests/")
	isCompletePath := strings.HasSuffix(path, "/complete")
	path = strings.TrimSuffix(path, "/edit")
	path = strings.TrimSuffix(path, "/complete")
	idStr := strings.TrimSuffix(path, "/")
	id, e := strconv.ParseInt(idStr, 10, 64)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	// Resolve internal row ID first, then fall back to the displayed request number.
	// Separate queries avoid implicit SQL Server type conversions on legacy data.
	var resolvedID int64
	e = d.QueryRowContext(r.Context(), "SELECT id FROM data WHERE id=@p1", id).Scan(&resolvedID)
	if e == sql.ErrNoRows {
		e = d.QueryRowContext(r.Context(), "SELECT TOP 1 id FROM data WHERE CAST(shomare_darkhast AS NVARCHAR(50))=@p1 ORDER BY id DESC", strconv.FormatInt(id, 10)).Scan(&resolvedID)
	}
	if e != nil {
		if e != sql.ErrNoRows {
			log.Printf("request edit identifier resolution failed: method=%s url=%s url_id=%d err=%v", r.Method, r.URL.Path, id, e)
		} else {
			log.Printf("request edit request not found: method=%s url=%s url_id=%d (checked data.id and data.shomare_darkhast)", r.Method, r.URL.Path, id)
		}
		http.NotFound(w, r)
		return
	}
	id = resolvedID
	log.Printf("request_edit_timing request_id=%d stage=identifier_resolution elapsed=%s", id, time.Since(editStage))
	editStage = time.Now()
	if r.Method == http.MethodGet {
		owner, lockErr := acquireRequestEditLock(d, id, s)
		if lockErr != nil {
			log.Printf("request edit lock acquire failed: request_id=%d err=%v", id, lockErr)
			http.Error(w, "قفل درخواست ایجاد نشد؛ دوباره تلاش کنید.", http.StatusInternalServerError)
			return
		}
		if owner != "" {
			http.Error(w, "این درخواست در اختیار کاربر دیگری است: "+owner, http.StatusConflict)
			return
		}
	} else if r.Method == http.MethodPost {
		owned, lockErr := ownsRequestEditLock(d, id, s)
		if lockErr != nil {
			http.Error(w, "بررسی قفل درخواست ناموفق بود.", http.StatusInternalServerError)
			return
		}
		if !owned {
			http.Error(w, "قفل ویرایش این درخواست منقضی شده یا متعلق به این نشست نیست. صفحه را دوباره باز کنید.", http.StatusConflict)
			return
		}
	} else {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	log.Printf("request_edit_timing request_id=%d stage=lock elapsed=%s", id, time.Since(editStage))
	editStage = time.Now()
	if r.Method == "POST" {
		if e = r.ParseForm(); e != nil {
			http.Error(w, "invalid form", 400)
			return
		}
		// Request registration fields are immutable for non-admin reviewers, even if a forged POST supplies them.
		if s.Role != "admin" {
			var date, tm, requester, code, device, description, operational string
			var flags [5]int
			err := d.QueryRowContext(r.Context(), `SELECT ISNULL(tarikhdarkhast,''),ISNULL(timedarkhast,''),ISNULL(darkhastkonande,''),ISNULL(codedastgah,''),ISNULL(namdastgah,''),ISNULL(sharhenaghs,''),ISNULL(device_operational_status,''),ISNULL(etefaghi,0),ISNULL(pishgirane,0),ISNULL(asasy,0),ISNULL(tekrary,0),ISNULL(sayer,0) FROM data WHERE id=@p1`, id).Scan(&date, &tm, &requester, &code, &device, &description, &operational, &flags[0], &flags[1], &flags[2], &flags[3], &flags[4])
			if err != nil {
				http.Error(w, "خواندن اطلاعات اصلی درخواست ناموفق بود.", http.StatusInternalServerError)
				return
			}
			for key, value := range map[string]string{"tarikhdarkhast": date, "timedarkhast": tm, "darkhastkonande": requester, "codedastgah": code, "namdastgah": device, "sharhenaghs": description, "device_operational_status": operational} {
				r.Form.Set(key, value)
			}
			for i, key := range []string{"etefaghi", "pishgirane", "asasy", "tekrary", "sayer"} {
				r.Form.Del("wt_" + key)
				if flags[i] != 0 {
					r.Form.Set("wt_"+key, "on")
				}
			}
		}
		cod, name, desc := strings.TrimSpace(r.FormValue("codedastgah")), strings.TrimSpace(r.FormValue("namdastgah")), strings.TrimSpace(r.FormValue("sharhenaghs"))
		requestDate, requestTime, requester := strings.TrimSpace(r.FormValue("tarikhdarkhast")), strings.TrimSpace(r.FormValue("timedarkhast")), strings.TrimSpace(r.FormValue("darkhastkonande"))
		if cod == "" || name == "" || desc == "" || requestDate == "" || requestTime == "" || requester == "" {
			http.Error(w, "تاریخ، ساعت، درخواست‌کننده، کد و نام دستگاه و شرح خرابی الزامی است.", 400)
			return
		}
		hasWorkType := false
		for _, x := range workTypes {
			if r.FormValue("wt_"+x.Key) != "" {
				hasWorkType = true
				break
			}
		}
		if !hasWorkType {
			http.Error(w, "حداقل یک نوع کار درخواستی را انتخاب کنید.", 400)
			return
		}
		var currentStatus, originalCode, originalName string
		if e = d.QueryRowContext(r.Context(), "SELECT ISNULL(status,''),ISNULL(codedastgah,''),ISNULL(namdastgah,'') FROM data WHERE id=@p1", id).Scan(&currentStatus, &originalCode, &originalName); e != nil {
			http.NotFound(w, r)
			return
		}
		// Preserve existing legacy device details when unchanged; validate the catalog pair only when the device is edited.
		if cod != strings.TrimSpace(originalCode) || name != strings.TrimSpace(originalName) {
			var dn string
			if e = d.QueryRowContext(r.Context(), "SELECT name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&dn); e != nil || strings.TrimSpace(dn) != name {
				http.Error(w, "کد یا نام دستگاه جدید در فهرست دستگاه‌ها معتبر نیست؛ دستگاه را از فهرست معتبر انتخاب کنید.", 400)
				return
			}
		}
		status := strings.TrimSpace(r.FormValue("device_operational_status"))
		if !validStatus(status) {
			http.Error(w, "وضعیت فعلی دستگاه نامعتبر است.", 400)
			return
		}
		action := r.FormValue("action")
		if action != "complete" && action != "save_progress" {
			http.Error(w, "عملیات درخواست نامعتبر است.", 400)
			return
		}
		if action == "save_progress" && currentStatus != "pending" && currentStatus != "in_progress" {
			http.Error(w, "فقط درخواست‌های در انتظار بررسی یا در حال بررسی قابل انتقال به مرحله بررسی هستند.", 400)
			return
		}
		cods, names, dates, hours := r.Form["contractor_cod[]"], r.Form["contractor_name[]"], r.Form["contractor_date[]"], r.Form["contractor_hours[]"]
		if len(cods) != len(names) || len(cods) != len(dates) || len(cods) != len(hours) {
			http.Error(w, "ساختار اطلاعات مجری‌ها نامعتبر است.", 400)
			return
		}
		validContractors := 0
		for i := range cods {
			cod := strings.TrimSpace(cods[i])
			name := strings.TrimSpace(names[i])
			datev := strings.TrimSpace(dates[i])
			hr := strings.TrimSpace(hours[i])
			if cod == "" && name == "" && datev == "" && hr == "" {
				continue
			}
			if cod == "" || name == "" || datev == "" || hr == "" {
				http.Error(w, "اطلاعات مجری ناقص است.", 400)
				return
			}
			var expected string
			if e = d.QueryRowContext(r.Context(), `SELECT name FROM dbo.mojryjadid WHERE CAST(cod AS NVARCHAR(100))=@p1
UNION ALL
SELECT COALESCE(NULLIF(LTRIM(RTRIM(full_name)),''),username)
FROM dbo.users
WHERE CONCAT('ADMIN:',CAST(id AS NVARCHAR(30)))=@p1
AND LOWER(LTRIM(RTRIM(ISNULL(role,''))))='admin' AND ISNULL(is_active,1)=1`, cod).Scan(&expected); e != nil || strings.TrimSpace(expected) != name {
				http.Error(w, "کد یا نام مجری معتبر نیست؛ اطلاعات درخواست ثبت نشد.", 400)
				return
			}
			validContractors++
		}
		if action == "complete" {
			if message := validateCompletionReportFields(r); message != "" {
				http.Error(w, message, http.StatusBadRequest)
				return
			}
			if validContractors == 0 {
				http.Error(w, "برای تکمیل درخواست، حداقل یک مجری همراه با تاریخ و نفرساعت ثبت کنید.", 400)
				return
			}
		}
		mc, mn, mq, mv := r.Form["material_cod[]"], r.Form["material_name[]"], r.Form["material_qty[]"], r.Form["material_vahed[]"]
		if len(mc) != len(mn) || len(mc) != len(mq) || len(mc) != len(mv) {
			http.Error(w, "ساختار اطلاعات مواد نامعتبر است.", 400)
			return
		}
		for i := range mc {
			cod := strings.TrimSpace(mc[i])
			name := strings.TrimSpace(mn[i])
			qty := strings.TrimSpace(mq[i])
			if cod == "" && name == "" {
				continue
			}
			if cod == "" || name == "" || qty == "" {
				http.Error(w, "اطلاعات ماده مصرفی ناقص است.", 400)
				return
			}
			if _, e = strconv.ParseFloat(qty, 64); e != nil {
				http.Error(w, "تعداد ماده مصرفی نامعتبر است.", 400)
				return
			}
			var expected string
			if e = d.QueryRowContext(r.Context(), "SELECT name FROM kalajadid WHERE cod=@p1", cod).Scan(&expected); e != nil || strings.TrimSpace(expected) != name {
				http.Error(w, "کد یا نام کالا معتبر نیست؛ اطلاعات درخواست ثبت نشد.", 400)
				return
			}
		}
		tx, e := d.BeginTx(r.Context(), nil)
		if e != nil {
			http.Error(w, "ویرایش انجام نشد.", 500)
			return
		}
		defer tx.Rollback()
		var number int64
		if e = tx.QueryRowContext(r.Context(), "SELECT shomare_darkhast FROM data WHERE id=@p1", id).Scan(&number); e != nil {
			log.Printf("request completion failed to load request number: method=%s url=%s internal_id=%d action=%s err=%v", r.Method, r.URL.Path, id, action, e)
			if e == sql.ErrNoRows {
				http.Error(w, "درخواست هنگام ذخیره پیدا نشد؛ صفحه را تازه‌سازی کنید.", http.StatusConflict)
			} else {
				http.Error(w, "خواندن شماره درخواست هنگام ذخیره ناموفق بود.", http.StatusInternalServerError)
			}
			return
		}
		workFlag := func(k string) int {
			if r.FormValue("wt_"+k) != "" {
				return 1
			}
			return 0
		}
		depFlag := func(k string) int {
			if r.FormValue("dep_"+k) != "" {
				return 1
			}
			return 0
		}
		_, e = tx.ExecContext(r.Context(), `UPDATE data SET etefaghi=@p1,pishgirane=@p2,asasy=@p3,tekrary=@p4,sayer=@p5,barghi=@p6,mekanik=@p7,abzarsazi=@p8,taminghate=@p9,kontrol=@p10,tasisat=@p11,tolid=@p12,sayertakhir=@p13,tarikhdarkhast=@p14,timedarkhast=@p15,darkhastkonande=@p16,namdastgah=@p17,codedastgah=@p18,sharhenaghs=@p19,device_operational_status=@p20,sharhekareanjamshode=@p21,tarikhstart=@p22,timestart=@p23,tarikhend=@p24,timeEnd=@p25,timetavaghofdastgah=@p26,tozihat=@p27,status=@p28,is_completed=@p29 WHERE id=@p30`, workFlag("etefaghi"), workFlag("pishgirane"), workFlag("asasy"), workFlag("tekrary"), workFlag("sayer"), depFlag("barghi"), depFlag("mekanik"), depFlag("abzarsazi"), depFlag("taminghate"), depFlag("kontrol"), depFlag("tasisat"), depFlag("tolid"), depFlag("sayertakhir"), requestDate, requestTime, requester, name, cod, desc, status, r.FormValue("sharhekareanjamshode"), r.FormValue("tarikhstart"), r.FormValue("timestart"), r.FormValue("tarikhend"), r.FormValue("timeEnd"), r.FormValue("timetavaghofdastgah"), r.FormValue("tozihat"), func() string {
			if action == "save_progress" {
				return "in_progress"
			}
			return "completed"
		}(), func() int {
			if action == "save_progress" {
				return 0
			}
			return 1
		}(), id)
		if e != nil {
			log.Printf("request save update failed: url=%s internal_id=%d action=%s err=%v", r.URL.Path, id, action, e)
			http.Error(w, "ذخیره درخواست انجام نشد.", 500)
			return
		}
		if _, e = tx.ExecContext(r.Context(), "DELETE FROM mojry WHERE shomare_darkhast IN (@p1,@p2)", id, number); e != nil {
			http.Error(w, "حذف مجری‌های قبلی انجام نشد.", 500)
			return
		}
		if _, e = tx.ExecContext(r.Context(), "DELETE FROM mvademasrafi WHERE shomare_darkhast IN (@p1,@p2)", id, number); e != nil {
			http.Error(w, "حذف مواد قبلی انجام نشد.", 500)
			return
		}
		cods, names, dates, hours = r.Form["contractor_cod[]"], r.Form["contractor_name[]"], r.Form["contractor_date[]"], r.Form["contractor_hours[]"]
		for i := 0; i < len(cods); i++ {
			if strings.TrimSpace(cods[i]) == "" {
				continue
			}
			nm := ""
			if i < len(names) {
				nm = strings.TrimSpace(names[i])
			}
			dt := ""
			if i < len(dates) {
				dt = strings.TrimSpace(dates[i])
			}
			hr := ""
			if i < len(hours) {
				hr = strings.TrimSpace(hours[i])
			}
			if _, e = tx.ExecContext(r.Context(), "INSERT INTO mojry(kod_mojri,nam_mojri,shomare_darkhast,tarikh,saat,kod_dastgah) VALUES(@p1,@p2,@p3,@p4,@p5,@p6)", strings.TrimSpace(cods[i]), nm, number, dt, hr, cod); e != nil {
				http.Error(w, "ثبت مجری انجام نشد.", 500)
				return
			}
		}
		mc, mn, mq, mv = r.Form["material_cod[]"], r.Form["material_name[]"], r.Form["material_qty[]"], r.Form["material_vahed[]"]
		for i := 0; i < len(mc); i++ {
			if strings.TrimSpace(mc[i]) == "" {
				continue
			}
			nm, q, v := "", "", ""
			if i < len(mn) {
				nm = strings.TrimSpace(mn[i])
			}
			if i < len(mq) {
				q = strings.TrimSpace(mq[i])
			}
			if i < len(mv) {
				v = strings.TrimSpace(mv[i])
			}
			if _, e = tx.ExecContext(r.Context(), "INSERT INTO mvademasrafi(code,name,qty,vahed,shomare_darkhast,kod_dastgah,tarikh) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7)", strings.TrimSpace(mc[i]), nm, q, v, number, cod, r.FormValue("tarikhend")); e != nil {
				http.Error(w, "ثبت ماده مصرفی انجام نشد.", 500)
				return
			}
		}
		eventType := "edited"
		eventDescription := fmt.Sprintf("درخواست شماره %d ویرایش شد.", number)
		if action == "complete" {
			eventType = "completed"
			eventDescription = fmt.Sprintf("درخواست شماره %d تکمیل شد.", number)
		} else if action == "save_progress" {
			eventType = "review"
			eventDescription = fmt.Sprintf("بررسی درخواست شماره %d آغاز شد.", number)
		}
		_ = recordRequestEvent(tx, id, s, eventType, eventDescription)
		_ = auditRequest(tx, id, s, eventDescription)
		if action == "complete" {
			notifyReviewers(tx, id, number, cod, "تکمیل")
		} else {
			notifyReviewers(tx, id, number, cod, "در حال بررسی قرار گرفت")
		}
		if e = tx.Commit(); e != nil {
			log.Printf("request save transaction commit failed: url=%s internal_id=%d action=%s err=%v", r.URL.Path, id, action, e)
			http.Error(w, "ذخیره درخواست انجام نشد.", 500)
			return
		}
		log.Printf("request saved successfully: internal_id=%d request_number=%d action=%s", id, number, action)
		if action == "complete" {
			if releaseErr := releaseRequestEditLock(d, id, s); releaseErr != nil {
				log.Printf("request edit lock release after completion failed: request_id=%d err=%v", id, releaseErr)
			}
		}
		if action == "save_progress" {
			http.Redirect(w, r, "/requests/"+strconv.FormatInt(id, 10)+"/edit", http.StatusSeeOther)
			return
		}
		// Return to the completed request detail so the result is immediately visible.
		http.Redirect(w, r, "/requests/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
		return
	}
	if isCompletePath {
		if _, e = d.ExecContext(r.Context(), "UPDATE data SET status='in_progress', is_completed=0 WHERE id=@p1 AND (status='pending' OR status IS NULL)", id); e != nil {
			log.Printf("request review status update failed: request_id=%d err=%v", id, e)
			http.Error(w, "بررسی درخواست انجام نشد.", http.StatusInternalServerError)
			return
		}
	}
	var row struct {
		ID, Number                                                                                                                  int64
		Code, Name, Date, Time, Requester, Desc, Status, Operational, Work, DateStart, TimeStart, DateEnd, TimeEnd, Downtime, Notes string
		EtE, Pi, As, Te, Sa, DepBarghi, DepMekanik, DepAbzarsazi, DepTaminghate, DepKontrol, DepTasisat, DepTolid, DepSayertakhir   int
	}
	e = d.QueryRowContext(r.Context(), "SELECT id,shomare_darkhast,ISNULL(codedastgah,''),ISNULL(namdastgah,''),ISNULL(tarikhdarkhast,''),ISNULL(timedarkhast,''),ISNULL(darkhastkonande,''),ISNULL(sharhenaghs,''),ISNULL(status,''),ISNULL(device_operational_status,''),ISNULL(sharhekareanjamshode,''),ISNULL(tarikhstart,''),ISNULL(timestart,''),ISNULL(tarikhend,''),ISNULL(timeEnd,''),ISNULL(timetavaghofdastgah,''),ISNULL(tozihat,''),ISNULL(etefaghi,0),ISNULL(pishgirane,0),ISNULL(asasy,0),ISNULL(tekrary,0),ISNULL(sayer,0),ISNULL(barghi,0),ISNULL(mekanik,0),ISNULL(abzarsazi,0),ISNULL(taminghate,0),ISNULL(kontrol,0),ISNULL(tasisat,0),ISNULL(tolid,0),ISNULL(sayertakhir,0) FROM data WHERE id=@p1", id).Scan(&row.ID, &row.Number, &row.Code, &row.Name, &row.Date, &row.Time, &row.Requester, &row.Desc, &row.Status, &row.Operational, &row.Work, &row.DateStart, &row.TimeStart, &row.DateEnd, &row.TimeEnd, &row.Downtime, &row.Notes, &row.EtE, &row.Pi, &row.As, &row.Te, &row.Sa, &row.DepBarghi, &row.DepMekanik, &row.DepAbzarsazi, &row.DepTaminghate, &row.DepKontrol, &row.DepTasisat, &row.DepTolid, &row.DepSayertakhir)
	if e != nil {
		log.Printf("request edit detail query failed: request_id=%d err=%v", id, e)
		http.NotFound(w, r)
		return
	}
	log.Printf("request_edit_timing request_id=%d stage=main_request elapsed=%s", id, time.Since(editStage))
	editStage = time.Now()
	if row.Status == "completed" && isCompletePath {
		_ = releaseRequestEditLock(d, id, s)
		http.Redirect(w, r, "/requests/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
		return
	}
	contractors, ce := d.QueryContext(r.Context(), "SELECT CAST(cod AS NVARCHAR(100)) AS cod, name FROM dbo.mojryjadid ORDER BY name")
	if ce != nil {
		http.Error(w, "contractor query failed", 500)
		return
	}
	defer contractors.Close()
	type Ref struct{ Cod, Name string }
	var cs []Ref
	for contractors.Next() {
		var x Ref
		if contractors.Scan(&x.Cod, &x.Name) == nil {
			cs = append(cs, x)
		}
	}
	if err := contractors.Err(); err != nil {
		log.Printf("request edit contractor rows error: request_id=%d err=%v", id, err)
	}
	log.Printf("request_edit_timing request_id=%d stage=contractors elapsed=%s count=%d", id, time.Since(editStage), len(cs))
	editStage = time.Now()
	type ExistingContractor struct{ Cod, Name, Date, Hours string }
	type ExistingMaterial struct{ Cod, Name, Qty, Vahed string }
	var existingContractors []ExistingContractor
	cr, ecr := d.QueryContext(r.Context(), "SELECT kod_mojri,nam_mojri,tarikh,saat FROM mojry WHERE shomare_darkhast IN (@p1,@p2) ORDER BY id", id, row.Number)
	if ecr == nil {
		defer cr.Close()
		for cr.Next() {
			var x ExistingContractor
			if cr.Scan(&x.Cod, &x.Name, &x.Date, &x.Hours) == nil {
				existingContractors = append(existingContractors, x)
			}
		}
	}
	var existingMaterials []ExistingMaterial
	mr, emr := d.QueryContext(r.Context(), "SELECT code,name,qty,vahed FROM mvademasrafi WHERE shomare_darkhast IN (@p1,@p2) ORDER BY id", id, row.Number)
	if emr == nil {
		defer mr.Close()
		for mr.Next() {
			var x ExistingMaterial
			if mr.Scan(&x.Cod, &x.Name, &x.Qty, &x.Vahed) == nil {
				existingMaterials = append(existingMaterials, x)
			}
		}
	}
	log.Printf("request_edit_timing request_id=%d stage=existing_rows elapsed=%s contractors=%d materials=%d", id, time.Since(editStage), len(existingContractors), len(existingMaterials))
	editStage = time.Now()
	workSelected := map[string]bool{"etefaghi": row.EtE != 0, "pishgirane": row.Pi != 0, "asasy": row.As != 0, "tekrary": row.Te != 0, "sayer": row.Sa != 0}
	web.Render(w, "request_edit.html", map[string]any{"CSRFToken": s.CSRFToken, "Request": row, "WorkTypes": workTypes, "Statuses": operationalStatuses, "Contractors": cs, "ExistingContractors": existingContractors, "ExistingMaterials": existingMaterials, "WorkSelected": workSelected, "Today": jalali.TodayString(), "Now": jalali.NowTimeString(), "LockRequestID": id, "IsAdmin": s.Role == "admin"})
	log.Printf("request_edit_timing request_id=%d stage=template_render elapsed=%s", id, time.Since(editStage))
}

func formatRequestEventTime(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "—"
	}
	layouts := []string{
		"2006-01-02T15:04:05.9999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.9999999",
		"2006-01-02 15:04:05",
	}
	var parsed time.Time
	var err error
	for _, layout := range layouts {
		parsed, err = time.Parse(layout, value)
		if err == nil {
			break
		}
	}
	if err != nil {
		return value
	}
	parsed = parsed.In(time.Local)
	y, m, d := jalali.GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
	return fmt.Sprintf("%04d/%02d/%02d %s", y, m, d, parsed.Format("15:04:05.0000000"))
}

var requestDetailIndexMu sync.Mutex
var requestDetailIndexesReady = map[*sql.DB]bool{}

// Ensure indexes used by request-detail child lookups exist once per company DB.
func ensureRequestDetailIndexes(db *sql.DB) error {
	requestDetailIndexMu.Lock()
	defer requestDetailIndexMu.Unlock()
	if requestDetailIndexesReady[db] {
		return nil
	}
	const stmt = `
	IF OBJECT_ID('dbo.mojry','U') IS NOT NULL
	AND COL_LENGTH('dbo.mojry','shomare_darkhast') IS NOT NULL
	AND COL_LENGTH('dbo.mojry','id') IS NOT NULL
	AND NOT EXISTS (SELECT 1 FROM sys.indexes WHERE object_id=OBJECT_ID('dbo.mojry') AND name='IX_mojry_request_id_id')
	BEGIN
		BEGIN TRY
			CREATE NONCLUSTERED INDEX IX_mojry_request_id_id ON dbo.mojry(shomare_darkhast,id)
		END TRY
		BEGIN CATCH
			IF ERROR_NUMBER() <> 1913 THROW;
		END CATCH
	END;
	IF OBJECT_ID('dbo.mvademasrafi','U') IS NOT NULL
	AND COL_LENGTH('dbo.mvademasrafi','shomare_darkhast') IS NOT NULL
	AND COL_LENGTH('dbo.mvademasrafi','id') IS NOT NULL
	AND NOT EXISTS (SELECT 1 FROM sys.indexes WHERE object_id=OBJECT_ID('dbo.mvademasrafi') AND name='IX_mvademasrafi_request_id_id')
	BEGIN
		BEGIN TRY
			CREATE NONCLUSTERED INDEX IX_mvademasrafi_request_id_id ON dbo.mvademasrafi(shomare_darkhast,id)
		END TRY
		BEGIN CATCH
			IF ERROR_NUMBER() <> 1913 THROW;
		END CATCH
	END;`
	if _, err := db.Exec(stmt); err != nil {
		return err
	}
	requestDetailIndexesReady[db] = true
	return nil
}

func (h RequestHandler) Detail(w http.ResponseWriter, r *http.Request) {
	detailStarted := time.Now()
	detailStage := detailStarted
	defer func() {
		log.Printf("request_detail_timing path=%q total=%s", r.URL.Path, time.Since(detailStarted))
	}()
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if !allowed(s, "repair.request_search") {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := ensureRequestDetailIndexes(d); err != nil {
		// Keep request access available if an older/custom schema cannot accept the indexes.
		log.Printf("request detail index initialization failed: %v", err)
	}
	log.Printf("request_detail_timing path=%q stage=index_check elapsed=%s", r.URL.Path, time.Since(detailStage))
	detailStage = time.Now()
	idStr := strings.TrimPrefix(r.URL.Path, "/requests/")
	idStr = strings.TrimSuffix(idStr, "/")
	id, e := strconv.ParseInt(idStr, 10, 64)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	// Resolve the internal ID (or displayed request number), validate any
	// expected number, and load the main row in one database round-trip.
	expectedNumber := strings.TrimSpace(r.URL.Query().Get("expected_number"))
	lookupNumber := strconv.FormatInt(id, 10)
	var x struct {
		ID, Number                                                                                                                  int64
		Code, Name, Date, Time, Requester, Desc, Status, Operational, Work, DateStart, TimeStart, DateEnd, TimeEnd, Downtime, Notes string
	}
	rows, e := d.QueryContext(r.Context(), `
		SELECT TOP 1 id,shomare_darkhast,ISNULL(codedastgah,''),ISNULL(namdastgah,''),ISNULL(tarikhdarkhast,''),ISNULL(timedarkhast,''),ISNULL(darkhastkonande,''),ISNULL(sharhenaghs,''),ISNULL(status,''),ISNULL(device_operational_status,''),ISNULL(sharhekareanjamshode,''),ISNULL(tarikhstart,''),ISNULL(timestart,''),ISNULL(tarikhend,''),ISNULL(timeEnd,''),ISNULL(timetavaghofdastgah,''),ISNULL(tozihat,'')
		FROM data
		WHERE id=@p1
		   OR (NOT EXISTS (SELECT 1 FROM data WHERE id=@p1)
		       AND CAST(shomare_darkhast AS NVARCHAR(50))=@p2)
		ORDER BY CASE WHEN id=@p1 THEN 0 ELSE 1 END, id DESC;`,
		id, lookupNumber)
	if e != nil {
		log.Printf("request detail query failed: request_id=%d err=%v", id, e)
		http.NotFound(w, r)
		return
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			log.Printf("request detail main row read failed: url_id=%d err=%v", id, err)
		}
		http.NotFound(w, r)
		return
	}
	if e = rows.Scan(&x.ID, &x.Number, &x.Code, &x.Name, &x.Date, &x.Time, &x.Requester, &x.Desc, &x.Status, &x.Operational, &x.Work, &x.DateStart, &x.TimeStart, &x.DateEnd, &x.TimeEnd, &x.Downtime, &x.Notes); e != nil {
		log.Printf("request detail main row scan failed: url_id=%d err=%v", id, e)
		http.NotFound(w, r)
		return
	}
	id = x.ID
	// Preserve the report-link guard: if the URL matched an internal ID, do not
	// silently fall back to another request whose displayed number matches.
	if expectedNumber != "" && strconv.FormatInt(x.Number, 10) != expectedNumber {
		http.Error(w, "شماره درخواست با لینک گزارش مطابقت ندارد؛ گزارش را تازه‌سازی کنید.", http.StatusConflict)
		return
	}
	statusFa := map[string]string{"pending": "در انتظار بررسی", "in_progress": "در حال بررسی", "completed": "تکمیل شده"}
	sf := statusFa[x.Status]
	if sf == "" {
		sf = x.Status
	}
	_ = rows.Close()
	type Contractor struct{ Name, Date, Hours string }
	var cs []Contractor
	cr, contractorErr := d.QueryContext(r.Context(), "SELECT nam_mojri,tarikh,saat FROM mojry WHERE shomare_darkhast IN (@p1,@p2) ORDER BY id", x.ID, x.Number)
	if contractorErr != nil {
		log.Printf("request detail contractors query failed: request_id=%d number=%d err=%v", x.ID, x.Number, contractorErr)
	} else {
		for cr.Next() {
			var z Contractor
			if cr.Scan(&z.Name, &z.Date, &z.Hours) == nil {
				cs = append(cs, z)
			}
		}
		if err := cr.Err(); err != nil {
			log.Printf("request detail contractors read failed: request_id=%d err=%v", x.ID, err)
		}
		_ = cr.Close()
	}
	type Material struct{ Name, Qty, Unit string }
	var ms []Material
	mr, materialErr := d.QueryContext(r.Context(), "SELECT name,qty,vahed FROM mvademasrafi WHERE shomare_darkhast IN (@p1,@p2) ORDER BY id", x.ID, x.Number)
	if materialErr != nil {
		log.Printf("request detail materials query failed: request_id=%d number=%d err=%v", x.ID, x.Number, materialErr)
	} else {
		for mr.Next() {
			var z Material
			if mr.Scan(&z.Name, &z.Qty, &z.Unit) == nil {
				ms = append(ms, z)
			}
		}
		if err := mr.Err(); err != nil {
			log.Printf("request detail materials read failed: request_id=%d err=%v", x.ID, err)
		}
		_ = mr.Close()
	}
	log.Printf("request_detail_timing request_id=%d stage=main_contractors_materials elapsed=%s contractors=%d materials=%d", id, time.Since(detailStage), len(cs), len(ms))
	detailStage = time.Now()
	type Event struct{ Type, Description, Username, Time string }
	var evs []Event
	if err := rows.Err(); err != nil {
		log.Printf("request detail related data read failed: request_id=%d err=%v", id, err)
	}
	_ = rows.Close()
	er, eventErr := d.QueryContext(r.Context(), "SELECT event_type,description,ISNULL(username,''),CONVERT(nvarchar(40),event_time,126) FROM repair_request_events WHERE request_id=@p1 ORDER BY id DESC", id)
	if eventErr == nil {
		defer er.Close()
		for er.Next() {
			var z Event
			if er.Scan(&z.Type, &z.Description, &z.Username, &z.Time) == nil {
				switch strings.ToLower(strings.TrimSpace(z.Type)) {
				case "created", "create", "ثبت":
					z.Type = "ثبت"
				case "edited", "edit", "ویرایش":
					z.Type = "ویرایش"
				case "completed", "complete", "تکمیل":
					z.Type = "تکمیل"
				case "review", "in_progress", "بررسی":
					z.Type = "شروع بررسی"
				case "deleted", "delete", "حذف":
					z.Type = "حذف"
				}
				z.Time = formatRequestEventTime(z.Time)
				evs = append(evs, z)
			}
		}
	}
	log.Printf("request_detail_timing request_id=%d stage=event_history elapsed=%s", id, time.Since(detailStage))
	detailStage = time.Now()
	returnTo := strings.TrimSpace(r.URL.Query().Get("return_to"))
	if !strings.HasPrefix(returnTo, "/reports/management?") || strings.ContainsAny(returnTo, "\r\n") {
		returnTo = ""
	}
	web.Render(w, "request_detail.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Created": r.URL.Query().Get("created") == "1", "ReturnTo": returnTo, "Request": struct {
		ID, Number                                                                                                                            int64
		Code, Name, Date, Time, Requester, Desc, Status, StatusFa, Operational, Work, DateStart, TimeStart, DateEnd, TimeEnd, Downtime, Notes string
	}{x.ID, x.Number, x.Code, x.Name, x.Date, x.Time, x.Requester, x.Desc, x.Status, sf, x.Operational, x.Work, x.DateStart, x.TimeStart, x.DateEnd, x.TimeEnd, x.Downtime, x.Notes}, "Contractors": cs, "Materials": ms, "Events": evs})
	log.Printf("request_detail_timing request_id=%d stage=template_render elapsed=%s", id, time.Since(detailStage))

}
