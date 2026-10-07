// Source synchronized from GitHub main.
package repair

import (
	"database/sql"
	"fmt"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/saiedrahimi252/game/internal/auth"
	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/jalali"
	"github.com/saiedrahimi252/game/internal/tenant"
	"github.com/saiedrahimi252/game/internal/web"
)

type RequestHandler struct{ Config config.Config; Tenants tenant.Repository; Sessions *auth.SessionManager }

var workTypes = []struct{ Key, Label string }{{"etefaghi","تعمیرات اتفاقی"},{"pishgirane","پیشگیرانه"},{"asasy","تعمیرات اساسی"},{"tekrary","خرابی تکراری"},{"sayer","سایر"}}
var operationalStatuses = []struct{ Key, Label string }{{"stopped","دستگاه متوقف شده"},{"will_stop","دستگاه متوقف خواهد شد"},{"running","دستگاه در حال کار است"}}

func (h RequestHandler) db(r *http.Request)(*sql.DB,*auth.Session,error){s,e:=h.Sessions.Get(r);if e!=nil||s.CompanyDB==""{return nil,nil,fmt.Errorf("company database unavailable")};d,e:=h.Tenants.ConfiguredCompanyDB(r.Context(),s.CompanyDB);return d,&s,e}
func allowed(s *auth.Session, ps ...string) bool { if s.Role=="admin"{return true}; for _,p:=range ps{for _,x:=range s.Permissions{if x==p{return true}}};return false }
func nextRequestIDTx(tx *sql.Tx) (int64,error){var n sql.NullInt64; if e:=tx.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data WITH (UPDLOCK,HOLDLOCK)").Scan(&n);e!=nil{return 0,e};return n.Int64+1,nil}
func validStatus(v string) bool {for _,x:=range operationalStatuses{if x.Key==v{return true}};return false}
func norm(s string) string {r:=strings.NewReplacer("ي","ی","ى","ی","ك","ک","ة","ه","ۀ","ه","ؤ","و","إ","ا","أ","ا","‌"," ");return strings.ToLower(strings.TrimSpace(r.Replace(s)))}
func tokenSet(s string) map[string]bool {
	out:=map[string]bool{}
	var b strings.Builder
	flush:=func(){if b.Len()>0{out[b.String()]=true;b.Reset()}}
	for _,r:=range s {
		if unicode.IsLetter(r)||unicode.IsDigit(r)||r=='_' {b.WriteRune(r)} else {flush()}
	}
	flush()
	return out
}
func editSimilarity(a, b string) float64 {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 && len(br) == 0 { return 1 }
	if len(ar) == 0 || len(br) == 0 { return 0 }
	prev := make([]int, len(br)+1)
	for j := range prev { prev[j] = j }
	for i, ra := range ar {
		cur := make([]int, len(br)+1); cur[0] = i+1
		for j, rb := range br {
			cost := 0; if ra != rb { cost = 1 }
			cur[j+1] = min3(cur[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = cur
	}
	dist := prev[len(br)]
	return float64(len(ar)+len(br)-dist) / float64(len(ar)+len(br))
}
func min3(a,b,c int) int { if a < b { if a < c { return a }; return c }; if b < c { return b }; return c }
func similarity(a,b string) float64 {
	a=norm(a); b=norm(b)
	if a=="" || b=="" { return 0 }
	if a==b { return 1 }
	ratio := editSimilarity(a,b)
	ta:=map[string]bool{}; tb:=map[string]bool{}
	for x:=range tokenSet(a){ta[x]=true}
	for x:=range tokenSet(b){tb[x]=true}
	overlap:=0
	for x:=range ta{if tb[x]{overlap++}}
	den:=len(ta); if len(tb)<den {den=len(tb)}
	ov:=0.0; if den>0 {ov=float64(overlap)/float64(den)}
	if ov > ratio { return ov }
	return ratio
}
func duplicateRecent(d *sql.DB, cod, desc, date string) bool { date= strings.TrimSpace(date); t,ok:=jalali.ParseJalaliDate(date);if !ok{return false}; from:=t.AddDate(0,0,-90); fy,fm,fd:=jalali.GregorianToJalali(from.Year(),int(from.Month()),from.Day()); fromS:=jalali.Format(fy,fm,fd); rows,e:=d.Query("SELECT sharhenaghs FROM data WHERE codedastgah=? AND tarikhdarkhast>=? AND tarikhdarkhast<=?",cod,fromS,date);if e!=nil{return false};defer rows.Close();if len(norm(desc))<5{return false};for rows.Next(){var other sql.NullString;if rows.Scan(&other)!=nil{continue};if len(norm(other.String))>=5&&similarity(desc,other.String)>=0.72{return true}};return false}
func enforcedDateTime(s *auth.Session,date,tm string)(string,string){if s.Role=="admin"{return strings.TrimSpace(date),strings.TrimSpace(tm)};return jalali.TodayString(),jalali.NowTimeString()}

func recordRequestEvent(tx *sql.Tx, requestID int64, s *auth.Session, eventType, description string) error {
	_,err:=tx.Exec("INSERT INTO repair_request_events(request_id,event_type,description,user_id,username,event_time) VALUES(?,?,?,?,?,SYSUTCDATETIME())",requestID,eventType,description,s.UserID,s.Username)
	return err
}
func auditRequest(tx *sql.Tx, requestID int64, s *auth.Session, action string) error {
	_,err:=tx.Exec("INSERT INTO audit_log(user_id,username,action,event_time,ip_address,user_agent) VALUES(?,?,?,CONVERT(nvarchar(30),SYSUTCDATETIME(),126),'','')",s.UserID,s.Username,action)
	return err
}
func notifyReviewers(tx *sql.Tx, requestID int64, number int64, cod, kind string) {
	rows,e:=tx.Query("SELECT id FROM users WHERE is_active=1 AND (role='admin' OR id IN (SELECT user_id FROM user_permissions WHERE permission_key='repair.request_review'))")
	if e!=nil{return};defer rows.Close()
	msg:=fmt.Sprintf("درخواست شماره %d برای دستگاه %s %s شد.",number,cod,kind)
	for rows.Next(){var uid int64;if rows.Scan(&uid)==nil{_,_=tx.Exec("INSERT INTO app_notifications(recipient_user_id,notification_type,title,message,url,is_read,created_at) VALUES(?,?,?,?,?,0,SYSUTCDATETIME())",uid,"request_"+kind,"وضعیت درخواست",msg,fmt.Sprintf("/requests/%d",requestID))}}
}

func(h RequestHandler)New(w http.ResponseWriter,r *http.Request){
	d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create"){http.Error(w,"forbidden",403);return}
	if r.Method=="POST"{
		if e=r.ParseForm();e!=nil{http.Error(w,"invalid form",400);return}
		cod,name,desc:=strings.TrimSpace(r.FormValue("codedastgah")),strings.TrimSpace(r.FormValue("namdastgah")),strings.TrimSpace(r.FormValue("sharhenaghs"))
		hasType:=false; flags:=make([]int,0,5);for _,x:=range workTypes{v:=r.FormValue("wt_"+x.Key)!="";if x.Key!="tekrary"&&v{hasType=true};flags=append(flags,0)};if !hasType&&r.FormValue("wt_tekrary")==""{http.Error(w,"یکی از انواع کار درخواستی را انتخاب کنید.",400);return}
		if cod==""||name==""||desc==""{http.Error(w,"کد، نام دستگاه و شرح خرابی الزامی است.",400);return}
		var dn string;if e=d.QueryRowContext(r.Context(),"SELECT name FROM dastgahjadid WHERE cod=?",cod).Scan(&dn);e!=nil||strings.TrimSpace(dn)!=name{http.Error(w,"کد یا نام دستگاه معتبر نیست.",400);return}
		status:=strings.TrimSpace(r.FormValue("device_operational_status"));if !validStatus(status){http.Error(w,"وضعیت فعلی دستگاه نامعتبر است.",400);return}
		cods,names,dates,hours:=r.Form["contractor_cod[]"],r.Form["contractor_name[]"],r.Form["contractor_date[]"],r.Form["contractor_hours[]"];if len(cods)!=len(names)||len(cods)!=len(dates)||len(cods)!=len(hours){http.Error(w,"ساختار اطلاعات مجری‌ها نامعتبر است.",400);return};for i:=range cods{if strings.TrimSpace(cods[i])==""&&strings.TrimSpace(names[i])==""{continue};if strings.TrimSpace(cods[i])==""||strings.TrimSpace(names[i])==""||strings.TrimSpace(dates[i])==""||strings.TrimSpace(hours[i])==""{http.Error(w,"اطلاعات مجری ناقص است.",400);return}}
		mc,mn,mq,mv:=r.Form["material_cod[]"],r.Form["material_name[]"],r.Form["material_qty[]"],r.Form["material_vahed[]"];if len(mc)!=len(mn)||len(mc)!=len(mq)||len(mc)!=len(mv){http.Error(w,"ساختار اطلاعات مواد نامعتبر است.",400);return};for i:=range mc{if strings.TrimSpace(mc[i])==""&&strings.TrimSpace(mn[i])==""{continue};if strings.TrimSpace(mc[i])==""||strings.TrimSpace(mn[i])==""||strings.TrimSpace(mq[i])==""{http.Error(w,"اطلاعات ماده مصرفی ناقص است.",400);return};if _,e:=strconv.ParseFloat(strings.TrimSpace(mq[i]),64);e!=nil{http.Error(w,"تعداد ماده مصرفی نامعتبر است.",400);return}}
		date,tm:=enforcedDateTime(s,r.FormValue("tarikhdarkhast"),r.FormValue("timedarkhast"))
		dup:=duplicateRecent(d,cod,desc,date)
		tx,e:=d.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return};defer tx.Rollback()
		n,e:=nextRequestIDTx(tx);if e!=nil{http.Error(w,"تولید شماره درخواست انجام نشد.",500);return}
		for i,x:=range workTypes{flags[i]=0;if r.FormValue("wt_"+x.Key)!=""{flags[i]=1};if x.Key=="tekrary"&&dup{flags[i]=1}}
		requester:=strings.TrimSpace(r.FormValue("darkhastkonande"));if s.Role!="admin"{requester=s.FullName;if requester==""{requester=s.Username}}
		var id int64
		e=tx.QueryRowContext(r.Context(),`INSERT INTO data(shomare_darkhast,etefaghi,pishgirane,asasy,tekrary,sayer,namdastgah,codedastgah,sharhenaghs,device_operational_status,darkhastkonande,tarikhdarkhast,timedarkhast,status,is_completed) OUTPUT INSERTED.id VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,'pending',0)`,n,flags[0],flags[1],flags[2],flags[3],flags[4],name,cod,desc,status,requester,date,tm).Scan(&id)
		if e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return}
		for i:=range cods{if strings.TrimSpace(cods[i])==""{continue};if _,e=tx.ExecContext(r.Context(),"INSERT INTO mojry(kod_mojri,nam_mojri,shomare_darkhast,tarikh,saat,kod_dastgah) VALUES(?,?,?,?,?,?)",strings.TrimSpace(cods[i]),strings.TrimSpace(names[i]),id,strings.TrimSpace(dates[i]),strings.TrimSpace(hours[i]),cod);e!=nil{http.Error(w,"ثبت مجری انجام نشد.",500);return}}
		for i:=range mc{if strings.TrimSpace(mc[i])==""{continue};if _,e=tx.ExecContext(r.Context(),"INSERT INTO mvademasrafi(code,name,qty,vahed,shomare_darkhast,kod_dastgah,tarikh) VALUES(?,?,?,?,?,?,?)",strings.TrimSpace(mc[i]),strings.TrimSpace(mn[i]),strings.TrimSpace(mq[i]),strings.TrimSpace(mv[i]),id,cod,date);e!=nil{http.Error(w,"ثبت ماده مصرفی انجام نشد.",500);return}}
		if e=recordRequestEvent(tx,id,s,"created",fmt.Sprintf("درخواست شماره %d ثبت شد.",n));e!=nil{http.Error(w,"ثبت رویداد درخواست انجام نشد.",500);return}
		if e=auditRequest(tx,id,s,fmt.Sprintf("ثبت درخواست شماره %d",n));e!=nil{http.Error(w,"ثبت audit درخواست انجام نشد.",500);return}
		notifyReviewers(tx,id,n,cod,"ثبت");
		if e=tx.Commit();e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return}
		http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return
	}
	rows,e:=d.QueryContext(r.Context(),"SELECT cod,name FROM dastgahjadid ORDER BY name");if e!=nil{http.Error(w,"device query failed",500);return};defer rows.Close();type D struct{Cod,Name string};ds:=[]D{};for rows.Next(){var x D;if rows.Scan(&x.Cod,&x.Name)==nil{ds=append(ds,x)}}
	web.Render(w,"request_form.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"NextID":nextRequestIDDirect(d),"Today":jalali.TodayString(),"Now":jalali.NowTimeString(),"CSRFToken":s.CSRFToken,"Devices":ds,"WorkTypes":workTypes,"Statuses":operationalStatuses})
}
func nextRequestIDDirect(d *sql.DB)int64{var n sql.NullInt64;if d.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data").Scan(&n)!=nil{return 1};return n.Int64+1}

func(h RequestHandler)DeviceSearch(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create","repair.request_search"){http.Error(w,"forbidden",403);return};q:=norm(r.URL.Query().Get("q"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 20 cod,name FROM dastgahjadid ORDER BY name");if e!=nil{http.Error(w,"search failed",500);return};defer rows.Close();type D struct{Cod,Name string};out:=[]D{};for rows.Next(){var x D;if rows.Scan(&x.Cod,&x.Name)!=nil{continue};if q==""||strings.Contains(norm(x.Cod),q)||strings.Contains(norm(x.Name),q){out=append(out,x)}};w.Header().Set("Content-Type","application/json; charset=utf-8"); _=json.NewEncoder(w).Encode(out)}
func(h RequestHandler)DeviceHistory(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create"){http.Error(w,"forbidden",403);return};cod:=strings.TrimSpace(r.URL.Query().Get("cod"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 20 codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,sharhekareanjamshode FROM data WHERE codedastgah=? ORDER BY id DESC",cod);if e!=nil{http.Error(w,"history failed",500);return};defer rows.Close();out:=[]map[string]any{};for rows.Next(){var c,n,dt,ds,work sql.NullString;if rows.Scan(&c,&n,&dt,&ds,&work)==nil{out=append(out,map[string]any{"codedastgah":c.String,"namdastgah":n.String,"tarikhdarkhast":dt.String,"sharhenaghs":ds.String,"sharhekareanjamshode":work.String})}};w.Header().Set("Content-Type","application/json; charset=utf-8"); _=json.NewEncoder(w).Encode(out)}

func(h RequestHandler)Search(w http.ResponseWriter,r *http.Request){
 d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_search"){http.Error(w,"forbidden",403);return}
 a:=r.URL.Query();q:=strings.TrimSpace(a.Get("q"));status:=strings.TrimSpace(a.Get("status"));from:=strings.TrimSpace(a.Get("from"));to:=strings.TrimSpace(a.Get("to"));device:=strings.TrimSpace(a.Get("device"));requester:=strings.TrimSpace(a.Get("requester"))
 sqlq:="SELECT TOP 100 id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,status FROM data WHERE 1=1";p:=[]any{}
 if q!=""{sqlq+=" AND (CAST(shomare_darkhast AS NVARCHAR(50)) LIKE ? OR codedastgah LIKE ? OR namdastgah LIKE ? OR sharhenaghs LIKE ?)";v:="%"+q+"%";p=append(p,v,v,v,v)}
 if from!=""{sqlq+=" AND tarikhdarkhast >= ?";p=append(p,from)};if to!=""{sqlq+=" AND tarikhdarkhast <= ?";p=append(p,to)};if device!=""{sqlq+=" AND codedastgah LIKE ?";p=append(p,"%"+device+"%")};if requester!=""{sqlq+=" AND darkhastkonande LIKE ?";p=append(p,"%"+requester+"%")};if status=="pending"||status=="in_progress"||status=="completed"{sqlq+=" AND status=?";p=append(p,status)}
 sqlq+=" ORDER BY id DESC";rows,e:=d.QueryContext(r.Context(),sqlq,p...);if e!=nil{http.Error(w,"search failed",500);return};defer rows.Close()
 type R struct{ID,Number int64;Code,Name,Date,Desc,Status string};rs:=[]R{};for rows.Next(){var x R;if rows.Scan(&x.ID,&x.Number,&x.Code,&x.Name,&x.Date,&x.Desc,&x.Status)==nil{rs=append(rs,x)}}
 web.Render(w,"request_search.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Rows":rs,"Query":q,"Status":status,"From":from,"To":to,"Device":device,"Requester":requester})
}

