package repair

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/game/internal/auth"
	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/jalali"
	"github.com/saiedrahimi252/game/internal/tenant"
	"github.com/saiedrahimi252/game/internal/web"
)
func legacySQLServerParams(q string) string {
	for i := 1; strings.Contains(q, "?"); i++ {
		q = strings.Replace(q, "?", fmt.Sprintf("@p%d", i), 1)
	}
	return q
}


type LegacyPageHandler struct {
	Config config.Config
	Tenants tenant.Repository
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
		p := strings.SplitN(v, ":", 2)
		h, _ := strconv.ParseFloat(strings.TrimSpace(p[0]), 64)
		m, _ := strconv.ParseFloat(strings.TrimSpace(p[1]), 64)
		return h + m/60
	}
	f, _ := strconv.ParseFloat(v, 64)
	return f
}

func (h LegacyPageHandler) DailyNew(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil { http.Error(w, "company database unavailable", 500); return }
	defer db.Close()
	if !legacyAllowed(s, "repair.daily_inspection") { http.Error(w, "forbidden", 403); return }

	checklist := []struct{ Key, Label string }{
		{"ravankari","روانکاری مناسب"}, {"seday_ghyrmoadi","صدای غیرعادی"}, {"nashti","نشتی"}, {"hefazha_imeni","حفاظ‌های ایمنی"},
		{"sim_keshi_bargh","سیم‌کشی و برق"}, {"tamizi_mohit","تمیزی محیط"}, {"feshar_hava_roghan","فشار هوا / روغن"},
		{"stop_ezterari","استاپ اضطراری"}, {"abzar_janebi","ابزار جانبی"}, {"damaye_dastgah","دمای دستگاه"},
	}
	if r.Method == http.MethodPost {
		cod := strings.TrimSpace(r.FormValue("codedastgah"))
		name := strings.TrimSpace(r.FormValue("namdastgah"))
		date := strings.TrimSpace(r.FormValue("tarikh"))
		visitor := strings.TrimSpace(r.FormValue("bazresh_konande"))
		if s.Role != "admin" { visitor = s.FullName; if visitor == "" { visitor = s.Username } }
		if cod == "" || name == "" || date == "" { http.Error(w, "اطلاعات دستگاه و تاریخ الزامی است", 400); return }
		args := []any{cod, name, date}
		for _, item := range checklist { args = append(args, legacyBool(r, "chk_"+item.Key)) }
		args = append(args, visitor, strings.TrimSpace(r.FormValue("tozihat")), time.Now().UTC().Format(time.RFC3339))
		_, err = db.ExecContext(r.Context(), "INSERT INTO bazdid_rozane(kod_dastgah,nam_dastgah,tarikh,ravankari,seday_ghyrmoadi,nashti,hefazha_imeni,sim_keshi_bargh,tamizi_mohit,feshar_hava_roghan,stop_ezterari,abzar_janebi,damaye_dastgah,bazresh_konande,tozihat,created_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,@p16)", args...)
		if err != nil { http.Error(w, "ثبت بازدید روزانه ناموفق بود", 500); return }
		http.Redirect(w, r, "/inspections/daily", http.StatusSeeOther)
		return
	}
	web.Render(w, "daily_inspection_new.html", map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken,
		"Today": jalali.TodayString(), "Checklist": checklist,
	})
}

