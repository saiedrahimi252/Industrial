package repair

import (
 "net/http"
 "strings"
)

func (h RequestHandler) ContractorWork(w http.ResponseWriter, r *http.Request) {
 d,s,err:=h.db(r); if err!=nil { http.Error(w,"company database unavailable",500); return }; defer d.Close()
 if !allowed(s,"repair.contractors","repair.request_search") { http.Error(w,"forbidden",403); return }
 a:=r.URL.Query(); q:="SELECT m.kod_mojri,m.nam_mojri,m.tarikh,m.saat,m.kod_dastgah,d.shomare_darkhast,d.namdastgah FROM mojry m LEFT JOIN data d ON d.id=m.shomare_darkhast WHERE 1=1"; p:=[]any{}
 if v:=strings.TrimSpace(a.Get("from"));v!="" { q+=" AND m.tarikh >= ?"; p=append(p,v) }; if v:=strings.TrimSpace(a.Get("to"));v!="" { q+=" AND m.tarikh <= ?"; p=append(p,v) }; q+=" ORDER BY m.tarikh DESC,m.id DESC"
 rows,err:=d.QueryContext(r.Context(),q,p...); if err!=nil { http.Error(w,"contractor work query failed",500); return }; defer rows.Close()
 type Row struct{Code,Name,Date,Hours,Device,Request,DeviceName string}; var out []Row
 for rows.Next(){var x Row; if rows.Scan(&x.Code,&x.Name,&x.Date,&x.Hours,&x.Device,&x.Request,&x.DeviceName)!=nil{continue}; if !containsFa(x.Name,a.Get("name"))||!containsFa(x.Device,a.Get("device"))||!containsFa(x.DeviceName,a.Get("device_name")){continue}; out=append(out,x)}
 web.Render(w,"contractor_work.html",map[string]any{"Rows":out,"Name":a.Get("name"),"Device":a.Get("device"),"DeviceName":a.Get("device_name"),"From":a.Get("from"),"To":a.Get("to")})
}

func containsFa(value,filter string) bool { filter=strings.TrimSpace(filter); if filter=="" {return true}; return strings.Contains(strings.ToLower(value),strings.ToLower(filter)) }