func(h RequestHandler)Delete(w http.ResponseWriter,r *http.Request){
	d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close()
	if s.Role!="admin"{http.Error(w,"forbidden",403);return}
	idStr:=strings.TrimPrefix(r.URL.Path,"/requests/");idStr=strings.TrimSuffix(idStr,"/delete");id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.Error(w,"invalid request id",400);return}
	tx,e:=d.BeginTx(r.Context(),nil);if e!=nil{http.Error(w,"delete failed",500);return};defer tx.Rollback()
	var number sql.NullInt64;var code sql.NullString
	if e=tx.QueryRowContext(r.Context(),"SELECT shomare_darkhast,codedastgah FROM data WHERE id=?",id).Scan(&number,&code);e!=nil{if e==sql.ErrNoRows{http.Error(w,"request not found",404);return};http.Error(w,"delete failed",500);return}
	desc:=fmt.Sprintf("درخواست شماره %d حذف شد.",number.Int64)
	if e=recordRequestEvent(tx,id,s,"deleted",desc);e!=nil{http.Error(w,"delete event failed",500);return}
	if e=auditRequest(tx,id,s,fmt.Sprintf("حذف درخواست شماره %d",number.Int64));e!=nil{http.Error(w,"delete audit failed",500);return}
	if _,e=tx.ExecContext(r.Context(),"DELETE FROM mojry WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"delete failed",500);return}
	if _,e=tx.ExecContext(r.Context(),"DELETE FROM mvademasrafi WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"delete failed",500);return}
	if _,e=tx.ExecContext(r.Context(),"DELETE FROM data WHERE id=?",id);e!=nil{http.Error(w,"delete failed",500);return}
	if e=tx.Commit();e!=nil{http.Error(w,"delete failed",500);return}
	http.Redirect(w,r,auth.SafeNextURL(r.FormValue("next"),"/requests"),http.StatusSeeOther)
}

func(h RequestHandler)Edit(w http.ResponseWriter,r *http.Request){
 d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close()
 if !allowed(s,"repair.request_review","repair.request_search"){http.Error(w,"forbidden",403);return}
 path:=strings.TrimPrefix(r.URL.Path,"/requests/")
  isCompletePath:=strings.HasSuffix(path,"/complete")
  path=strings.TrimSuffix(path,"/edit")
  path=strings.TrimSuffix(path,"/complete")
  idStr:=strings.TrimSuffix(path,"/")
  id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.NotFound(w,r);return}
 if r.Method=="POST"{
  if e=r.ParseForm();e!=nil{http.Error(w,"invalid form",400);return}
  cod,name,desc:=strings.TrimSpace(r.FormValue("codedastgah")),strings.TrimSpace(r.FormValue("namdastgah")),strings.TrimSpace(r.FormValue("sharhenaghs"))
  if cod==""||name==""||desc==""{http.Error(w,"کد، نام دستگاه و شرح خرابی الزامی است.",400);return}
  var dn string;if e=d.QueryRowContext(r.Context(),"SELECT name FROM dastgahjadid WHERE cod=?",cod).Scan(&dn);e!=nil||strings.TrimSpace(dn)!=name{http.Error(w,"کد یا نام دستگاه معتبر نیست.",400);return}
  status:=strings.TrimSpace(r.FormValue("device_operational_status"));if !validStatus(status){http.Error(w,"وضعیت فعلی دستگاه نامعتبر است.",400);return}
  action:=r.FormValue("action")
  if action!="complete" && action!="save_progress" { action="complete" }
  if isCompletePath { action="complete" }
  var currentStatus string
  if e=d.QueryRowContext(r.Context(),"SELECT status FROM data WHERE id=?",id).Scan(&currentStatus);e!=nil{http.NotFound(w,r);return}
  if action=="save_progress" && currentStatus!="in_progress" { http.Error(w,"ذخیره ادامه تعمیر فقط برای درخواست‌های در حال بررسی قابل استفاده است.",400);return }
  cods,names,dates,hours:=r.Form["contractor_cod[]"],r.Form["contractor_name[]"],r.Form["contractor_date[]"],r.Form["contractor_hours[]"]
  if len(cods)!=len(names)||len(cods)!=len(dates)||len(cods)!=len(hours){http.Error(w,"ساختار اطلاعات مجری‌ها نامعتبر است.",400);return}
  for i:=range cods {
    cod:=strings.TrimSpace(cods[i]); name:=strings.TrimSpace(names[i]); datev:=strings.TrimSpace(dates[i]); hr:=strings.TrimSpace(hours[i])
    if cod==""&&name=="" {continue}
    if cod==""||name==""||datev==""||hr=="" {http.Error(w,"اطلاعات مجری ناقص است.",400);return}
    var expected string
    if e=d.QueryRowContext(r.Context(),"SELECT name FROM mojryjadid WHERE cod=?",cod).Scan(&expected);e!=nil||strings.TrimSpace(expected)!=name {http.Error(w,"کد یا نام مجری معتبر نیست؛ اطلاعات درخواست ثبت نشد.",400);return}
  }
  mc,mn,mq,mv:=r.Form["material_cod[]"],r.Form["material_name[]"],r.Form["material_qty[]"],r.Form["material_vahed[]"]
  if len(mc)!=len(mn)||len(mc)!=len(mq)||len(mc)!=len(mv){http.Error(w,"ساختار اطلاعات مواد نامعتبر است.",400);return}
  for i:=range mc {
    cod:=strings.TrimSpace(mc[i]); name:=strings.TrimSpace(mn[i]); qty:=strings.TrimSpace(mq[i])
    if cod==""&&name=="" {continue}
    if cod==""||name==""||qty=="" {http.Error(w,"اطلاعات ماده مصرفی ناقص است.",400);return}
    if _,e=strconv.ParseFloat(qty,64);e!=nil{http.Error(w,"تعداد ماده مصرفی نامعتبر است.",400);return}
    var expected string
    if e=d.QueryRowContext(r.Context(),"SELECT name FROM kalajadid WHERE cod=?",cod).Scan(&expected);e!=nil||strings.TrimSpace(expected)!=name {http.Error(w,"کد یا نام کالا معتبر نیست؛ اطلاعات درخواست ثبت نشد.",400);return}
  }
  tx,e:=d.BeginTx(r.Context(),nil);if e!=nil{http.Error(w,"ویرایش انجام نشد.",500);return};defer tx.Rollback()
  var number int64;if e=tx.QueryRowContext(r.Context(),"SELECT shomare_darkhast FROM data WHERE id=?",id).Scan(&number);e!=nil{http.NotFound(w,r);return}
  workFlag:=func(k string) int { if r.FormValue("wt_"+k)!="" { return 1 }; return 0 }
  depFlag:=func(k string) int { if r.FormValue("dep_"+k)!="" { return 1 }; return 0 }
  _,e=tx.ExecContext(r.Context(),`UPDATE data SET etefaghi=?,pishgirane=?,asasy=?,tekrary=?,sayer=?,barghi=?,mekanik=?,abzarsazi=?,taminghate=?,kontrol=?,tasisat=?,tolid=?,sayertakhir=?,namdastgah=?,codedastgah=?,sharhenaghs=?,device_operational_status=?,sharhekareanjamshode=?,tarikhstart=?,timestart=?,tarikhend=?,timeEnd=?,timetavaghofdastgah=?,tozihat=?,status=?,is_completed=? WHERE id=?`,workFlag("etefaghi"),workFlag("pishgirane"),workFlag("asasy"),workFlag("tekrary"),workFlag("sayer"),depFlag("barghi"),depFlag("mekanik"),depFlag("abzarsazi"),depFlag("taminghate"),depFlag("kontrol"),depFlag("tasisat"),depFlag("tolid"),depFlag("sayertakhir"),name,cod,desc,status,r.FormValue("sharhekareanjamshode"),r.FormValue("tarikhstart"),r.FormValue("timestart"),r.FormValue("tarikhend"),r.FormValue("timeEnd"),r.FormValue("timetavaghofdastgah"),r.FormValue("tozihat"),func()string{if action=="save_progress"{return "in_progress"};return "completed"}(),func()int{if action=="save_progress"{return 0};return 1}(),id)
  if e!=nil{http.Error(w,"ذخیره درخواست انجام نشد.",500);return}
  if _,e=tx.ExecContext(r.Context(),"DELETE FROM mojry WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"حذف مجری‌های قبلی انجام نشد.",500);return}
  if _,e=tx.ExecContext(r.Context(),"DELETE FROM mvademasrafi WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"حذف مواد قبلی انجام نشد.",500);return}
  cods,names,dates,hours=r.Form["contractor_cod[]"],r.Form["contractor_name[]"],r.Form["contractor_date[]"],r.Form["contractor_hours[]"]
  for i:=0;i<len(cods);i++{if strings.TrimSpace(cods[i])==""{continue};nm:="";if i<len(names){nm=strings.TrimSpace(names[i])};dt:="";if i<len(dates){dt=strings.TrimSpace(dates[i])};hr:="";if i<len(hours){hr=strings.TrimSpace(hours[i])};if _,e=tx.ExecContext(r.Context(),"INSERT INTO mojry(kod_mojri,nam_mojri,shomare_darkhast,tarikh,saat,kod_dastgah) VALUES(?,?,?,?,?,?)",strings.TrimSpace(cods[i]),nm,id,dt,hr,cod);e!=nil{http.Error(w,"ثبت مجری انجام نشد.",500);return}}
  mc,mn,mq,mv=r.Form["material_cod[]"],r.Form["material_name[]"],r.Form["material_qty[]"],r.Form["material_vahed[]"]
  for i:=0;i<len(mc);i++{if strings.TrimSpace(mc[i])==""{continue};nm,q,v:="", "", "";if i<len(mn){nm=strings.TrimSpace(mn[i])};if i<len(mq){q=strings.TrimSpace(mq[i])};if i<len(mv){v=strings.TrimSpace(mv[i])};if _,e=tx.ExecContext(r.Context(),"INSERT INTO mvademasrafi(code,name,qty,vahed,shomare_darkhast,kod_dastgah,tarikh) VALUES(?,?,?,?,?,?,?)",strings.TrimSpace(mc[i]),nm,q,v,id,cod,r.FormValue("tarikhend"));e!=nil{http.Error(w,"ثبت ماده مصرفی انجام نشد.",500);return}}
  if e=recordRequestEvent(tx,id,s,"edited",fmt.Sprintf("درخواست شماره %d ویرایش شد.",number));e!=nil{http.Error(w,"ثبت رویداد درخواست انجام نشد.",500);return}
  if e=auditRequest(tx,id,s,fmt.Sprintf("ویرایش درخواست شماره %d",number));e!=nil{http.Error(w,"ثبت audit درخواست انجام نشد.",500);return}
  if action=="complete"{notifyReviewers(tx,id,number,cod,"تکمیل");}else{notifyReviewers(tx,id,number,cod,"در حال بررسی قرار گرفت");}
  if e=tx.Commit();e!=nil{http.Error(w,"ذخیره درخواست انجام نشد.",500);return}
  http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return
 }
 if isCompletePath {
   if _,e=d.ExecContext(r.Context(),"UPDATE data SET status='in_progress', is_completed=0 WHERE id=? AND (status='pending' OR status IS NULL)",id);e!=nil{http.Error(w,"بررسی درخواست انجام نشد.",500);return}
 }
 var row struct{ID,Number int64;Code,Name,Desc,Status,Operational,Work,DateStart,TimeStart,DateEnd,TimeEnd,Downtime,Notes string; EtE,Pi,As,Te,Sa,DepBarghi,DepMekanik,DepAbzarsazi,DepTaminghate,DepKontrol,DepTasisat,DepTolid,DepSayertakhir int}
 e=d.QueryRowContext(r.Context(),"SELECT id,shomare_darkhast,codedastgah,namdastgah,sharhenaghs,status,device_operational_status,sharhekareanjamshode,tarikhstart,timestart,tarikhend,timeEnd,timetavaghofdastgah,tozihat,etefaghi,pishgirane,asasy,tekrary,sayer,barghi,mekanik,abzarsazi,taminghate,kontrol,tasisat,tolid,sayertakhir FROM data WHERE id=?",id).Scan(&row.ID,&row.Number,&row.Code,&row.Name,&row.Desc,&row.Status,&row.Operational,&row.Work,&row.DateStart,&row.TimeStart,&row.DateEnd,&row.TimeEnd,&row.Downtime,&row.Notes,&row.EtE,&row.Pi,&row.As,&row.Te,&row.Sa,&row.DepBarghi,&row.DepMekanik,&row.DepAbzarsazi,&row.DepTaminghate,&row.DepKontrol,&row.DepTasisat,&row.DepTolid,&row.DepSayertakhir);if e!=nil{http.NotFound(w,r);return}
 if row.Status=="completed" && isCompletePath { http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return }
 contractors,ce:=d.QueryContext(r.Context(),"SELECT cod,name FROM mojryjadid ORDER BY name");if ce!=nil{http.Error(w,"contractor query failed",500);return};defer contractors.Close()
 goods,ge:=d.QueryContext(r.Context(),"SELECT cod,name,vahed FROM kalajadid ORDER BY name");if ge!=nil{http.Error(w,"material query failed",500);return};defer goods.Close()
 type Ref struct{Cod,Name,Vahed string}; var cs []Ref; for contractors.Next(){var x Ref;if contractors.Scan(&x.Cod,&x.Name)==nil{cs=append(cs,x)}}
 var gs []Ref; for goods.Next(){var x Ref;if goods.Scan(&x.Cod,&x.Name,&x.Vahed)==nil{gs=append(gs,x)}}
 type ExistingContractor struct{Cod,Name,Date,Hours string}
 type ExistingMaterial struct{Cod,Name,Qty,Vahed string}
 var existingContractors []ExistingContractor
 cr,ecr:=d.QueryContext(r.Context(),"SELECT kod_mojri,nam_mojri,tarikh,saat FROM mojry WHERE shomare_darkhast=? ORDER BY id",id)
 if ecr==nil { defer cr.Close(); for cr.Next(){var x ExistingContractor; if cr.Scan(&x.Cod,&x.Name,&x.Date,&x.Hours)==nil{existingContractors=append(existingContractors,x)}} }
 var existingMaterials []ExistingMaterial
 mr,emr:=d.QueryContext(r.Context(),"SELECT code,name,qty,vahed FROM mvademasrafi WHERE shomare_darkhast=? ORDER BY id",id)
 if emr==nil { defer mr.Close(); for mr.Next(){var x ExistingMaterial; if mr.Scan(&x.Cod,&x.Name,&x.Qty,&x.Vahed)==nil{existingMaterials=append(existingMaterials,x)}} }
 workSelected:=map[string]bool{"etefaghi":row.EtE!=0,"pishgirane":row.Pi!=0,"asasy":row.As!=0,"tekrary":row.Te!=0,"sayer":row.Sa!=0}
 web.Render(w,"request_edit.html",map[string]any{"CSRFToken":s.CSRFToken,"Request":row,"WorkTypes":workTypes,"Statuses":operationalStatuses,"Contractors":cs,"Goods":gs,"ExistingContractors":existingContractors,"ExistingMaterials":existingMaterials,"WorkSelected":workSelected,"Today":jalali.TodayString(),"Now":jalali.NowTimeString()})
}

func(h RequestHandler)Detail(w http.ResponseWriter,r *http.Request){
 d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_search"){http.Error(w,"forbidden",403);return}
 idStr:=strings.TrimPrefix(r.URL.Path,"/requests/");idStr=strings.TrimSuffix(idStr,"/");id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.NotFound(w,r);return}
 var x struct{ID,Number int64;Code,Name,Date,Time,Requester,Desc,Status,Operational,Work,DateStart,TimeStart,DateEnd,TimeEnd,Downtime,Notes string}
 e=d.QueryRowContext(r.Context(),"SELECT id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,timedarkhast,darkhastkonande,sharhenaghs,status,device_operational_status,sharhekareanjamshode,tarikhstart,timestart,tarikhend,timeEnd,timetavaghofdastgah,tozihat FROM data WHERE id=?",id).Scan(&x.ID,&x.Number,&x.Code,&x.Name,&x.Date,&x.Time,&x.Requester,&x.Desc,&x.Status,&x.Operational,&x.Work,&x.DateStart,&x.TimeStart,&x.DateEnd,&x.TimeEnd,&x.Downtime,&x.Notes);if e!=nil{http.NotFound(w,r);return}
 statusFa:=map[string]string{"pending":"در انتظار بررسی","in_progress":"در حال بررسی","completed":"تکمیل شده"}; sf:=statusFa[x.Status];if sf==""{sf=x.Status}
 type Contractor struct{Name,Date,Hours string};var cs []Contractor
 rows,e:=d.QueryContext(r.Context(),"SELECT nam_mojri,tarikh,saat FROM mojry WHERE shomare_darkhast=? ORDER BY id",id);if e==nil{defer rows.Close();for rows.Next(){var z Contractor;if rows.Scan(&z.Name,&z.Date,&z.Hours)==nil{cs=append(cs,z)}}}
 type Material struct{Name,Qty,Unit string};var ms []Material
 rows2,e:=d.QueryContext(r.Context(),"SELECT name,qty,vahed FROM mvademasrafi WHERE shomare_darkhast=? ORDER BY id",id);if e==nil{defer rows2.Close();for rows2.Next(){var z Material;if rows2.Scan(&z.Name,&z.Qty,&z.Unit)==nil{ms=append(ms,z)}}}
 type Event struct{Type,Description,Username,Time string};var evs []Event
 er,e:=d.QueryContext(r.Context(),"SELECT event_type,description,username,CONVERT(nvarchar(30),event_time,126) FROM repair_request_events WHERE request_id=? ORDER BY id DESC",id);if e==nil{defer er.Close();for er.Next(){var z Event;if er.Scan(&z.Type,&z.Description,&z.Username,&z.Time)==nil{evs=append(evs,z)}}}
 web.Render(w,"request_detail.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Request":struct{ID,Number int64;Code,Name,Date,Time,Requester,Desc,Status,StatusFa,Operational,Work,DateStart,TimeStart,DateEnd,TimeEnd,Downtime,Notes string}{x.ID,x.Number,x.Code,x.Name,x.Date,x.Time,x.Requester,x.Desc,x.Status,sf,x.Operational,x.Work,x.DateStart,x.TimeStart,x.DateEnd,x.TimeEnd,x.Downtime,x.Notes},"Contractors":cs,"Materials":ms,"Events":evs})
}ackage repair