func (h LegacyPageHandler) DailyList(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil { http.Error(w, "company database unavailable", 500); return }
	defer db.Close()
	if !legacyAllowed(s, "repair.daily_inspection") { http.Error(w, "forbidden", 403); return }
	where := []string{"1=1"}
	args := []any{}
	if v:=strings.TrimSpace(r.URL.Query().Get("device")); v!="" { where=append(where,"kod_dastgah LIKE ?"); args=append(args,"%"+v+"%") }
	if v:=strings.TrimSpace(r.URL.Query().Get("device_name")); v!="" { where=append(where,"nam_dastgah LIKE ?"); args=append(args,"%"+v+"%") }
	if v:=strings.TrimSpace(r.URL.Query().Get("from")); v!="" { where=append(where,"tarikh>=?"); args=append(args,v) }
	if v:=strings.TrimSpace(r.URL.Query().Get("to")); v!="" { where=append(where,"tarikh<=?"); args=append(args,v) }
	q := "SELECT TOP 500 id,kod_dastgah,nam_dastgah,tarikh,ravankari,seday_ghyrmoadi,nashti,hefazha_imeni,sim_keshi_bargh,tamizi_mohit,feshar_hava_roghan,stop_ezterari,abzar_janebi,damaye_dastgah,bazresh_konande,tozihat FROM bazdid_rozane WHERE "+strings.Join(where," AND ")+" ORDER BY id DESC"
	q = legacySQLServerParams(q)
	rows, err := db.QueryContext(r.Context(), q, args...)
	if err != nil { http.Error(w, "خطا در خواندن بازدیدها", 500); return }
	defer rows.Close()
	type Entry struct { ID int64; Cod,Name,Date,Visitor,Notes string; Problems []string }
	var entries []Entry
	labels := []struct{ Name string }{{"روانکاری"},{"صدای غیرعادی"},{"نشتی"},{"حفاظ ایمنی"},{"سیم‌کشی برق"},{"تمیزی محیط"},{"فشار هوا/روغن"},{"استاپ اضطراری"},{"ابزار جانبی"},{"دمای دستگاه"}}
	for rows.Next() {
		var e Entry
		var flags [10]int64
		if err:=rows.Scan(&e.ID,&e.Cod,&e.Name,&e.Date,&flags[0],&flags[1],&flags[2],&flags[3],&flags[4],&flags[5],&flags[6],&flags[7],&flags[8],&flags[9],&e.Visitor,&e.Notes); err!=nil { http.Error(w,"خطا در خواندن بازدیدها",500); return }
		for i,v:=range flags { if v==0 { e.Problems=append(e.Problems,labels[i].Name) } }
		entries=append(entries,e)
	}
	web.Render(w,"daily_inspection_list.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Entries":entries})
}

