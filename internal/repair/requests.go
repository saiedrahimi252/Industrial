package repair

import (
	"database/sql"
	"fmt"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/game/internal/auth"
	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/jalali"
	"github.com/saiedrahimi252/game/internal/tenant"
	"github.com/saiedrahimi252/game/internal/web"
)

type RequestHandler struct{ Config config.Config; Tenants tenant.Repository; Sessions *auth.SessionManager }

var workTypes = []struct{ Key, Label string }{{"etefaghi","تعمیرات اتفاقی"},{"pishgirane","پیشگیرانه"},{"asasy","تعمیرات اساسی"},{"tekrary","خرابی تکراری"},{"sayer","سایر"}}
var operationalStatuses = []struct{ Key, Label string }{{"stopped","دستگاه متوقف شده"},{"will_stop","دستگاه متوقف خواهد شد"},{"running","دستگاه در حال کار است"}}

func (h RequestHandler) db(r *http.Request)(*sql.DB,*auth.Session,error){s,e:=h.Sessions.Get(r);if e!=nil||s.CompanyDB==""{return nil,nil,fmt.Errorf("company database unavailable")};d,e:=h.Tenants.ConfiguredCompanyDB(r.Context(),s.CompanyDB);return d,s,e}
func allowed(s *auth.Session, ps ...string) bool { if s.Role=="admin"{return true}; for _,p:=range ps{for _,x:=range s.Permissions{if x==p{return true}}};return false }
func nextRequestIDTx(tx *sql.Tx) (int64,error){var n sql.NullInt64; if e:=tx.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data WITH (UPDLOCK,HOLDLOCK)").Scan(&n);e!=nil{return 0,e};return n.Int64+1,nil}
func validStatus(v string) bool {for _,x:=range operationalStatuses{if x.Key==v{return true}};return false}
func norm(s string) string {r:=strings.NewReplacer("ي","ی","ى","ی","ك","ک","ة","ه","ۀ","ه","ؤ","و","إ","ا","أ","ا","‌"," ");return strings.ToLower(strings.TrimSpace(r.Replace(s)))}
var tokenRE=regexp.MustCompile("[\p{L}\p{N}_]+")
func similarity(a,b string) float64 {a=norm(a);b=norm(b);if a==""||b==""{return 0};if a==b{return 1};ta:=map[string]bool{};tb:=map[string]bool{};for _,x:=range tokenRE.FindAllString(a,-1){ta[x]=true};for _,x:=range tokenRE.FindAllString(b,-1){tb[x]=true};overlap:=0;for x:=range ta{if tb[x]{overlap++}};den:=len(ta);if len(tb)<den{den=len(tb)};var ov float64;if den>0{ov=float64(overlap)/float64(den)};return ov}
func duplicateRecent(d *sql.DB, cod, desc, date string) bool { date= strings.TrimSpace(date); t,ok:=jalali.ParseJalaliDate(date);if !ok{return false}; from:=t.AddDate(0,0,-90); fy,fm,fd:=jalali.GregorianToJalali(from.Year(),int(from.Month()),from.Day()); fromS:=jalali.Format(fy,fm,fd); rows,e:=d.Query("SELECT sharhenaghs FROM data WHERE codedastgah=? AND tarikhdarkhast>=? AND tarikhdarkhast<=?",cod,fromS,date);if e!=nil{return false};defer rows.Close();if len(norm(desc))<5{return false};for rows.Next(){var other sql.NullString;if rows.Scan(&other)!=nil{continue};if len(norm(other.String))>=5&&similarity(desc,other.String)>=0.72{return true}};return false}
func enforcedDateTime(s *auth.Session,date,tm string)(string,string){if s.Role=="admin"{return strings.TrimSpace(date),strings.TrimSpace(tm)};return jalali.TodayString(),jalali.NowTimeString()}

func(h RequestHandler)New(w http.ResponseWriter,r *http.Request){
	d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create"){http.Error(w,"forbidden",403);return}
	if r.Method=="POST"{
		if e=r.ParseForm();e!=nil{http.Error(w,"invalid form",400);return}
		cod,name,desc:=strings.TrimSpace(r.FormValue("codedastgah")),strings.TrimSpace(r.FormValue("namdastgah")),strings.TrimSpace(r.FormValue("sharhenaghs"))
		hasType:=false; flags:=make([]int,0,5);for _,x:=range workTypes{v:=r.FormValue("wt_"+x.Key)!="";if x.Key!="tekrary"&&v{hasType=true};flags=append(flags,0)};if !hasType&&r.FormValue("wt_tekrary")==""{http.Error(w,"یکی از انواع کار درخواستی را انتخاب کنید.",400);return}
		if cod==""||name==""||desc==""{http.Error(w,"کد، نام دستگاه و شرح خرابی الزامی است.",400);return}
		var dn string;if e=d.QueryRowContext(r.Context(),"SELECT name FROM dastgahjadid WHERE cod=?",cod).Scan(&dn);e!=nil||strings.TrimSpace(dn)!=name{http.Error(w,"کد یا نام دستگاه معتبر نیست.",400);return}
		status:=strings.TrimSpace(r.FormValue("device_operational_status"));if !validStatus(status){http.Error(w,"وضعیت فعلی دستگاه نامعتبر است.",400);return}
		date,tm:=enforcedDateTime(s,r.FormValue("tarikhdarkhast"),r.FormValue("timedarkhast"))
		dup:=duplicateRecent(d,cod,desc,date)
		tx,e:=d.BeginTx(r.Context(),&sql.TxOptions{Isolation:sql.LevelSerializable});if e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return};defer tx.Rollback()
		n,e:=nextRequestIDTx(tx);if e!=nil{http.Error(w,"تولید شماره درخواست انجام نشد.",500);return}
		for i,x:=range workTypes{flags[i]=0;if r.FormValue("wt_"+x.Key)!=""{flags[i]=1};if x.Key=="tekrary"&&dup{flags[i]=1}}
		requester:=strings.TrimSpace(r.FormValue("darkhastkonande"));if s.Role!="admin"{requester=s.FullName;if requester==""{requester=s.Username}}
		var id int64
		e=tx.QueryRowContext(r.Context(),`INSERT INTO data(shomare_darkhast,etefaghi,pishgirane,asasy,tekrary,sayer,namdastgah,codedastgah,sharhenaghs,device_operational_status,darkhastkonande,tarikhdarkhast,timedarkhast,status,is_completed) OUTPUT INSERTED.id VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,'pending',0)`,n,flags[0],flags[1],flags[2],flags[3],flags[4],name,cod,desc,status,requester,date,tm).Scan(&id)
		if e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return}
		if e=tx.Commit();e!=nil{http.Error(w,"ثبت درخواست انجام نشد.",500);return}
		http.Redirect(w,r,"/requests/"+strconv.FormatInt(id,10),http.StatusSeeOther);return
	}
	rows,e:=d.QueryContext(r.Context(),"SELECT cod,name FROM dastgahjadid ORDER BY name");if e!=nil{http.Error(w,"device query failed",500);return};defer rows.Close();type D struct{Cod,Name string};ds:=[]D{};for rows.Next(){var x D;if rows.Scan(&x.Cod,&x.Name)==nil{ds=append(ds,x)}}
	web.Render(w,"request_form.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"NextID":nextRequestIDDirect(d),"Today":jalali.TodayString(),"Now":jalali.NowTimeString(),"CSRFToken":s.CSRFToken,"Devices":ds,"WorkTypes":workTypes,"Statuses":operationalStatuses})
}
func nextRequestIDDirect(d *sql.DB)int64{var n sql.NullInt64;if d.QueryRow("SELECT ISNULL(MAX(shomare_darkhast),0) FROM data").Scan(&n)!=nil{return 1};return n.Int64+1}

