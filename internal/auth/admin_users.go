package auth

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/web"
)

func postedPermissionMode(r *http.Request, permission string) string {
	mode := r.FormValue("permission_mode_" + strings.ReplaceAll(permission, ".", "_"))
	if mode == "" {
		// Accept the current template's dotted field name as well as Repair's underscore form.
		mode = r.FormValue("permission_mode_" + permission)
	}
	if mode != "view" {
		return "write"
	}
	return mode
}

type AdminUserView struct {
	User            User
	PersonnelCode   string
	Permissions     map[string]bool
	PermissionModes map[string]string
}

type AdminProductionEmployeeView struct {
	ProductionEmployee
}

func (h HTTPHandler) AdminUsers(w http.ResponseWriter, r *http.Request) {
	s, ok := SessionFromContext(r.Context())
	if !ok || s.UserID == 0 || s.Role != "admin" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		users, err := h.Service.Repo.ListUsers(r.Context())
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		views := make([]AdminUserView, 0, len(users))
		for _, u := range users {
			v := AdminUserView{User: u, Permissions: map[string]bool{}, PermissionModes: map[string]string{}}
			_ = h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT TOP 1 ISNULL(personnel_code,'') FROM production_employees WHERE user_id=@p1 ORDER BY id", u.ID).Scan(&v.PersonnelCode)
			perms, err := h.Service.Repo.Permissions(r.Context(), u.ID)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			for _, p := range perms {
				v.Permissions[p] = true
			}
			modes, err := h.Service.Repo.PermissionModes(r.Context(), u.ID)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			v.PermissionModes = modes
			views = append(views, v)
		}
		employees, err := h.Service.Repo.ListProductionEmployees(r.Context(), true)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		web.Render(w, "admin_users.html", map[string]any{"Users": views, "ProductionEmployees": employees, "CSRF": s.CSRFToken, "CurrentUserID": s.UserID, "PermissionGroups": PermissionGroups})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	action := r.FormValue("action")
	switch action {
	case "create":
		username := strings.TrimSpace(r.FormValue("username"))
		password := r.FormValue("password")
		fullName := strings.TrimSpace(r.FormValue("full_name"))
		role := strings.TrimSpace(r.FormValue("role"))
		if role == "" {
			role = "user"
		}
		if role != "admin" && role != "user" {
			http.Error(w, "invalid role", 400)
			return
		}
		if username == "" {
			http.Error(w, "username is required", 400)
			return
		}
		if len(password) < 8 {
			http.Error(w, "password must be at least 8 characters", 400)
			return
		}
		var duplicate int
		if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE username=@p1", username).Scan(&duplicate); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if duplicate > 0 {
			http.Error(w, "username already exists", 400)
			return
		}
		if role == "admin" {
			var admins int
			if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE role='admin'").Scan(&admins); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if admins > 0 {
				http.Error(w, "only one admin is allowed", 400)
				return
			}
		}
		selected := map[string]string{}
		for _, p := range r.Form["permissions[]"] {
			if _, ok := PermissionLabel(p); !ok {
				continue
			}
			mode := postedPermissionMode(r, p)
			selected[p] = mode
		}
		if role == "admin" {
			for _, p := range AllPermissions() {
				selected[p] = "write"
			}
		}
		prod := role == "admin"
		for p := range selected {
			if strings.HasPrefix(p, "production.") {
				prod = true
				break
			}
		}
		personnelCode := strings.TrimSpace(r.FormValue("personnel_code"))
		needsEmployeeRecord := (role != "admin" && (prod || selected["repair.work_hours_report"] != "")) || personnelCode != ""
		if needsEmployeeRecord {
			if personnelCode == "" && role != "admin" {
				http.Error(w, "personnel code is required for production or maintenance work-report access", 400)
				return
			}
			if personnelCode != "" && personnelCode == username {
				http.Error(w, "personnel code must differ from username", 400)
				return
			}
			var linked int
			if personnelCode != "" {
				if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM production_employees WHERE personnel_code=@p1 AND user_id IS NOT NULL", personnelCode).Scan(&linked); err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				if linked > 0 {
					http.Error(w, "personnel code already linked", 400)
					return
				}
			}
		}
		if h.UserLimit != nil {
			var n int
			if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users").Scan(&n); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if n >= *h.UserLimit {
				http.Error(w, "user limit reached", 400)
				return
			}
		}
		hash, err := HashPassword(password)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		tx, err := h.Service.Repo.DB.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer tx.Rollback()
		var id int64
		err = tx.QueryRowContext(r.Context(), "INSERT INTO users(username,password_hash,full_name,role,production_access) OUTPUT INSERTED.id VALUES(@p1,@p2,@p3,@p4,@p5)", username, hash, fullName, role, prod).Scan(&id)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		for p, mode := range selected {
			if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_permissions(user_id,permission_key) VALUES(@p1,@p2)", id, p); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_permission_modes(user_id,permission_key,access_mode) VALUES(@p1,@p2,@p3)", id, p, mode); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
		if needsEmployeeRecord {
			employeeName := fullName
			if employeeName == "" {
				employeeName = username
			}
			var employeeID int64
			err = tx.QueryRowContext(r.Context(), "SELECT TOP 1 id FROM production_employees WHERE personnel_code=@p1 AND user_id IS NULL", personnelCode).Scan(&employeeID)
			if err == sql.ErrNoRows {
				_, err = tx.ExecContext(r.Context(), "INSERT INTO production_employees(personnel_code,full_name,is_active,user_id) VALUES(@p1,@p2,1,@p3)", personnelCode, employeeName, id)
			} else if err == nil {
				_, err = tx.ExecContext(r.Context(), "UPDATE production_employees SET full_name=@p1,is_active=1,user_id=@p2 WHERE id=@p3", employeeName, id, employeeID)
			}
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
		if err = tx.Commit(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "toggle":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		if id == s.UserID {
			http.Error(w, "cannot disable yourself", 400)
			return
		}
		var active bool
		if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT ISNULL(is_active,1) FROM users WHERE id=@p1", id).Scan(&active); err != nil {
			http.Error(w, "user not found", 404)
			return
		}
		if err := h.Service.Repo.AdminUnlockUser(r.Context(), id, !active); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "production_access":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		if id == s.UserID {
			http.Error(w, "cannot change your own production access", 400)
			return
		}
		enable := r.FormValue("enabled") == "1"
		perms, err := h.Service.Repo.Permissions(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		permMap := map[string]string{}
		for _, p := range perms {
			permMap[p] = "write"
		}
		if enable {
			permMap["production.dashboard"] = "write"
		} else {
			for p := range permMap {
				if strings.HasPrefix(p, "production.") {
					delete(permMap, p)
				}
			}
		}
		if err := h.Service.Repo.SetUserPermissions(r.Context(), id, permMap); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if _, err := h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET production_access=@p1,session_version=ISNULL(session_version,0)+1 WHERE id=@p2", enable, id); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "role":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		role := strings.TrimSpace(r.FormValue("role"))
		if role != "admin" && role != "user" {
			http.Error(w, "invalid role", 400)
			return
		}
		if id == s.UserID && role != "admin" {
			http.Error(w, "cannot demote yourself", 400)
			return
		}
		if role == "admin" {
			var n int
			if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE role='admin' AND id<>@p1", id).Scan(&n); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if n > 0 {
				http.Error(w, "only one admin is allowed", 400)
				return
			}
			perms := map[string]string{}
			for _, p := range AllPermissions() {
				perms[p] = "write"
			}
			if err := h.Service.Repo.SetUserPermissions(r.Context(), id, perms); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if _, err := h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET role='admin',production_access=1,session_version=ISNULL(session_version,0)+1 WHERE id=@p1", id); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		} else {
			if _, err := h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET role='user',production_access=CASE WHEN EXISTS(SELECT 1 FROM user_permissions WHERE user_id=@p1 AND permission_key LIKE 'production.%') THEN 1 ELSE 0 END,session_version=ISNULL(session_version,0)+1 WHERE id=@p1", id); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
	case "reset":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		pw := r.FormValue("password")
		if len(pw) < 8 {
			http.Error(w, "password must be at least 8 characters", 400)
			return
		}
		hash, err := HashPassword(pw)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		_, err = h.Service.Repo.DB.ExecContext(r.Context(), "UPDATE users SET password_hash=@p1,session_version=ISNULL(session_version,0)+1 WHERE id=@p2", hash, id)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "delete":
		id, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
		if id == s.UserID {
			http.Error(w, "cannot delete yourself", 400)
			return
		}
		tx, err := h.Service.Repo.DB.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if _, err = tx.ExecContext(r.Context(), "DELETE FROM user_permissions WHERE user_id=@p1", id); err == nil {
			_, err = tx.ExecContext(r.Context(), "DELETE FROM user_permission_modes WHERE user_id=@p1", id)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), "UPDATE production_employees SET user_id=NULL,is_active=0 WHERE user_id=@p1", id)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), "DELETE FROM users WHERE id=@p1", id)
		}
		if err != nil {
			_ = tx.Rollback()
			http.Error(w, err.Error(), 500)
			return
		}
		if err = tx.Commit(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	default:
		http.Error(w, "invalid action", 400)
		return
	}
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func (h HTTPHandler) EditUser(w http.ResponseWriter, r *http.Request, userID int64) {
	s, ok := SessionFromContext(r.Context())
	if !ok || s.UserID == 0 || s.Role != "admin" {
		http.Error(w, "forbidden", 403)
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	role := strings.TrimSpace(r.FormValue("role"))
	if role == "" {
		role = "user"
	}
	selected := map[string]string{}
	for _, p := range r.Form["permissions[]"] {
		if _, ok := PermissionLabel(p); !ok {
			continue
		}
		mode := postedPermissionMode(r, p)
		selected[p] = mode
	}
	if role == "admin" {
		selected = map[string]string{}
		for _, p := range AllPermissions() {
			selected[p] = "write"
		}
	}
	prod := role == "admin"
	for p := range selected {
		if strings.HasPrefix(p, "production.") {
			prod = true
			break
		}
	}
	personnel := strings.TrimSpace(r.FormValue("personnel_code"))
	if username == "" || (role != "admin" && role != "user") {
		http.Error(w, "invalid user data", 400)
		return
	}
	if userID == s.UserID && role != "admin" {
		http.Error(w, "cannot demote yourself", 400)
		return
	}
	if role == "admin" {
		var n int
		if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE role='admin' AND id<>@p1", userID).Scan(&n); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if n > 0 {
			http.Error(w, "only one admin is allowed", 400)
			return
		}
	}
	var n int
	if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE username=@p1 AND id<>@p2", username, userID).Scan(&n); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if n > 0 {
		http.Error(w, "username already exists", 400)
		return
	}
	needsEmployeeRecord := (role != "admin" && (prod || selected["repair.work_hours_report"] != "")) || personnel != ""
	if needsEmployeeRecord {
		if (personnel == "" && role != "admin") || (personnel != "" && personnel == username) {
			http.Error(w, "a valid personnel code is required for production or maintenance work-report access", 400)
			return
		}
		if personnel != "" {
			if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM production_employees WHERE personnel_code=@p1 AND user_id IS NOT NULL AND user_id<>@p2", personnel, userID).Scan(&n); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if n > 0 {
				http.Error(w, "personnel code already linked", 400)
				return
			}
		}
	}
	tx, err := h.Service.Repo.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), "UPDATE users SET username=@p1,full_name=@p2,role=@p3,production_access=@p4,session_version=ISNULL(session_version,0)+1 WHERE id=@p5", username, fullName, role, prod, userID); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM user_permissions WHERE user_id=@p1", userID); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM user_permission_modes WHERE user_id=@p1", userID); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	for p, mode := range selected {
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_permissions(user_id,permission_key) VALUES(@p1,@p2)", userID, p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_permission_modes(user_id,permission_key,access_mode) VALUES(@p1,@p2,@p3)", userID, p, mode); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	var empID sql.NullInt64
	_ = tx.QueryRowContext(r.Context(), "SELECT TOP 1 id FROM production_employees WHERE user_id=@p1", userID).Scan(&empID)
	if needsEmployeeRecord {
		if empID.Valid {
			_, err = tx.ExecContext(r.Context(), "UPDATE production_employees SET personnel_code=@p1,full_name=@p2,is_active=1 WHERE id=@p3", personnel, func() string {
				if fullName != "" {
					return fullName
				}
				return username
			}(), empID.Int64)
		} else {
			var existing int64
			err = tx.QueryRowContext(r.Context(), "SELECT TOP 1 id FROM production_employees WHERE personnel_code=@p1 AND user_id IS NULL", personnel).Scan(&existing)
			if err == sql.ErrNoRows {
				_, err = tx.ExecContext(r.Context(), "INSERT INTO production_employees(personnel_code,full_name,is_active,user_id) VALUES(@p1,@p2,1,@p3)", personnel, func() string {
					if fullName != "" {
						return fullName
					}
					return username
				}(), userID)
			} else if err == nil {
				_, err = tx.ExecContext(r.Context(), "UPDATE production_employees SET full_name=@p1,is_active=1,user_id=@p2 WHERE id=@p3", func() string {
					if fullName != "" {
						return fullName
					}
					return username
				}(), userID, existing)
			}
		}
	} else if empID.Valid && role != "admin" {
		_, err = tx.ExecContext(r.Context(), "UPDATE production_employees SET user_id=NULL,is_active=0 WHERE id=@p1", empID.Int64)
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if userID == s.UserID {
		s.Username, s.FullName, s.Role, s.ProductionAccess = username, fullName, role, prod
		if version, vErr := h.Service.Repo.CurrentSessionVersion(r.Context(), userID); vErr == nil {
			s.SessionVersion = version
		}
		s.Permissions = make([]string, 0, len(selected))
		s.PermissionModes = selected
		for p := range selected {
			s.Permissions = append(s.Permissions, p)
		}
		h.Service.Sessions.Set(w, *s)
	}
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func (h HTTPHandler) CreateUserForProductionEmployee(w http.ResponseWriter, r *http.Request, employeeID int64) {
	s, ok := SessionFromContext(r.Context())
	if !ok || s.UserID == 0 || s.Role != "admin" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	if username == "" || len(password) < 8 {
		http.Error(w, "username and password (min 8) are required", 400)
		return
	}
	if h.UserLimit != nil {
		var count int
		if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if count >= *h.UserLimit {
			http.Error(w, "user limit reached", 400)
			return
		}
	}
	var code, fullName string
	var linked sql.NullInt64
	if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT personnel_code,full_name,user_id FROM production_employees WHERE id=@p1", employeeID).Scan(&code, &fullName, &linked); err != nil {
		http.Error(w, "production employee not found", 404)
		return
	}
	if linked.Valid {
		http.Error(w, "production employee already linked", 400)
		return
	}
	var n int
	if err := h.Service.Repo.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE username=@p1", username).Scan(&n); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if n > 0 {
		http.Error(w, "username already exists", 400)
		return
	}
	hash, err := HashPassword(password)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	tx, err := h.Service.Repo.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback()
	var id int64
	if err = tx.QueryRowContext(r.Context(), "INSERT INTO users(username,password_hash,full_name,role,production_access) OUTPUT INSERTED.id VALUES(@p1,@p2,@p3,'user',1)", username, hash, fullName).Scan(&id); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	for _, p := range []string{"production.dashboard", "production.entries", "production.attendance"} {
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_permissions(user_id,permission_key) VALUES(@p1,@p2)", id, p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_permission_modes(user_id,permission_key,access_mode) VALUES(@p1,@p2,'write')", id, p); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), "UPDATE production_employees SET user_id=@p1,is_active=1 WHERE id=@p2", id, employeeID); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
}

func PermissionLabel(p string) (string, bool) {
	for _, g := range PermissionGroups {
		if label, ok := g[p]; ok {
			return label, true
		}
	}
	return "", false
}