func (h LegacyPageHandler) PreventiveNew(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil { http.Error(w, "company database unavailable", 500); return }
	defer db.Close()
	if !legacyAllowed(s, "repair.preventive") { http.Error(w, "forbidden", 403); return }
	checklist := []struct{ Key, Label string }{
		{"bearing_motor","یاتاقان موتور"}, {"tasme_coupling","تسمه / کوپلینگ"}, {"filter_roghan","فیلتر روغن"}, {"filter_hava","فیلتر هوا"},
		{"larzesh_motor","لرزش موتور"}, {"damaye_motor","دمای موتور"}, {"ettesalat_bargh","اتصالات برق"}, {"roghan_gearbox","روغن گیربکس"},
		{"sistem_hydrolic","سیستم هیدرولیک"}, {"calibration_sensor","کالیبراسیون سنسورها"}, {"limit_switch_imeni","لیمیت‌سوئیچ و ایمنی"},
		{"zanjir_tasme_naghale","زنجیر / تسمه نقاله"}, {"tamizkari_gireskari","تمیزکاری و گریس‌کاری"}, {"panel_bargh_control","تابلو برق و کنترل"},
	}
	if r.Method == http.MethodPost {
		cod,name,date := strings.TrimSpace(r.FormValue("codedastgah")),strings.TrimSpace(r.FormValue("namdastgah")),strings.TrimSpace(r.FormValue("tarikh"))
		visitor:=strings.TrimSpace(r.FormValue("bazresh_konande")); if s.Role!="admin" { visitor=s.FullName; if visitor=="" {visitor=s.Username} }
		if cod==""||name==""||date=="" { http.Error(w,"اطلاعات دستگاه و تاریخ الزامی است",400); return }
		args:=[]any{cod,name,date,strings.TrimSpace(r.FormValue("noe_bazdid"))}
		for _,item:=range checklist { args=append(args,legacyBool(r,"chk_"+item.Key)) }
		args=append(args,strings.TrimSpace(r.FormValue("vaziat_kolli")),strings.TrimSpace(r.FormValue("tarikh_bazdid_badi")),visitor,strings.TrimSpace(r.FormValue("tozihat")),time.Now().UTC().Format(time.RFC3339))
		_,err=db.ExecContext(r.Context(),"INSERT INTO bazdid_pishgirane(kod_dastgah,nam_dastgah,tarikh,noe_bazdid,bearing_motor,tasme_coupling,filter_roghan,filter_hava,larzesh_motor,damaye_motor,ettesalat_bargh,roghan_gearbox,sistem_hydrolic,calibration_sensor,limit_switch_imeni,zanjir_tasme_naghale,tamizkari_gireskari,panel_bargh_control,vaziat_kolli,tarikh_bazdid_badi,bazresh_konande,tozihat,created_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,@p16,@p17,@p18,@p19,@p20,@p21,@p22,@p23)",args...)
		if err!=nil {http.Error(w,"ثبت بازدید پیشگیرانه ناموفق بود",500);return}
		http.Redirect(w,r,"/inspections/preventive",http.StatusSeeOther);return
	}
	web.Render(w,"preventive_inspection_new.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"CSRFToken":s.CSRFToken,"Today":jalali.TodayString(),"Checklist":checklist,"PrefillCod":r.URL.Query().Get("cod"),"PrefillName":r.URL.Query().Get("name"),"PrefillType":r.URL.Query().Get("type"),"PrefillVisitor":r.URL.Query().Get("visitor"),"StatusOptions":[]string{"سالم","نیاز به تعمیر","متوقف","مشروط"}})
}

func (h LegacyPageHandler) PreventiveList(w http.ResponseWriter, r *http.Request) {
	db,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};defer db.Close()
	if !legacyAllowed(s,"repair.preventive"){http.Error(w,"forbidden",403);return}
	where:=[]string{"1=1"};args:=[]any{}
	if v:=strings.TrimSpace(r.URL.Query().Get("device"));v!=""{where=append(where,"kod_dastgah LIKE ?");args=append(args,"%"+v+"%")}
	if v:=strings.TrimSpace(r.URL.Query().Get("device_name"));v!=""{where=append(where,"nam_dastgah LIKE ?");args=append(args,"%"+v+"%")}
	if v:=strings.TrimSpace(r.URL.Query().Get("from"));v!=""{where=append(where,"tarikh>=?");args=append(args,v)}
	if v:=strings.TrimSpace(r.URL.Query().Get("to"));v!=""{where=append(where,"tarikh<=?");args=append(args,v)}
	q:="SELECT TOP 500 id,kod_dastgah,nam_dastgah,tarikh,noe_bazdid,bearing_motor,tasme_coupling,filter_roghan,filter_hava,larzesh_motor,damaye_motor,ettesalat_bargh,roghan_gearbox,sistem_hydrolic,calibration_sensor,limit_switch_imeni,zanjir_tasme_naghale,tamizkari_gireskari,panel_bargh_control,vaziat_kolli,tarikh_bazdid_badi,bazresh_konande,tozihat FROM bazdid_pishgirane WHERE "+strings.Join(where," AND ")+" ORDER BY id DESC"
	q=legacySQLServerParams(q);rows,err:=db.QueryContext(r.Context(),q,args...);if err!=nil{http.Error(w,"خطا در خواندن بازدیدها",500);return};defer rows.Close()
	type Entry struct{ID int64;Cod,Name,Date,Type,Status,Next,Visitor,Notes string;Problems []string}
	labels:=[]string{"یاتاقان موتور","تسمه / کوپلینگ","فیلتر روغن","فیلتر هوا","لرزش موتور","دمای موتور","اتصالات برق","روغن گیربکس","سیستم هیدرولیک","کالیبراسیون سنسور","لیمیت‌سوئیچ و ایمنی","زنجیر / تسمه نقاله","تمیزکاری و گریس‌کاری","تابلو برق و کنترل"}
	var entries []Entry
	for rows.Next(){var e Entry;var f [14]int64;if err:=rows.Scan(&e.ID,&e.Cod,&e.Name,&e.Date,&e.Type,&f[0],&f[1],&f[2],&f[3],&f[4],&f[5],&f[6],&f[7],&f[8],&f[9],&f[10],&f[11],&f[12],&f[13],&e.Status,&e.Next,&e.Visitor,&e.Notes);err!=nil{http.Error(w,"خطا در خواندن بازدیدها",500);return};for i,v:=range f{if v==0{e.Problems=append(e.Problems,labels[i])}};entries=append(entries,e)}
	web.Render(w,"preventive_inspection_list.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Entries":entries})
}

func (h LegacyPageHandler) Contractors(w http.ResponseWriter,r *http.Request){
	db,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};defer db.Close()
	if !legacyAllowed(s,"repair.contractors"){http.Error(w,"forbidden",403);return}
	if r.Method==http.MethodPost{
		name:=strings.TrimSpace(r.FormValue("name"));if name==""{http.Error(w,"نام مجری الزامی است",400);return}
		var next int64;if err=db.QueryRowContext(r.Context(),"SELECT ISNULL(MAX(cod),0)+1 FROM mojryjadid").Scan(&next);err!=nil{http.Error(w,"خطا در تولید کد مجری",500);return}
		if _,err=db.ExecContext(r.Context(),"INSERT INTO mojryjadid(cod,name) VALUES(@p1,@p2)",next,name);err!=nil{http.Error(w,"ثبت مجری ناموفق بود",500);return}
		http.Redirect(w,r,"/contractors",http.StatusSeeOther);return
	}
	rows,err:=db.QueryContext(r.Context(),"SELECT cod,name FROM mojryjadid ORDER BY cod");if err!=nil{http.Error(w,"خطا در خواندن مجری‌ها",500);return};defer rows.Close()
	type C struct{Cod int64;Name string};var cs []C;var next int64
	for rows.Next(){var c C;if rows.Scan(&c.Cod,&c.Name)==nil{cs=append(cs,c)}}
	_ = db.QueryRowContext(r.Context(),"SELECT ISNULL(MAX(cod),0)+1 FROM mojryjadid").Scan(&next)
	web.Render(w,"contractors.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"CSRFToken":s.CSRFToken,"Contractors":cs,"NextCod":next})
}