import (
	"database/sql"
	"fmt"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/saiedrahimi252/game/internal/auth"
	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/jalali"
	"github.com/saiedrahimi252/game/internal/tenant"
	"github.com/saiedrahimi252/game/internal/web"
)

type RequestHandler struct{ Config config.Config; Tenants tenant.Repository; Sessions *auth.SessionManager }

var workTypes = []struct{ Key, Label string }{{"etefaghi","تعمیرات اتفاقی"},{"pishgirane","پیشگیرانه"},{"asasy","تعمیرات اساسی"},{"tekrary","خرابی تکراری"},{"sayer","سایر"}}
var operationalStatuses = []struct{ Key, Label string }{{"stopped","دستگاه متوقف شده"},{"will_stop","دستگاه متوقف خواهد شد"},{"running","دستگاه در حال کار است"}}

func (h RequestHandler) db(r *http.Request)(*sql.DB,*auth.Session,error){s,e:=h.Sessions.Get(r);if e!=nil||s.CompanyDB==""{return nil,nil,fmt.Errorf("company database unavailable")};d,e:=h.Tenants.ConfiguredCompanyDB(r.Context(),s.CompanyDB);return d,&s,e}
func allowed(s *auth.Session, ps ...string) bool { if s.Role=="admin"{return true}; for _,p:=range ps{for _,x:=range s.Permissions{if x==p{return true}}};return false }
func nextRequestIDTx(tx *sql.Tx) (int64,error){var n sql.NullInt64; if e:=tx.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data WITH (UPDLOCK,HOLDLOCK)").Scan(&n);e!=nil{return 0,e};return n.Int64+1,nil}
func validStatus(v string) bool {for _,x:=range operationalStatuses{if x.Key==v{return true}};return false}
func norm(s string) string {r:=strings.NewReplacer("ي","ی","ى","ی","ك","ک","ة","ه","ۀ","ه","ؤ","و","إ","ا","أ","ا","‌"," ");return strings.ToLower(strings.TrimSpace(r.Replace(s)))}
func tokenSet(s string) map[string]bool {
	out:=map[string]bool{}
	var b strings.Builder
	flush:=func(){if b.Len()>0{out[b.String()]=true;b.Reset()}}
	for _,r:=range s {
		if unicode.IsLetter(r)||unicode.IsDigit(r)||r=='_' {b.WriteRune(r)} else {flush()}
	}
	flush()
	return out
}
func editSimilarity(a, b string) float64 {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 && len(br) == 0 { return 1 }
	if len(ar) == 0 || len(br) == 0 { return 0 }
	prev := make([]int, len(br)+1)
	for j := range prev { prev[j] = j }
	for i, ra := range ar {
		cur := make([]int, len(br)+1); cur[0] = i+1
		for j, rb := range br {
			cost := 0; if ra != rb { cost = 1 }
			cur[j+1] = min3(cur[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = cur
	}
	dist := prev[len(br)]
	return float64(len(ar)+len(br)-dist) / float64(len(ar)+len(br))
}
func min3(a,b,c int) int { if a < b { if a < c { return a }; return c }; if b < c { return b }; return c }
func similarity(a,b string) float64 {
	a=norm(a); b=norm(b)
	if a=="" || b=="" { return 0 }
	if a==b { return 1 }
	ratio := editSimilarity(a,b)
	ta:=map[string]bool{}; tb:=map[string]bool{}
	for x:=range tokenSet(a){ta[x]=true}
	for x:=range tokenSet(b){tb[x]=true}
	overlap:=0
	for x:=range ta{if tb[x]{overlap++}}
	den:=len(ta); if len(tb)<den {den=len(tb)}
	ov:=0.0; if den>0 {ov=float64(overlap)/float64(den)}
	if ov > ratio { return ov }
	return ratio
}
func duplicateRecent(d *sql.DB, cod, desc, date string) bool { date= strings.TrimSpace(date); t,ok:=jalali.ParseJalaliDate(date);if !ok{return false}; from:=t.AddDate(0,0,-90); fy,fm,fd:=jalali.GregorianToJalali(from.Year(),int(from.Month()),from.Day()); fromS:=jalali.Format(fy,fm,fd); rows,e:=d.Query("SELECT sharhenaghs FROM data WHERE codedastgah=? AND tarikhdarkhast>=? AND tarikhdarkhast<=?",cod,fromS,date);if e!=nil{return false};defer rows.Close();if len(norm(desc))<5{return false};for rows.Next(){var other sql.NullString;if rows.Scan(&other)!=nil{continue};if len(norm(other.String))>=5&&similarity(desc,other.String)>=0.72{return true}};return false}
func enforcedDateTime(s *auth.Session,date,tm string)(string,string){if s.Role=="admin"{return strings.TrimSpace(date),strings.TrimSpace(tm)};return jalali.TodayString(),jalali.NowTimeString()}

func recordRequestEvent(tx *sql.Tx, requestID int64, s *auth.Session, eventType, description string) error {
	_,err:=tx.Exec("INSERT INTO repair_request_events(request_id,event_type,description,user_id,username,event_time) VALUES(?,?,?,?,?,SYSUTCDATETIME())",requestID,eventType,description,s.UserID,s.Username)
	return err
}
func auditRequest(tx *sql.Tx, requestID int64, s *auth.Session, action string) error {
	_,err:=tx.Exec("INSERT INTO audit_log(user_id,username,action,event_time,ip_address,user_agent) VALUES(?,?,?,CONVERT(nvarchar(30),SYSUTCDATETIME(),126),'','')",s.UserID,s.Username,action)
	return err
}
func notifyReviewers(tx *sql.Tx, requestID int64, number int64, cod, kind string) {
	rows,e:=tx.Query("SELECT id FROM users WHERE is_active=1 AND (role='admin' OR id IN (SELECT user_id FROM user_permissions WHERE permission_key='repair.request_review'))")
	if e!=nil{return};defer rows.Close()
	msg:=fmt.Sprintf("درخواست شماره %d برای دستگاه %s %s شد.",number,cod,kind)
	for rows.Next(){var uid int64;if rows.Scan(&uid)==nil{_,_=tx.Exec("INSERT INTO app_notifications(recipient_user_id,notification_type,title,message,url,is_read,created_at) VALUES(?,?,?,?,?,0,SYSUTCDATETIME())",uid,"request_"+kind,"وضعیت درخواست",msg,fmt.Sprintf("/requests/%d",requestID))}}
}

func(h RequestHandler)New(w http.ResponseWriter,r *http.Request){
	d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create"){http.Error(w,"forbidden",403);return}
	if r.Method=="POST"{
		if e=r.ParseForm();e!=nil{http.Error(w,"invalid form",400);return}
		cod,name,desc:=strings.TrimSpace(r.FormValue("codedastgah")),strings.TrimSpace(r.FormValue("namdastgah")),strings.TrimSpace(r.FormValue("sharhenaghs"))
		hasType:=false; flags:=make([]int,0,5);for _,x:=range workTypes{v:=r.FormValue("wt_"+x.Key)!="";if x.Key!="tekrary"&&v{hasType=true};flags=append(flags,0)};if !hasType&&r.FormValue("wt_tekrary")==""{http.Error(w,"یکی از انواع کار درخواستی را انتخاب کنید.",400);return}
		if cod==""||name==""||desc==""{http.Error(w,"کد، نام دستگاه و شرح خرابی الزامی است.",400);return}
		var dn string;if e=d.QueryRowContext(r.Context(),"SELECT name FROM dastgahjadid WHERE cod=?",cod).Scan(&dn);e!=nil||strings.TrimSpace(dn)!=name{http.Error(w,"کد یا نام دستگاه معتبر نیست.",400);return}
		status:=strings.TrimSpace(r.FormValue("device_operational_status"));if !validStatus(status){http.Error(w,"وضعیت فعلی دستگاه نامعتبر است.",400);return}
		cods,names,dates,hours:=r.Form["contractor_cod[]"],r.Form["contractor_name[]"],r.Form["contractor_date[]"],r.Form["contractor_hours[]"];if len(cods)!=len(names)||len(cods)!=len(dates)||len(cods)!=len(hours){http.Error(w,"ساختار اطلاعات مجری‌ها نامعتبر است.",400);return};for i:=range cods{if strings.TrimSpace(cods[i])==""&&strings.TrimSpace(names[i])==""{continue};if strings.TrimSpace(cods[i])==""||strings.TrimSpace(names[i])==""||strings.TrimSpace(dates[i])==""||strings.TrimSpace(hours[i])==""{http.Error(w,"اطلاعات مجری ناقص است.",400);return}}
		mc,mn,mq,mv:=r.Form["material_cod[]"],r.Form["material_name[]"],r.Form["material_qty[]"],r.Form["material_vahed[]"];if len(mc)!=len(mn)||len(mc)!=len(mq)||len(mc)!=len(mv){http.Error(w,"ساختار اطلاعات مواد نامعتبر است.",400);return};for i:=range mc{if strings.TrimSpace(mc[i])==""&&strings.TrimSpace(mn[i])==""{continue};if strings.TrimSpace(mc[i])==""||strings.TrimSpace(mn[i])==""||strings.TrimSpace(mq[i])==""{http.Error(w,"اطلاعات ماده مصرفی ناقص است.",400);return};if _,e:=strconv.ParseFloat(strings.TrimSpace(mq[i]),64);e!=nil{http.Error(w,"تعداد ماده مصرفی نامعتبر است.",400);return}}
		date,tm:=enforcedDateTime(s,r.FormValue("tarikhdarkhast"),r.FormValue("timedarkhast"))
		dup:=duplicateRecent(d,cod,desc,date)
		tx,e:=d.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return};defer tx.Rollback()
		n,e:=nextRequestIDTx(tx);if e!=nil{http.Error(w,"تولید شماره درخواست انجام نشد.",500);return}
		for i,x:=range workTypes{flags[i]=0;if r.FormValue("wt_"+x.Key)!=""{flags[i]=1};if x.Key=="tekrary"&&dup{flags[i]=1}}
		requester:=strings.TrimSpace(r.FormValue("darkhastkonande"));if s.Role!="admin"{requester=s.FullName;if requester==""{requester=s.Username}}
		var id int64
		e=tx.QueryRowContext(r.Context(),`INSERT INTO data(shomare_darkhast,etefaghi,pishgirane,asasy,tekrary,sayer,namdastgah,codedastgah,sharhenaghs,device_operational_status,darkhastkonande,tarikhdarkhast,timedarkhast,status,is_completed) OUTPUT INSERTED.id VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,'pending',0)`,n,flags[0],flags[1],flags[2],flags[3],flags[4],name,cod,desc,status,requester,date,tm).Scan(&id)
		if e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return}
		if e=recordRequestEvent(tx,id,s,"created",fmt.Sprintf("درخواست شماره %d ثبت شد.",n));e!=nil{http.Error(w,"ثبت رویداد درخواست انجام نشد.",500);return}
		if e=auditRequest(tx,id,s,fmt.Sprintf("ثبت درخواست شماره %d",n));e!=nil{http.Error(w,"ثبت audit درخواست انجام نشد.",500);return}
		notifyReviewers(tx,id,n,cod,"ثبت");
		if e=tx.Commit();e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return}
		http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return
	}
	rows,e:=d.QueryContext(r.Context(),"SELECT cod,name FROM dastgahjadid ORDER BY name");if e!=nil{http.Error(w,"device query failed",500);return};defer rows.Close();type D struct{Cod,Name string};ds:=[]D{};for rows.Next(){var x D;if rows.Scan(&x.Cod,&x.Name)==nil{ds=append(ds,x)}}
	web.Render(w,"request_form.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"NextID":nextRequestIDDirect(d),"Today":jalali.TodayString(),"Now":jalali.NowTimeString(),"CSRFToken":s.CSRFToken,"Devices":ds,"WorkTypes":workTypes,"Statuses":operationalStatuses})
}
func nextRequestIDDirect(d *sql.DB)int64{var n sql.NullInt64;if d.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data").Scan(&n)!=nil{return 1};return n.Int64+1}

func(h RequestHandler)DeviceSearch(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create","repair.request_search"){http.Error(w,"forbidden",403);return};q:=norm(r.URL.Query().Get("q"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 20 cod,name FROM dastgahjadid ORDER BY name");if e!=nil{http.Error(w,"search failed",500);return};defer rows.Close();type D struct{Cod,Name string};out:=[]D{};for rows.Next(){var x D;if rows.Scan(&x.Cod,&x.Name)!=nil{continue};if q==""||strings.Contains(norm(x.Cod),q)||strings.Contains(norm(x.Name),q){out=append(out,x)}};w.Header().Set("Content-Type","application/json; charset=utf-8"); _=json.NewEncoder(w).Encode(out)}
func(h RequestHandler)DeviceHistory(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create"){http.Error(w,"forbidden",403);return};cod:=strings.TrimSpace(r.URL.Query().Get("cod"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 20 codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,sharhekareanjamshode FROM data WHERE codedastgah=? ORDER BY id DESC",cod);if e!=nil{http.Error(w,"history failed",500);return};defer rows.Close();out:=[]map[string]any{};for rows.Next(){var c,n,dt,ds,work sql.NullString;if rows.Scan(&c,&n,&dt,&ds,&work)==nil{out=append(out,map[string]any{"codedastgah":c.String,"namdastgah":n.String,"tarikhdarkhast":dt.String,"sharhenaghs":ds.String,"sharhekareanjamshode":work.String})}};w.Header().Set("Content-Type","application/json; charset=utf-8"); _=json.NewEncoder(w).Encode(out)}

func(h RequestHandler)Search(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_search"){http.Error(w,"forbidden",403);return};q:=strings.TrimSpace(r.URL.Query().Get("q"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 100 id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,status FROM data WHERE CAST(shomare_darkhast AS NVARCHAR(50)) LIKE ? OR codedastgah LIKE ? OR namdastgah LIKE ? OR sharhenaghs LIKE ? ORDER BY id DESC","%"+q+"%","%"+q+"%","%"+q+"%","%"+q+"%");if e!=nil{http.Error(w,"search failed",500);return};defer rows.Close();type R struct{ID,Number int64;Code,Name,Date,Desc,Status string};rs:=[]R{};for rows.Next(){var x R;if rows.Scan(&x.ID,&x.Number,&x.Code,&x.Name,&x.Date,&x.Desc,&x.Status)==nil{rs=append(rs,x)}};web.Render(w,"request_search.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Rows":rs,"Query":q})}