func(h RequestHandler)DeviceSearch(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create","repair.request_search"){http.Error(w,"forbidden",403);return};q:=norm(r.URL.Query().Get("q"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 20 cod,name FROM dastgahjadid ORDER BY name");if e!=nil{http.Error(w,"search failed",500);return};defer rows.Close();type D struct{Cod,Name string};out:=[]D{};for rows.Next(){var x D;if rows.Scan(&x.Cod,&x.Name)!=nil{continue};if q==""||strings.Contains(norm(x.Cod),q)||strings.Contains(norm(x.Name),q){out=append(out,x)}};w.Header().Set("Content-Type","application/json; charset=utf-8"); _=json.NewEncoder(w).Encode(out)}
func(h RequestHandler)DeviceHistory(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_create"){http.Error(w,"forbidden",403);return};cod:=strings.TrimSpace(r.URL.Query().Get("cod"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 20 codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,sharhekareanjamshode FROM data WHERE codedastgah=? ORDER BY id DESC",cod);if e!=nil{http.Error(w,"history failed",500);return};defer rows.Close();out:=[]map[string]any{};for rows.Next(){var c,n,dt,ds,work sql.NullString;if rows.Scan(&c,&n,&dt,&ds,&work)==nil{out=append(out,map[string]any{"codedastgah":c.String,"namdastgah":n.String,"tarikhdarkhast":dt.String,"sharhenaghs":ds.String,"sharhekareanjamshode":work.String})}};web.JSON(w,out)}

func(h RequestHandler)Search(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_search"){http.Error(w,"forbidden",403);return};q:=strings.TrimSpace(r.URL.Query().Get("q"));rows,e:=d.QueryContext(r.Context(),"SELECT TOP 100 id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,sharhenaghs,status FROM data WHERE CAST(shomare_darkhast AS NVARCHAR(50)) LIKE ? OR codedastgah LIKE ? OR namdastgah LIKE ? OR sharhenaghs LIKE ? ORDER BY id DESC","%"+q+"%","%"+q+"%","%"+q+"%","%"+q+"%");if e!=nil{http.Error(w,"search failed",500);return};defer rows.Close();type R struct{ID,Number int64;Code,Name,Date,Desc,Status string};rs:=[]R{};for rows.Next(){var x R;if rows.Scan(&x.ID,&x.Number,&x.Code,&x.Name,&x.Date,&x.Desc,&x.Status)==nil{rs=append(rs,x)}};web.Render(w,"request_search.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Rows":rs,"Query":q})}

func(h RequestHandler)Detail(w http.ResponseWriter,r *http.Request){d,s,e:=h.db(r);if e!=nil{http.Error(w,"company database unavailable",500);return};defer d.Close();if !allowed(s,"repair.request_search"){http.Error(w,"forbidden",403);return};idStr:=strings.TrimPrefix(r.URL.Path,"/requests/");idStr=strings.TrimSuffix(idStr,"/");id,e:=strconv.ParseInt(idStr,10,64);if e!=nil{http.NotFound(w,r);return};var x struct{ID,Number int64;Code,Name,Date,Time,Requester,Desc,Status,Operational,Work string};e=d.QueryRowContext(r.Context(),"SELECT id,shomare_darkhast,codedastgah,namdastgah,tarikhdarkhast,timedarkhast,darkhastkonande,sharhenaghs,status,device_operational_status,sharhekareanjamshode FROM data WHERE id=?",id).Scan(&x.ID,&x.Number,&x.Code,&x.Name,&x.Date,&x.Time,&x.Requester,&x.Desc,&x.Status,&x.Operational,&x.Work);if e!=nil{http.NotFound(w,r);return};web.Render(w,"request_detail.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Request":x})}
