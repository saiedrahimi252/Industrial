package repair

import (
 "database/sql"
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

type Handler struct { Config config.Config; Tenants tenant.Repository; Sessions *auth.SessionManager }

func (h Handler) db(r *http.Request) (*sql.DB, *auth.Session, error) {
 s, err := h.Sessions.Get(r)
 if err != nil || s.UserID == 0 || s.CompanyDB == "" { return nil,nil,http.ErrNoCookie }
 db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
 if err != nil { return nil,nil,err }
 return db,&s,nil
}

func (h Handler) Dashboard(w http.ResponseWriter,r *http.Request) {
 db,s,err:=h.db(r); if err!=nil {http.Error(w,"company database unavailable",500);return}; defer db.Close()
 year:=jalali.CurrentJalaliYear(); prefix:=strconv.Itoa(year)+"%"
 stats:=map[string]any{}
 queries:=map[string]string{
  "pending":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND (status IS NULL OR status='pending')",
  "in_progress":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND status='in_progress'",
  "completed":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND (status='completed' OR is_completed=1)",
  "total":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1",
  "devices":"SELECT COUNT(*) FROM dastgahjadid",
  "repeated":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND ISNULL(tekrary,0)=1",
  "months":"SELECT COUNT(DISTINCT LEFT(tarikhdarkhast,7)) FROM data WHERE tarikhdarkhast LIKE @p1 AND LEN(tarikhdarkhast)>=7",
 }
 for k,q:=range queries {
  var n int64
  var err error
  if k=="devices" { err=db.QueryRowContext(r.Context(),q).Scan(&n) } else { err=db.QueryRowContext(r.Context(),q,prefix).Scan(&n) }
  if err!=nil {http.Error(w,"repair dashboard query failed: "+err.Error(),500);return}
  stats[k]=n
 }

 var downtime float64
 rows,err:=db.QueryContext(r.Context(),"SELECT tarikhstart,timestart,tarikhend,timeEnd FROM data WHERE tarikhdarkhast LIKE @p1 AND tarikhstart IS NOT NULL AND timestart IS NOT NULL AND tarikhend IS NOT NULL AND timeEnd IS NOT NULL",prefix)
 if err!=nil {http.Error(w,"repair dashboard query failed: "+err.Error(),500);return}
 for rows.Next(){
  var sd,st,ed,et sql.NullString
  if rows.Scan(&sd,&st,&ed,&et)!=nil {continue}
  start,ok1:=dashboardJalaliDateTime(sd.String,st.String)
  end,ok2:=dashboardJalaliDateTime(ed.String,et.String)
  if ok1&&ok2&&end.After(start) {downtime += end.Sub(start).Hours()}
 }
 rows.Close()
 stats["downtime_hours"]=float64(int64(downtime*100))/100

 type Recent struct { ID int64; Number,Device,Name,Date,Status string }
 rows,err=db.QueryContext(r.Context(),"SELECT TOP 8 id, shomare_darkhast, codedastgah, namdastgah, tarikhdarkhast, status FROM data WHERE tarikhdarkhast LIKE @p1 ORDER BY id DESC",prefix)
 if err!=nil {http.Error(w,"repair dashboard query failed: "+err.Error(),500);return};defer rows.Close()
 recent:=[]Recent{}
 for rows.Next(){var x Recent;var number sql.NullInt64;var device,name,date,status sql.NullString;if err:=rows.Scan(&x.ID,&number,&device,&name,&date,&status);err!=nil{http.Error(w,"repair dashboard row scan failed: "+err.Error(),500);return};if number.Valid{x.Number=strconv.FormatInt(number.Int64,10)};x.Device=device.String;x.Name=name.String;x.Date=date.String;x.Status=status.String;recent=append(recent,x)}
 web.Render(w,"dashboard.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Stats":stats,"Recent":recent,"Year":year})
}

func dashboardJalaliDateTime(dateStr,timeStr string)(time.Time,bool){
 y,m,d,ok:=dashboardParseJalali(dateStr); if !ok{return time.Time{},false}
 parts:=strings.Split(strings.TrimSpace(timeStr),":"); if len(parts)<2{return time.Time{},false}
 hh,e1:=strconv.Atoi(parts[0]); mm,e2:=strconv.Atoi(parts[1]); ss:=0
 if len(parts)>2 {ss,_=strconv.Atoi(parts[2])}
 if e1!=nil||e2!=nil||hh<0||hh>23||mm<0||mm>59||ss<0||ss>59{return time.Time{},false}
 gy,gm,gd:=jalali.JalaliToGregorian(y,m,d)
 return time.Date(gy,time.Month(gm),gd,hh,mm,ss,0,time.Local),true
}

func dashboardParseJalali(v string)(int,int,int,bool){
 p:=strings.Split(strings.TrimSpace(v),"/"); if len(p)!=3{return 0,0,0,false}
 y,e1:=strconv.Atoi(p[0]);m,e2:=strconv.Atoi(p[1]);d,e3:=strconv.Atoi(p[2])
 if e1!=nil||e2!=nil||e3!=nil||m<1||m>12||d<1||d>31{return 0,0,0,false}
 return y,m,d,true
}