func(h RequestHandler)Delete(w http.ResponseWriter,r *http.Request){
	d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close()
	if s.Role!="admin"{http.Error(w,"forbidden",403);return}
	idStr:=strings.TrimPrefix(r.URL.Path,"/requests/");idStr=strings.TrimSuffix(idStr,"/delete");id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.Error(w,"invalid request id",400);return}
	tx,e:=d.BeginTx(r.Context(),nil);if e!=nil{http.Error(w,"delete failed",500);return};defer tx.Rollback()
	var number sql.NullInt64;var code sql.NullString
	if e=tx.QueryRowContext(r.Context(),"SELECT shomare_darkhast,codedastgah FROM data WHERE id=?",id).Scan(&number,&code);e!=nil{if e==sql.ErrNoRows{http.Error(w,"request not found",404);return};http.Error(w,"delete failed",500);return}
	desc:=fmt.Sprintf("درخواست شماره %d حذف شد.",number.Int64)
	if e=recordRequestEvent(tx,id,s,"deleted",desc);e!=nil{http.Error(w,"delete event failed",500);return}
	if e=auditRequest(tx,id,s,fmt.Sprintf("حذف درخواست شماره %d",number.Int64));e!=nil{http.Error(w,"delete audit failed",500);return}
	if _,e=tx.ExecContext(r.Context(),"DELETE FROM mojry WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"delete failed",500);return}
	if _,e=tx.ExecContext(r.Context(),"DELETE FROM mvademasrafi WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"delete failed",500);return}
	if _,e=tx.ExecContext(r.Context(),"DELETE FROM data WHERE id=?",id);e!=nil{http.Error(w,"delete failed",500);return}
	if e=tx.Commit();e!=nil{http.Error(w,"delete failed",500);return}
	http.Redirect(w,r,auth.SafeNextURL(r.FormValue("next"),"/requests"),http.StatusSeeOther)
}

func(h RequestHandler)Edit(w http.ResponseWriter,r *http.Request){
 d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close()
 if !allowed(s,"repair.request_review","repair.request_search"){http.Error(w,"forbidden",403);return}
 path:=strings.TrimPrefix(r.URL.Path,"/requests/")
  isCompletePath:=strings.HasSuffix(path,"/complete")
  path=strings.TrimSuffix(path,"/edit")
  path=strings.TrimSuffix(path,"/complete")
  idStr:=strings.TrimSuffix(path,"/")
  id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.NotFound(w,r);return}
 if r.Method=="POST"{
  if e=r.ParseForm();e!=nil{http.Error(w,"invalid form",400);return}
  cod,name,desc:=strings.TrimSpace(r.FormValue("codedastgah")),strings.TrimSpace(r.FormValue("namdastgah")),strings.TrimSpace(r.FormValue("sharhenaghs"))
  if cod==""||name==""||desc==""{http.Error(w,"کد، نام دستگاه و شرح خرابی الزامی است.",400);return}
  var dn string;if e=d.QueryRowContext(r.Context(),"SELECT name FROM dastgahjadid WHERE cod=?",cod).Scan(&dn);e!=nil||strings.TrimSpace(dn)!=name{http.Error(w,"کد یا نام دستگاه معتبر نیست.",400);return}
  status:=strings.TrimSpace(r.FormValue("device_operational_status"));if !validStatus(status){http.Error(w,"وضعیت فعلی دستگاه نامعتبر است.",400);return}
  action:=r.FormValue("action")
  if action!="complete" && action!="save_progress" { action="complete" }
  if isCompletePath { action="complete" }
  var currentStatus string
  if e=d.QueryRowContext(r.Context(),"SELECT status FROM data WHERE id=?",id).Scan(&currentStatus);e!=nil{http.NotFound(w,r);return}
  if action=="save_progress" && currentStatus!="in_progress" { http.Error(w,"ذخیره ادامه تعمیر فقط برای درخواست‌های در حال بررسی قابل استفاده است.",400);return }
  cods,names,dates,hours:=r.Form["contractor_cod[]"],r.Form["contractor_name[]"],r.Form["contractor_date[]"],r.Form["contractor_hours[]"]
  if len(cods)!=len(names)||len(cods)!=len(dates)||len(cods)!=len(hours){http.Error(w,"ساختار اطلاعات مجری‌ها نامعتبر است.",400);return}
  for i:=range cods {
    cod:=strings.TrimSpace(cods[i]); name:=strings.TrimSpace(names[i]); datev:=strings.TrimSpace(dates[i]); hr:=strings.TrimSpace(hours[i])
    if cod==""&&name=="" {continue}
    if cod==""||name==""||datev==""||hr=="" {http.Error(w,"اطلاعات مجری ناقص است.",400);return}
    var expected string
    if e=d.QueryRowContext(r.Context(),"SELECT name FROM mojryjadid WHERE cod=?",cod).Scan(&expected);e!=nil||strings.TrimSpace(expected)!=name {http.Error(w,"کد یا نام مجری معتبر نیست؛ اطلاعات درخواست ثبت نشد.",400);return}
  }
  mc,mn,mq,mv:=r.Form["material_cod[]"],r.Form["material_name[]"],r.Form["material_qty[]"],r.Form["material_vahed[]"]
  if len(mc)!=len(mn)||len(mc)!=len(mq)||len(mc)!=len(mv){http.Error(w,"ساختار اطلاعات مواد نامعتبر است.",400);return}
  for i:=range mc {
    cod:=strings.TrimSpace(mc[i]); name:=strings.TrimSpace(mn[i]); qty:=strings.TrimSpace(mq[i])
    if cod==""&&name=="" {continue}
    if cod==""||name==""||qty=="" {http.Error(w,"اطلاعات ماده مصرفی ناقص است.",400);return}
    if _,e=strconv.ParseFloat(qty,64);e!=nil{http.Error(w,"تعداد ماده مصرفی نامعتبر است.",400);return}
    var expected string
    if e=d.QueryRowContext(r.Context(),"SELECT name FROM kalajadid WHERE cod=?",cod).Scan(&expected);e!=nil||strings.TrimSpace(expected)!=name {http.Error(w,"کد یا نام کالا معتبر نیست؛ اطلاعات درخواست ثبت نشد.",400);return}
  }
  tx,e:=d.BeginTx(r.Context(),nil);if e!=nil{http.Error(w,"ویرایش انجام نشد.",500);return};defer tx.Rollback()
  var number int64;if e=tx.QueryRowContext(r.Context(),"SELECT shomare_darkhast FROM data WHERE id=?",id).Scan(&number);e!=nil{http.NotFound(w,r);return}
  workFlag:=func(k string) int { if r.FormValue("wt_"+k)!="" { return 1 }; return 0 }
  depFlag:=func(k string) int { if r.FormValue("dep_"+k)!="" { return 1 }; return 0 }
  _,e=tx.ExecContext(r.Context(),`UPDATE data SET etefaghi=?,pishgirane=?,asasy=?,tekrary=?,sayer=?,barghi=?,mekanik=?,abzarsazi=?,taminghate=?,kontrol=?,tasisat=?,tolid=?,sayertakhir=?,namdastgah=?,codedastgah=?,sharhenaghs=?,device_operational_status=?,sharhekareanjamshode=?,tarikhstart=?,timestart=?,tarikhend=?,timeEnd=?,timetavaghofdastgah=?,tozihat=?,status=?,is_completed=? WHERE id=?`,workFlag("etefaghi"),workFlag("pishgirane"),workFlag("asasy"),workFlag("tekrary"),workFlag("sayer"),depFlag("barghi"),depFlag("mekanik"),depFlag("abzarsazi"),depFlag("taminghate"),depFlag("kontrol"),depFlag("tasisat"),depFlag("tolid"),depFlag("sayertakhir"),name,cod,desc,status,r.FormValue("sharhekareanjamshode"),r.FormValue("tarikhstart"),r.FormValue("timestart"),r.FormValue("tarikhend"),r.FormValue("timeEnd"),r.FormValue("timetavaghofdastgah"),r.FormValue("tozihat"),func()string{if action=="save_progress"{return "in_progress"};return "completed"}(),func()int{if action=="save_progress"{return 0};return 1}(),id)
  if e!=nil{http.Error(w,"ذخیره درخواست انجام نشد.",500);return}
  if _,e=tx.ExecContext(r.Context(),"DELETE FROM mojry WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"حذف مجری‌های قبلی انجام نشد.",500);return}
  if _,e=tx.ExecContext(r.Context(),"DELETE FROM mvademasrafi WHERE shomare_darkhast=?",id);e!=nil{http.Error(w,"حذف مواد قبلی انجام نشد.",500);return}
  cods,names,dates,hours=r.Form["contractor_cod[]"],r.Form["contractor_name[]"],r.Form["contractor_date[]"],r.Form["contractor_hours[]"]
  for i:=0;i<len(cods);i++{if strings.TrimSpace(cods[i])==""{continue};nm:="";if i<len(names){nm=strings.TrimSpace(names[i])};dt:="";if i<len(dates){dt=strings.TrimSpace(dates[i])};hr:="";if i<len(hours){hr=strings.TrimSpace(hours[i])};if _,e=tx.ExecContext(r.Context(),"INSERT INTO mojry(kod_mojri,nam_mojri,shomare_darkhast,tarikh,saat,kod_dastgah) VALUES(?,?,?,?,?,?)",strings.TrimSpace(cods[i]),nm,id,dt,hr,cod);e!=nil{http.Error(w,"ثبت مجری انجام نشد.",500);return}}
  mc,mn,mq,mv=r.Form["material_cod[]"],r.Form["material_name[]"],r.Form["material_qty[]"],r.Form["material_vahed[]"]
  for i:=0;i<len(mc);i++{if strings.TrimSpace(mc[i])==""{continue};nm,q,v:="", "", "";if i<len(mn){nm=strings.TrimSpace(mn[i])};if i<len(mq){q=strings.TrimSpace(mq[i])};if i<len(mv){v=strings.TrimSpace(mv[i])};if _,e=tx.ExecContext(r.Context(),"INSERT INTO mvademasrafi(code,name,qty,vahed,shomare_darkhast,kod_dastgah,tarikh) VALUES(?,?,?,?,?,?,?)",strings.TrimSpace(mc[i]),nm,q,v,id,cod,r.FormValue("tarikhend"));e!=nil{http.Error(w,"ثبت ماده مصرفی انجام نشد.",500);return}}
  if e=recordRequestEvent(tx,id,s,"edited",fmt.Sprintf("درخواست شماره %d ویرایش شد.",number));e!=nil{http.Error(w,"ثبت رویداد درخواست انجام نشد.",500);return}
  if e=auditRequest(tx,id,s,fmt.Sprintf("ویرایش درخواست شماره %d",number));e!=nil{http.Error(w,"ثبت audit درخواست انجام نشد.",500);return}
  if action=="complete"{notifyReviewers(tx,id,number,cod,"تکمیل");}else{notifyReviewers(tx,id,number,cod,"در حال بررسی قرار گرفت");}
  if e=tx.Commit();e!=nil{http.Error(w,"ذخیره درخواست انجام نشد.",500);return}
  http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return
 }
 if isCompletePath {
   if _,e=d.ExecContext(r.Context(),"UPDATE data SET status='in_progress', is_completed=0 WHERE id=? AND (status='pending' OR status IS NULL)",id);e!=nil{http.Error(w,"بررسی درخواست انجام نشد.",500);return}
 }
 type EditRequest struct{ID,Number int64;Code,Name,Desc,Status,Operational,Work,DateStart,TimeStart,DateEnd,TimeEnd,Downtime,Notes string; EtE,Pi,As,Te,Sa,DepBarghi,DepMekanik,DepAbzarsazi,DepTaminghate,DepKontrol,DepTasisat,DepTolid,DepSayertakhir int}
 var row EditRequest
 e=d.QueryRowContext(r.Context(),"SELECT id,shomare_darkhast,codedastgah,namdastgah,sharhenaghs,status,device_operational_status,sharhekareanjamshode,tarikhstart,timestart,tarikhend,timeEnd,timetavaghofdastgah,tozihat,etefaghi,pishgirane,asasy,tekrary,sayer,barghi,mekanik,abzarsazi,taminghate,kontrol,tasisat,tolid,sayertakhir FROM data WHERE id=?",id).Scan(&row.ID,&row.Number,&row.Code,&row.Name,&row.Desc,&row.Status,&row.Operational,&row.Work,&row.DateStart,&row.TimeStart,&row.DateEnd,&row.TimeEnd,&row.Downtime,&row.Notes,&row.EtE,&row.Pi,&row.As,&row.Te,&row.Sa,&row.DepBarghi,&row.DepMekanik,&row.DepAbzarsazi,&row.DepTaminghate,&row.DepKontrol,&row.DepTasisat,&row.DepTolid,&row.DepSayertakhir);if e!=nil{http.NotFound(w,r);return}
 if row.Status=="completed" && isCompletePath { http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return }
 contractors,ce:=d.QueryContext(r.Context(),"SELECT cod,name FROM mojryjadid ORDER BY name");if ce!=nil{http.Error(w,"contractor query failed",500);return};defer contractors.Close()
 goods,ge:=d.QueryContext(r.Context(),"SELECT cod,name,vahed FROM kalajadid ORDER BY name");if ge!=nil{http.Error(w,"material query failed",500);return};defer goods.Close()
 type Ref struct{Cod,Name,Vahed string}; var cs []Ref; for contractors.Next(){var x Ref;if contractors.Scan(&x.Cod,&x.Name)==nil{cs=append(cs,x)}}
 var gs []Ref; for goods.Next(){var x Ref;if goods.Scan(&x.Cod,&x.Name,&x.Vahed)==nil{gs=append(gs,x)}}
 type ExistingContractor struct{Cod,Name,Date,Hours string}
 type ExistingMaterial struct{Cod,Name,Qty,Vahed string}
 var existingContractors []ExistingContractor
 cr,ecr:=d.QueryContext(r.Context(),"SELECT kod_mojri,nam_mojri,tarikh,saat FROM mojry WHERE shomare_darkhast=? ORDER BY id",id)
 if ecr==nil { defer cr.Close(); for cr.Next(){var x ExistingContractor;if cr.Scan(&x.Cod,&x.Name,&x.Date,&x.Hours)==nil{existingContractors=append(existingContractors,x)}} }
 var existingMaterials []ExistingMaterial
 mr,emr:=d.QueryContext(r.Context(),"SELECT code,name,qty,vahed FROM mvademasrafi WHERE shomare_darkhast=? ORDER BY id",id)
 if emr==nil { defer mr.Close(); for mr.Next(){var x ExistingMaterial;if mr.Scan(&x.Cod,&x.Name,&x.Qty,&x.Vahed)==nil{existingMaterials=append(existingMaterials,x)}} }
 workSelected:=map[string]bool{"etefaghi":row.EtE!=0,"pishgirane":row.Pi!=0,"asasy":row.As!=0,"tekrary":row.Te!=0,"sayer":row.Sa!=0}
 web.Render(w,"request_edit.html",map[string]any{"CSRFToken":s.CSRFToken,"Request":row,"WorkTypes":workTypes,"Statuses":operationalStatuses,"Contractors":cs,"Goods":gs,"ExistingContractors":existingContractors,"ExistingMaterials":existingMaterials,"WorkSelected":workSelected,"Today":jalali.TodayString(),"Now":jalali.NowTimeString()})
}

func(h RequestHandler)Detail(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_search"){http.Error(w,"forbidden",403);return};idStr:=strings.TrimPrefix(r.URL.Path,"/requests/");idStr=strings.TrimSuffix(idStr,"/");id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.NotFound(w,r);return};var x struct{ID,Number int64;Code,Name,Date,Time,Requester,Desc,Status,Operational,Work string};e=d.QueryRowContext(r.Context(),"SELECT id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,timedarkhast,darkhastkonande,sharhenaghs,status,device_operational_status,sharhekareanjamshode FROM data WHERE id=?",id).Scan(&x.ID,&x.Number,&x.Code,&x.Name,&x.Date,&x.Time,&x.Requester,&x.Desc,&x.Status,&x.Operational,&x.Work);if e!=nil{http.NotFound(w,r);return};web.Render(w,"request_detail.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Request":x})}
