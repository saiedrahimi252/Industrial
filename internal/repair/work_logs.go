package repair

import (
 "net/http"
 "strings"

 "github.com/saiedrahimi252/industrial/internal/web"
)

func (h RequestHandler) ContractorWork(w http.ResponseWriter, r *http.Request) {
 d, s, err := h.db(r)
 if err != nil { http.Error(w, "company database unavailable", 500); return }
 if !allowed(s, "repair.contractors", "repair.request_search") { http.Error(w, "forbidden", 403); return }

 a := r.URL.Query()
 q := "SELECT m.kod_mojri,m.nam_mojri,m.tarikh,m.saat,m.kod_dastgah,d.shomare_darkhast,d.namdastgah FROM mojry m LEFT JOIN data d ON d.id=m.shomare_darkhast WHERE 1=1"
 p := []any{}
 if v := strings.TrimSpace(a.Get("from")); v != "" { q += " AND m.tarikh >= ?"; p = append(p, v) }
 if v := strings.TrimSpace(a.Get("to")); v != "" { q += " AND m.tarikh <= ?"; p = append(p, v) }
 q += " ORDER BY m.tarikh DESC,m.id DESC"
 rows, err := d.QueryContext(r.Context(), q, p...)
 if err != nil { http.Error(w, "contractor work query failed", 500); return }
 defer rows.Close()

 type Row struct { Code, Name, Date, Hours, Device, Request, DeviceName string }
 var out []Row
 totalHours := 0.0
 for rows.Next() {
  var x Row
  if rows.Scan(&x.Code, &x.Name, &x.Date, &x.Hours, &x.Device, &x.Request, &x.DeviceName) != nil { continue }
  if !containsFa(x.Name, a.Get("name")) || !containsFa(x.Device, a.Get("device")) || !containsFa(x.DeviceName, a.Get("device_name")) { continue }
  totalHours += parseLegacyHours(x.Hours)
  out = append(out, x)
 }
 if err := rows.Err(); err != nil { http.Error(w, "contractor work query failed", 500); return }
 web.Render(w, "contractor_work.html", map[string]any{
  "Rows": out, "Name": a.Get("name"), "Device": a.Get("device"),
  "DeviceName": a.Get("device_name"), "From": a.Get("from"), "To": a.Get("to"),
  "TotalHours": totalHours,
 })
}

func containsFa(value,filter string) bool { filter=strings.TrimSpace(filter); if filter=="" {return true}; return strings.Contains(strings.ToLower(value),strings.ToLower(filter)) }

func (h RequestHandler) ContractorWorkExport(w http.ResponseWriter, r *http.Request) {
 d, s, err := h.db(r)
 if err != nil { http.Error(w, "company database unavailable", 500); return }
 if !allowed(s, "repair.contractors", "repair.request_search") { http.Error(w, "forbidden", 403); return }

 a := r.URL.Query()
 q := "SELECT m.kod_mojri,m.nam_mojri,m.tarikh,m.saat,m.kod_dastgah,d.shomare_darkhast,d.namdastgah FROM mojry m LEFT JOIN data d ON d.id=m.shomare_darkhast WHERE 1=1"
 p := []any{}
 if v := strings.TrimSpace(a.Get("from")); v != "" { q += " AND m.tarikh >= ?"; p = append(p, v) }
 if v := strings.TrimSpace(a.Get("to")); v != "" { q += " AND m.tarikh <= ?"; p = append(p, v) }
 q += " ORDER BY m.tarikh DESC,m.id DESC"
 rows, err := d.QueryContext(r.Context(), q, p...)
 if err != nil { http.Error(w, "export query failed", 500); return }
 defer rows.Close()

 var data [][]string
 for rows.Next() {
  var c, n, dt, hours, dc, rn, dn string
  if rows.Scan(&c, &n, &dt, &hours, &dc, &rn, &dn) != nil { continue }
  if !containsFa(n, a.Get("name")) || !containsFa(dc, a.Get("device")) || !containsFa(dn, a.Get("device_name")) { continue }
  data = append(data, []string{c, n, rn, dt, hours, dc, dn})
 }
 if err := rows.Err(); err != nil { http.Error(w, "export query failed", 500); return }
 x, err := buildPassportXLSX([]string{"کد مجری", "نام مجری", "شماره درخواست", "تاریخ", "نفر ساعت", "کد دستگاه", "نام دستگاه"}, data)
 if err != nil { http.Error(w, "excel generation failed", 500); return }
 w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
 w.Header().Set("Content-Disposition", "attachment; filename=contractor_work.xlsx")
 _, _ = w.Write(x)
}

func (h RequestHandler) Consumables(w http.ResponseWriter,r *http.Request){
 d,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};if !allowed(s,"repair.materials","repair.request_search"){http.Error(w,"forbidden",403);return};a:=r.URL.Query();rows,err:=d.QueryContext(r.Context(),"SELECT mv.id,mv.code,mv.name,mv.qty,mv.vahed,mv.kod_dastgah,mv.tarikh,d.shomare_darkhast,d.namdastgah FROM mvademasrafi mv LEFT JOIN data d ON d.id=mv.shomare_darkhast ORDER BY mv.id DESC");if err!=nil{http.Error(w,"consumables query failed",500);return};defer rows.Close();type Row struct{ID,Code,Name,Qty,Unit,Device,Date,Request,DeviceName string};var out []Row
 for rows.Next(){var x Row;if rows.Scan(&x.ID,&x.Code,&x.Name,&x.Qty,&x.Unit,&x.Device,&x.Date,&x.Request,&x.DeviceName)!=nil{continue};if !containsFa(x.Device,a.Get("device"))||!containsFa(x.DeviceName,a.Get("device_name"))||!containsFa(x.Code,a.Get("goods")){continue};out=append(out,x)};web.Render(w,"consumables.html",map[string]any{"Rows":out,"Device":a.Get("device"),"DeviceName":a.Get("device_name"),"Goods":a.Get("goods")})
}

func (h RequestHandler) ConsumablesExport(w http.ResponseWriter,r *http.Request){
 d,s,err:=h.db(r);if err!=nil{http.Error(w,"company database unavailable",500);return};if !allowed(s,"repair.materials","repair.request_search"){http.Error(w,"forbidden",403);return};a:=r.URL.Query();rows,err:=d.QueryContext(r.Context(),"SELECT mv.id,mv.code,mv.name,mv.qty,mv.vahed,mv.kod_dastgah,mv.tarikh,d.shomare_darkhast,d.namdastgah FROM mvademasrafi mv LEFT JOIN data d ON d.id=mv.shomare_darkhast ORDER BY mv.id DESC");if err!=nil{http.Error(w,"consumables export query failed",500);return};defer rows.Close();var data [][]string
 for rows.Next(){var id,c,n,q,u,dc,dt,rn,dn string;if rows.Scan(&id,&c,&n,&q,&u,&dc,&dt,&rn,&dn)!=nil{continue};if !containsFa(dc,a.Get("device"))||!containsFa(dn,a.Get("device_name"))||!containsFa(c,a.Get("goods")){continue};data=append(data,[]string{id,c,n,q,u,rn,dc,dn,dt})};x,err:=buildPassportXLSX([]string{"ردیف","کد کالا","نام کالا","تعداد","واحد","شماره درخواست","کد دستگاه","نام دستگاه","تاریخ"},data);if err!=nil{http.Error(w,"excel generation failed",500);return};w.Header().Set("Content-Type","application/vnd.openxmlformats-officedocument.spreadsheetml.sheet");w.Header().Set("Content-Disposition","attachment; filename=consumables.xlsx");_,_=w.Write(x)
}