func (h LegacyPageHandler) Goods(w http.ResponseWriter,r *http.Request){
	db,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};defer db.Close()
	if !legacyAllowed(s,"repair.materials"){http.Error(w,"forbidden",403);return}
	editCode:=strings.TrimSpace(r.URL.Query().Get("edit"))
	if strings.HasSuffix(r.URL.Path, "/delete") && r.Method == http.MethodPost {
		cod := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/goods/"), "/delete"))
		if cod != "" {
			if _, err := db.ExecContext(r.Context(), "DELETE FROM kalajadid WHERE cod=@p1", cod); err != nil { http.Error(w, "حذف کالا ناموفق بود", 500); return }
		}
		http.Redirect(w, r, "/goods", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodPost {
		cod,name,unit:=strings.TrimSpace(r.FormValue("cod")),strings.TrimSpace(r.FormValue("name")),strings.TrimSpace(r.FormValue("vahed"))
		orig:=strings.TrimSpace(r.FormValue("original_cod"));if cod==""||name==""{http.Error(w,"کد و نام کالا الزامی است",400);return}
		if orig!=""{
			if _,err=db.ExecContext(r.Context(),"UPDATE kalajadid SET cod=@p1,name=@p2,vahed=@p3 WHERE cod=@p4",cod,name,unit,orig);err!=nil{http.Error(w,"ویرایش کالا ناموفق بود",500);return}
		}else{
			var n int;if err=db.QueryRowContext(r.Context(),"SELECT COUNT(1) FROM kalajadid WHERE cod=@p1",cod).Scan(&n);err!=nil{http.Error(w,"خطا در بررسی کالا",500);return};if n>0{http.Error(w,"کد کالا تکراری است",409);return}
			if _,err=db.ExecContext(r.Context(),"INSERT INTO kalajadid(cod,name,vahed) VALUES(@p1,@p2,@p3)",cod,name,unit);err!=nil{http.Error(w,"ثبت کالا ناموفق بود",500);return}
		}
		http.Redirect(w,r,"/goods",http.StatusSeeOther);return
	}
	rows,err:=db.QueryContext(r.Context(),"SELECT cod,name,vahed FROM kalajadid ORDER BY cod");if err!=nil{http.Error(w,"خطا در خواندن کالاها",500);return};defer rows.Close()
	type G struct{Cod,Name,Unit string};var gs []G
	for rows.Next(){var g G;if rows.Scan(&g.Cod,&g.Name,&g.Unit)==nil{gs=append(gs,g)}}
	var edit *G;if editCode!=""{for i:=range gs{if gs[i].Cod==editCode{edit=&gs[i];break}}}
	web.Render(w,"goods.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"CSRFToken":s.CSRFToken,"Goods":gs,"Edit":edit})
}

func (h LegacyPageHandler) ReportsHours(w http.ResponseWriter,r *http.Request){
	db,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};defer db.Close()
	if !legacyAllowed(s,"repair.reports"){http.Error(w,"forbidden",403);return}
	where:=[]string{"1=1"};args:=[]any{}
	if v:=strings.TrimSpace(r.URL.Query().Get("device"));v!=""{where=append(where,"codedastgah LIKE ?");args=append(args,"%"+v+"%")}
	if v:=strings.TrimSpace(r.URL.Query().Get("device_name"));v!=""{where=append(where,"namdastgah LIKE ?");args=append(args,"%"+v+"%")}
	if v:=strings.TrimSpace(r.URL.Query().Get("from"));v!=""{where=append(where,"tarikhdarkhast>=?");args=append(args,v)}
	if v:=strings.TrimSpace(r.URL.Query().Get("to"));v!=""{where=append(where,"tarikhdarkhast<=?");args=append(args,v)}
	q:="SELECT TOP 500 id,tarikhdarkhast,codedastgah,namdastgah FROM data WHERE "+strings.Join(where," AND ")+" ORDER BY id DESC"
	q=legacySQLServerParams(q);rows,err:=db.QueryContext(r.Context(),q,args...);if err!=nil{http.Error(w,"خطا در گزارش نفرساعت",500);return};defer rows.Close()
	type Row struct{ID int64;Date,Cod,Name string;Hours float64};var list []Row;total:=0.0
	for rows.Next(){var x Row;if rows.Scan(&x.ID,&x.Date,&x.Cod,&x.Name)!=nil{continue};var h float64;_ = db.QueryRowContext(r.Context(),"SELECT ISNULL(SUM(CASE WHEN saat IS NULL OR saat='' THEN 0 ELSE 0 END),0) FROM mojry WHERE shomare_darkhast=@p1",x.ID).Scan(&h);mr,er:=db.QueryContext(r.Context(),"SELECT saat FROM mojry WHERE shomare_darkhast=@p1",x.ID);if er==nil{for mr.Next(){var v sql.NullString;_ = mr.Scan(&v);h += parseLegacyHours(v.String)};mr.Close()};x.Hours=h;total+=h;list=append(list,x)}
	web.Render(w,"report_hours.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Rows":list,"Total":total})
}

