package repair

import (
 "database/sql"
 "net/http"
 "strconv"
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
 stats:=map[string]int64{}
 queries:=map[string]string{
  "pending":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND (status IS NULL OR status='pending')",
  "in_progress":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND status='in_progress'",
  "completed":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1 AND (status='completed' OR is_completed=1)",
  "total":"SELECT COUNT(*) FROM data WHERE tarikhdarkhast LIKE @p1",
  "devices":"SELECT COUNT(*) FROM dastgahjadid",
 }
 for k,q:=range queries { var n int64; var err error; if k=="devices" { err=db.QueryRowContext(r.Context(),q).Scan(&n) } else { err=db.QueryRowContext(r.Context(),q,prefix).Scan(&n) }; if err!=nil {http.Error(w,"repair dashboard query failed: "+err.Error(),500);return};stats[k]=n }
 type Recent struct { ID int64; Number,Device,Name,Date,Status string }
 rows,err:=db.QueryContext(r.Context(),"SELECT TOP 8 id, shomare_darkhast, codedastgah, namdastgah, tarikhdarkhast, status FROM data WHERE tarikhdarkhast LIKE @p1 ORDER BY id DESC",prefix)
 if err!=nil {http.Error(w,"repair dashboard query failed: "+err.Error(),500);return};defer rows.Close()
 recent:=[]Recent{}
 for rows.Next(){var x Recent;var number sql.NullInt64;var device,name,date,status sql.NullString;if err:=rows.Scan(&x.ID,&number,&device,&name,&date,&status);err!=nil{http.Error(w,"repair dashboard row scan failed: "+err.Error(),500);return};if number.Valid{x.Number=strconv.FormatInt(number.Int64,10)};x.Device=device.String;x.Name=name.String;x.Date=date.String;x.Status=status.String;recent=append(recent,x)}
 web.Render(w,"dashboard.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Stats":stats,"Recent":recent,"Year":year})
}
