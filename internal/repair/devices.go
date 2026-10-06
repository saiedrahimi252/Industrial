package repair

import (
 "database/sql"
 "net/http"
 "strings"
 "strconv"
 "time"
 "github.com/saiedrahimi252/game/internal/auth"
 "github.com/saiedrahimi252/game/internal/config"
 "github.com/saiedrahimi252/game/internal/tenant"
 "github.com/saiedrahimi252/game/internal/web"
)

type DeviceHandler struct { Config config.Config; Tenants tenant.Repository; Sessions *auth.SessionManager }

func (h DeviceHandler) db(r *http.Request)(*sql.DB,*auth.Session,error){
 s,err:=h.Sessions.Get(r); if err!=nil||s.UserID==0||s.CompanyDB=="" {return nil,nil,http.ErrNoCookie}
 db,err:=h.Tenants.ConfiguredCompanyDB(r.Context(),s.CompanyDB); if err!=nil{return nil,nil,err}; return db,&s,nil
}
func (h DeviceHandler) Devices(w http.ResponseWriter,r *http.Request){
 db,s,err:=h.db(r); if err!=nil {http.Error(w,"company database unavailable",500);return}; defer db.Close()
 if r.Method=="POST" {
  cod:=strings.TrimSpace(r.FormValue("cod")); name:=strings.TrimSpace(r.FormValue("name")); original:=strings.TrimSpace(r.FormValue("original_cod"))
  parseFloat:=func(k string) any { v:=strings.TrimSpace(r.FormValue(k)); if v=="" { return nil }; x,e:=strconv.ParseFloat(v,64); if e!=nil { return nil }; return x }
  targetFailure,targetAccepted,targetDown,targetDownAccepted:=parseFloat("hadaftedadkharabi"),parseFloat("pazireshtedadkharabi"),parseFloat("hadafzamantavaghof"),parseFloat("pazireshzamantavaghof")
  if cod==""||name=="" {http.Error(w,"code and name are required",400);return}
  if original!=""&&original!=cod {http.Error(w,"device code cannot be changed",400);return}
  ctx:=r.Context()
  if original!="" {
   if _,err:=db.ExecContext(ctx,"UPDATE dastgahjadid SET name=?,hadaftedadkharabi=?,pazireshtedadkharabi=?,hadafzamantavaghof=?,pazireshzamantavaghof=? WHERE cod=?",name,targetFailure,targetAccepted,targetDown,targetDownAccepted,original);err!=nil{http.Error(w,"device update failed",500);return}
  } else {
   var exists int
   if err:=db.QueryRowContext(ctx,"SELECT COUNT(1) FROM dastgahjadid WHERE cod=?",cod).Scan(&exists);err!=nil{http.Error(w,"device lookup failed",500);return}
   if exists>0 {http.Error(w,"device code already exists",409);return}
   if _,err:=db.ExecContext(ctx,"INSERT INTO dastgahjadid(cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof) VALUES(?,?,?,?,?,?)",cod,name,targetFailure,targetAccepted,targetDown,targetDownAccepted);err!=nil{http.Error(w,"device creation failed",500);return}
  }
  if _,err:=db.ExecContext(ctx,"IF NOT EXISTS (SELECT 1 FROM machine_passport WHERE device_cod=?) INSERT INTO machine_passport(device_cod,device_name,source_name,source_cod,updated_at) VALUES(?,?,?,?,?)",cod,cod,name,name,cod,time.Now().UTC());err!=nil{http.Error(w,"passport update failed",500);return}
  http.Redirect(w,r,"/devices",http.StatusSeeOther); return
 }
 rows,err:=db.QueryContext(r.Context(),"SELECT cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid ORDER BY cod"); if err!=nil{http.Error(w,"device query failed",500);return};defer rows.Close()
 type Device struct{Cod,Name string; TargetFailure,AcceptedFailure,TargetDown,AcceptedDown sql.NullFloat64}; devices:=[]Device{}
 for rows.Next(){var d Device;if err:=rows.Scan(&d.Cod,&d.Name,&d.TargetFailure,&d.AcceptedFailure,&d.TargetDown,&d.AcceptedDown);err!=nil{http.Error(w,"device query failed",500);return};devices=append(devices,d)}
 edit:=strings.TrimSpace(r.URL.Query().Get("edit")); var current Device
 if edit!="" {for _,d:=range devices{if d.Cod==edit{current=d;break}}}
 web.Render(w,"devices.html",map[string]any{"CompanyName":s.CompanyName,"FullName":s.FullName,"Devices":devices,"Edit":current,"Editing":edit!=""&&current.Cod!=""})
}

func (h DeviceHandler) Delete(w http.ResponseWriter,r *http.Request){
 db,_,err:=h.db(r); if err!=nil {http.Error(w,"company database unavailable",500);return}; defer db.Close()
 cod:=strings.TrimSpace(strings.TrimPrefix(r.URL.Path,"/devices/")); cod=strings.TrimSuffix(cod,"/delete")
 if cod=="" {http.Error(w,"device code required",400);return}
 if _,err:=db.ExecContext(r.Context(),"DELETE FROM dastgahjadid WHERE cod=?",cod);err!=nil{http.Error(w,"device deletion failed",500);return}
 _,_=db.ExecContext(r.Context(),"DELETE FROM machine_passport WHERE device_cod=?",cod); _,_=db.ExecContext(r.Context(),"DELETE FROM machine_product_usage WHERE device_cod=?",cod)
 http.Redirect(w,r,"/devices",http.StatusSeeOther)
}

func (h DeviceHandler) Profile(w http.ResponseWriter,r *http.Request){
 db,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};defer db.Close()
 cod:=strings.TrimPrefix(r.URL.Path,"/devices/");cod=strings.TrimSuffix(cod,"/profile")
 var d struct{Cod,Name string;TargetFailure,AcceptedFailure,TargetDown,AcceptedDown sql.NullFloat64}
 err=db.QueryRowContext(r.Context(),"SELECT cod,name,hadaftedadkharabi,pazireshtedadkharabi,hadafzamantavaghof,pazireshzamantavaghof FROM dastgahjadid WHERE cod=?",cod).Scan(&d.Cod,&d.Name,&d.TargetFailure,&d.AcceptedFailure,&d.TargetDown,&d.AcceptedDown)
 if err!=nil{http.NotFound(w,r);return}
 var p map[string]any=map[string]any{}
 rows,err:=db.QueryContext(r.Context(),"SELECT manufacturer_country,manufacturer_company,useful_life,manufacture_date,serial_number,commissioning_date,purchase_condition,technical_info,energy_consumption,other_energy,cooling_system,dimensions_length,dimensions_width,dimensions_height,accessories,operation_description,notes FROM machine_passport WHERE device_cod=?",cod)
 if err==nil {defer rows.Close();if rows.Next(){var v [17]sql.NullString;_ = rows.Scan(&v[0],&v[1],&v[2],&v[3],&v[4],&v[5],&v[6],&v[7],&v[8],&v[9],&v[10],&v[11],&v[12],&v[13],&v[14],&v[15],&v[16]);keys:=[]string{"manufacturer_country","manufacturer_company","useful_life","manufacture_date","serial_number","commissioning_date","purchase_condition","technical_info","energy_consumption","other_energy","cooling_system","dimensions_length","dimensions_width","dimensions_height","accessories","operation_description","notes"};for i,k:=range keys{p[k]=v[i].String}}}
 web.Render(w,"device_profile.html",map[string]any{"CompanyName":s.CompanyName,"Device":d,"Passport":p})
}