func (h LegacyPageHandler) ReportsMTBF(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil { http.Error(w, "company database unavailable", 500); return }
	defer db.Close()
	if !legacyAllowed(s, "repair.reports") { http.Error(w, "forbidden", 403); return }

	from, to := strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to"))
	where := []string{"1=1"}
	args := []any{}
	if from != "" { where = append(where, "tarikhend>=?"); args = append(args, from) }
	if to != "" { where = append(where, "tarikhend<=?"); args = append(args, to) }

	q := "SELECT TOP 1000 codedastgah,namdastgah,tekrary,timetavaghofdastgah FROM data WHERE " + strings.Join(where, " AND ") + " ORDER BY id DESC"
	q = legacySQLServerParams(q)
	rows, err := db.QueryContext(r.Context(), q, args...)
	if err != nil { http.Error(w, "خطا در گزارش MTBF/MTTR", 500); return }
	defer rows.Close()

	type Row struct { Cod, Name string; Count, Repeated int64; Downtime, MTTR, MTBF float64 }
	byDevice := map[string]*Row{}
	order := []string{}
	for rows.Next() {
		var cod, name, downtime sql.NullString
		var repeated int64
		if err := rows.Scan(&cod, &name, &repeated, &downtime); err != nil { continue }
		key := cod.String
		x := byDevice[key]
		if x == nil {
			x = &Row{Cod: key, Name: name.String}
			byDevice[key] = x
			order = append(order, key)
		}
		x.Count++
		if repeated != 0 { x.Repeated++ }
		x.Downtime += parseLegacyHours(downtime.String)
	}

	available := parseLegacyHours(r.URL.Query().Get("available"))
	if available <= 0 { available = 8 }
	list := make([]Row, 0, len(order))
	for _, key := range order {
		x := byDevice[key]
		if x.Count > 0 {
			x.MTTR = x.Downtime / float64(x.Count)
			x.MTBF = available * 30 / float64(x.Count)
		}
		list = append(list, *x)
	}
	web.Render(w, "report_mtbf.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Rows": list, "Available": available})
}

func (h LegacyPageHandler) Pending(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil { http.Error(w, "company database unavailable", 500); return }
	defer db.Close()
	if !legacyAllowed(s, "repair.request_review") { http.Error(w, "forbidden", 403); return }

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
	if err != nil { http.Error(w, "request list query failed", 500); return }
	defer rs.Close()
	rowsData := []map[string]any{}
	for rs.Next() {
		var id, num int64
		var cod, name, user, desc, status, requestDate, requestTime, deviceStatus sql.NullString
		if err := rs.Scan(&id, &num, &cod, &name, &user, &desc, &status, &requestDate, &requestTime, &deviceStatus); err != nil { http.Error(w, "request list query failed", 500); return }
		rowsData = append(rowsData, map[string]any{"ID": id, "Number": num, "Cod": cod.String, "Name": name.String, "Requester": user.String, "Description": desc.String, "Status": status.String, "RequestDate": requestDate.String, "RequestTime": requestTime.String, "DeviceStatus": deviceStatus.String})
	}
	if err := rs.Err(); err != nil { http.Error(w, "request list query failed", 500); return }
	web.Render(w, "requests_pending.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Rows": rowsData, "Query": qtxt, "Searched": qtxt != ""})
}
