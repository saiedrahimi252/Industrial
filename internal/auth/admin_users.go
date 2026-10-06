package auth

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"context"

	"github.com/saiedrahimi252/game/internal/web"
)

func (h HTTPHandler) AdminUsers(w http.ResponseWriter, r *http.Request) {
	s, ok := SessionFromContext(r.Context())
	if !ok || s.UserID == 0 || s.Role != "admin" { http.Error(w,"forbidden",http.StatusForbidden); return }
	if r.Method == http.MethodGet {
		users, err := h.Service.Repo.ListUsers(r.Context()); if err != nil { http.Error(w,err.Error(),500); return }
		web.Render(w,"admin_users.html",map[string]any{"Users":users,"CSRF":s.CSRFToken,"PermissionGroups":PermissionGroups})
		return
	}
	if r.Method != http.MethodPost { http.Error(w,"method not allowed",405); return }
	action:=r.FormValue("action")
	switch action {
	case "create":
		username:=strings.TrimSpace(r.FormValue("username")); password:=r.FormValue("password"); fullName:=strings.TrimSpace(r.FormValue("full_name"))
		role:=strings.TrimSpace(r.FormValue("role")); if role=="" { role="user" }
		prod:=r.FormValue("production_access")=="1"
		if prod && role!="admin" && strings.TrimSpace(r.FormValue("personnel_code"))=="" { http.Error(w,"personnel code is required for production users",400); return }
		personnelCode:=strings.TrimSpace(r.FormValue("personnel_code"))
		if prod && role!="admin" && personnelCode==username { http.Error(w,"personnel code must differ from username",400); return }
		if prod && role!="admin" { var linked int; if err:=h.Service.Repo.DB.QueryRowContext(r.Context(),"SELECT COUNT(*) FROM production_employees WHERE personnel_code=@p1 AND user_id IS NOT NULL",personnelCode).Scan(&linked);err!=nil{http.Error(w,err.Error(),500);return}; if linked>0{http.Error(w,"personnel code already linked",400);return} }
		if h.UserLimit != nil { var n int; if err:=h.Service.Repo.DB.QueryRowContext(r.Context(),"SELECT COUNT(*) FROM users").Scan(&n); err!=nil { http.Error(w,err.Error(),500); return }; if n >= *h.UserLimit { http.Error(w,"user limit reached",400); return } }
		id,err:=h.Service.Repo.CreateUser(r.Context(),username,password,fullName,role,prod)
		if err==nil { 
			if prod && role!="admin" { _,err=h.Service.Repo.DB.ExecContext(r.Context(),"INSERT INTO production_employees(personnel_code,full_name,is_active,user_id) VALUES(@p1,@p2,1,@p3)",personnelCode,func()string{if fullName!=""{return fullName};return username}(),id) }
		}
		if err==nil { perms:=map[string]string{}; for _,p:=range r.Form["permissions[]"] { if _,ok:=PermissionLabel(p); !ok { continue }; mode:=r.FormValue("permission_mode_"+strings.ReplaceAll(p,".","_")); if mode!="view" { mode="write" }; perms[p]=mode }; if role=="admin"{for _,p:=range AllPermissions(){perms[p]="write"}}; err=h.Service.Repo.SetUserPermissions(r.Context(),id,perms) }
		if err!=nil { http.Error(w,err.Error(),400); return }
	case "toggle":
		id,_:=strconv.ParseInt(r.FormValue("user_id"),10,64); if id==s.UserID { http.Error(w,"cannot disable yourself",400);return }
		_,err:=h.Service.Repo.DB.ExecContext(r.Context(),"UPDATE users SET is_active=1-is_active WHERE id=@p1",id); if err!=nil{http.Error(w,err.Error(),500);return}
	case "production_access":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		if id == s.UserID { http.Error(w, "cannot change your own production access", 400); return }
		enable := r.FormValue("enabled") == "1"
		perms, err := h.Service.Repo.Permissions(r.Context(), id)
		if err != nil { http.Error(w, err.Error(), 500); return }
		if enable {
			perms["production.dashboard"] = "write"
			perms["production.entries"] = "write"
			perms["production.attendance"] = "write"
		} else {
			for p := range perms { if strings.HasPrefix(p, "production.") { delete(perms, p) } }
		}
		if err := h.Service.Repo.SetUserPermissions(r.Context(), id, perms); err != nil { http.Error(w, err.Error(), 500); return }
		if _, err := h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET production_access=@p1,session_version=ISNULL(session_version,0)+1 WHERE id=@p2", enable, id); err != nil { http.Error(w, err.Error(), 500); return }
	case "role":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		role := strings.TrimSpace(r.FormValue("role"))
		if role != "admin" && role != "user" { http.Error(w, "invalid role", 400); return }
		if id == s.UserID && role != "admin" { http.Error(w, "cannot demote yourself", 400); return }
		if role == "admin" {
			var n int
			if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE role='admin' AND id<>@p1", id).Scan(&n); err != nil { http.Error(w, err.Error(), 500); return }
			if n > 0 { http.Error(w, "only one admin is allowed", 400); return }
			perms := map[string]string{}; for _, p := range AllPermissions() { perms[p] = "write" }
			if err := h.Service.Repo.SetUserPermissions(r.Context(), id, perms); err != nil { http.Error(w, err.Error(), 500); return }
			if _, err := h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET role='admin',production_access=1,session_version=ISNULL(session_version,0)+1 WHERE id=@p1", id); err != nil { http.Error(w, err.Error(), 500); return }
		} else {
			if _, err := h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET role='user',production_access=CASE WHEN EXISTS(SELECT 1 FROM user_permissions WHERE user_id=@p1 AND permission LIKE 'production.%') THEN 1 ELSE 0 END,session_version=ISNULL(session_version,0)+1 WHERE id=@p1", id); err != nil { http.Error(w, err.Error(), 500); return }
		}
	case "reset":
		id,_:=strconv.ParseInt(r.FormValue("user_id"),10,64); pw:=r.FormValue("password"); if len(pw)<8{http.Error(w,"password must be at least 8 characters",400);return}
		hash,err:=HashPassword(pw);if err!=nil{http.Error(w,err.Error(),500);return};_,err=h.Service.Repo.DB.ExecContext(context.Background(),"UPDATE users SET password_hash=@p1,session_version=ISNULL(session_version,0)+1 WHERE id=@p2",hash,id);if err!=nil{http.Error(w,err.Error(),500);return}
	case "delete":
		id,_:=strconv.ParseInt(r.FormValue("user_id"),10,64);if id==s.UserID{http.Error(w,"cannot delete yourself",400);return}
		tx,err:=h.Service.Repo.DB.BeginTx(r.Context(),nil);if err!=nil{http.Error(w,err.Error(),500);return}
		if _,err=tx.ExecContext(r.Context(),"DELETE FROM user_permissions WHERE user_id=@p1",id);err==nil{_,err=tx.ExecContext(r.Context(),"DELETE FROM user_permission_modes WHERE user_id=@p1",id)};if err==nil{_,err=tx.ExecContext(r.Context(),"UPDATE production_employees SET user_id=NULL,is_active=0 WHERE user_id=@p1",id)};if err==nil{_,err=tx.ExecContext(r.Context(),"DELETE FROM users WHERE id=@p1",id)};if err!=nil{_ = tx.Rollback();http.Error(w,err.Error(),500);return};if err=tx.Commit();err!=nil{http.Error(w,err.Error(),500);return}
	default: http.Error(w,"invalid action",400); return
	}
	http.Redirect(w,r,"/admin/users",http.StatusSeeOther)
}

func PermissionLabel(p string) (string,bool) { for _,g:=range PermissionGroups { if label,ok:=g[p]; ok { return label,true } }; return "",false }
