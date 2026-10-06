package repair

import (
 "database/sql"
 "net/http"
 "strings"
 "time"
 "github.com/saiedrahimi252/game/internal/auth"
 "github.com/saiedrahimi252/game/internal/config"
 "github.com/saiedrahimi252/game/internal/tenant"
 "github.com/saiedrahimi252/game/internal/web"
)

type DeviceHandler struct { Config config.Config; Tenants tenant.Repository; Sessions *auth.SessionManager }

func (h DeviceHandler) db(r *http.Request)(*sql.DB,*auth.Session,error){
 s,err:=h.Sessions.Get(r); if err!=nil||s.UserID==0||s.CompanyDB=="" {return nil,nil,http.ErrNoCookie}
 db,err:=h.Tenants.ConfiguredCompanyDB(r.Context(),s.CompanyDB); if err!=nil{return nil,nil,err}; return db,s,nil
}
func (h DeviceHandler) Devices(w http.ResponseWriter,r *http.Request){
 db,s,err:=h.db(r); if err!=nil {http.Error(w,"company database unavailable",500);return}; defer db.Close()
 if r.Method=="POST" {
  cod:=strings.TrimSpace(r.FormValue("cod")); name:=strings.TrimSpace(r.FormValue("name")); original:=strings.TrimSpace(r.FormValue("original_cod"))
  if cod==""||name=="" {http.Error(w,"code and name are required",400);return}
  if original!=""&&original!=cod {http.Error(w,"device code cannot be changed",400);return}
  ctx:=r.Context()
  if original!="" {
   if _,err:=db.ExecContext(ctx,"UPDATE dastgahjadid SET name=? WHERE cod=?",name,original);err!=nil{http.Error(w,"device update failed",500);return}
  } else {
   var exists int
   if err:=db.QueryRowContext(ctx,"SELECT COUNT(1) FROM dastgahjadid WHERE cod=?",cod).Scan(&exists);err!=nil{http.Error(w,"device lookup failed",500);return}
   if exists>0 {http.Error(w,"device code already exists",409);return}
   if _,err:=db.ExecContext(ctx,"INSERT INTO dastgahjadid(cod,name) VALUES(?,?)",cod,name);err!=nil{http.Error(w,"device creation failed",500);return}
  }
  if _,err:=db.ExecContext(ctx,"IF NOT EXISTS (SELECT 1 FROM machine_passport WHERE device_cod=?) INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,updated_at) VALUES(?,?,?,?,?)",cod,cod,name,name,cod,time.Now().UTC());err!=nil{http.Error(w,"passport update failed",500);return}
  http.Redirect(w,r,"/devices",http.StatusSeeOther); return
 }
 rows,err:=db.QueryContext(r.Context(),"SELECT cod,name FROM dastgahjadid ORDER BY cod"); if err!=nil{http.Error(w,"device query failed",500);return};defer rows.Close()
 type Device struct{Cod,Name string}; devices:=[]Device{}
 for rows.Next(){var d Device;if err:=rows.Scan(&d.Cod,&d.Name);err!=nil{http.Error(w,"device query failed",500);return};devices=append(devices,d)}
 edit:=strings.TrimSpace(r.URL.Query().Get("edit")); var current Device
 if edit!="" {for _,d:=range devices{if d.Cod==edit{current=d;break}}}
 web.Render(w,"devices.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Devices":devices,"Edit":current,"Editing":edit!=""&&current.Cod!=""})
}
