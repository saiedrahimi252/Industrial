package tenant

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
)

func (h HTTPHandler) MasterEnterCompany(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", 302)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("company_id"), 10, 64)
	c, err := h.Repo.GetCompany(r.Context(), id)
	if err != nil || !h.Repo.Allowed(c, time.Now()) {
		http.Error(w, "company unavailable", 400)
		return
	}
	companyDB, err := h.Repo.ConfiguredCompanyDB(r.Context(), c.DBName)
	if err != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	defer companyDB.Close()
	var uid int64
	var username, fullName, role string
	var active int
	err = companyDB.QueryRowContext(r.Context(), "SELECT TOP 1 id,username,ISNULL(full_name,''),role,is_active FROM users WHERE role='admin' AND is_active=1 ORDER BY id").Scan(&uid, &username, &fullName, &role, &active)
	if err != nil {
		http.Error(w, "active company admin not found", 400)
		return
	}
	csrf, _ := auth.NewCSRFToken()
	masterUserID := s.UserID
	masterUsername := s.Username
	masterFullName := s.FullName
	s.MasterUserID = masterUserID
	s.MasterUsername = masterUsername
	s.MasterFullName = masterFullName
	s.CompanyID = c.ID
	s.CompanyDB = c.DBName
	s.CompanyName = c.Name
	s.UserID = uid
	s.Username = username
	s.FullName = fullName
	s.Role = role
	s.CSRFToken = csrf
	s.AppSection = "repair"
	s.MasterImpersonation = true
	// Master impersonation is explicitly read-only and must remain identifiable in session state.
	s.Permissions = nil
	s.PermissionModes = map[string]string{}
	s.ExpiresAt = time.Now().Add(auth.SessionMaxAge)
	_ = h.Repo.RecordMasterAccess(r.Context(), masterUserID, c.ID, c.Name, r.RemoteAddr)
	if err := h.Sessions.Set(w, s); err != nil {
		http.Error(w, "session error", 500)
		return
	}
	http.Redirect(w, r, "/", 302)
}

func (h HTTPHandler) MasterReturn(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || !s.MasterImpersonation || s.MasterUserID <= 0 {
		http.Redirect(w, r, "/select-company", 302)
		return
	}
	csrf, _ := auth.NewCSRFToken()
	if err := h.Sessions.Set(w, auth.Session{UserID: s.MasterUserID, Username: s.MasterUsername, FullName: s.MasterFullName, Role: "master", CSRFToken: csrf, MasterImpersonation: false, MasterUserID: 0, MasterUsername: "", MasterFullName: ""}); err != nil {
		http.Error(w, "session error", 500)
		return
	}
	http.Redirect(w, r, "/master/companies", 302)
}

func (h HTTPHandler) MasterCompanyUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s, err := h.Sessions.Get(r)
	if err != nil || s.Role != "master" {
		http.Redirect(w, r, "/master/login", http.StatusSeeOther)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("company_id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "شناسه شرکت نامعتبر است.", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	plan := strings.TrimSpace(r.FormValue("plan_code"))
	active := r.FormValue("is_active") == "1"
	expiry := strings.TrimSpace(r.FormValue("expires_at"))
	var ep *string
	if expiry != "" {
		ep = &expiry
	}
	if err := h.Repo.UpdateCompany(r.Context(), id, name, plan, active, ep); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/master/companies", http.StatusSeeOther)
}
