package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/branding"
	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/database"
	"github.com/saiedrahimi252/industrial/internal/inventory"
	"github.com/saiedrahimi252/industrial/internal/repair"
	"github.com/saiedrahimi252/industrial/internal/speech"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

func main() {
	cfg := config.FromEnv()
	if cfg.SessionSecret == "" {
		log.Fatal("SESSION_SECRET is required")
	}
	pool := database.NewPool(cfg)
	defer pool.Close()
	// Optional warm-up of default database (non-fatal)
	if _, err := pool.Get(context.Background(), cfg.MSSQLDatabase); err != nil {
		log.Printf("database is not available at startup: %v", err)
	}

	secure := strings.EqualFold(getenv("SESSION_COOKIE_SECURE", "0"), "1")
	sessions, err := auth.NewSessionManager(cfg.SessionSecret, secure)
	if err != nil {
		log.Fatal(err)
	}

	tenantRepo := tenant.NewRepository(cfg, pool)
	masterInitCtx, cancelMasterInit := context.WithTimeout(context.Background(), 30*time.Second)
	if err := tenantRepo.EnsureMasterDatabase(masterInitCtx); err != nil {
		log.Printf("master database initialization will be retried on demand: %v", err)
	}
	cancelMasterInit()
	go repair.RunInspectionScheduleSync(context.Background(), tenantRepo)
	tenantHandler := tenant.HTTPHandler{Repo: tenantRepo, Sessions: sessions}

	mux := http.NewServeMux()
	mux.HandleFunc("/manifest.webmanifest", web.PWAAsset)
	mux.HandleFunc("/service-worker.js", web.PWAAsset)
	mux.HandleFunc("/pwa/", web.PWAAsset)
	logoHandler := branding.Handler{}
	mux.HandleFunc("/admin/company-logo", logoHandler.Settings)
	mux.HandleFunc("/company-logo", logoHandler.Logo)
	mux.HandleFunc("/api/my-permissions", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 {
			http.Error(w, "برای ادامه باید وارد سامانه شوید.", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(struct {
			Role        string   `json:"role"`
			Permissions []string `json:"permissions"`
		}{Role: s.Role, Permissions: s.Permissions})
	})
	mux.HandleFunc("/select-company", tenantHandler.SelectCompany)
	mux.HandleFunc("/setup", tenantHandler.MasterSetup)
	mux.HandleFunc("/master/setup", tenantHandler.MasterSetup)
	mux.HandleFunc("/master/login", tenantHandler.MasterLogin)
	mux.HandleFunc("/master/dashboard", tenantHandler.MasterDashboard)
	mux.HandleFunc("/master/backups", tenantHandler.MasterBackups)
	mux.HandleFunc("/master/users", tenantHandler.MasterUsers)
	mux.HandleFunc("/master/logout", tenantHandler.MasterLogout)
	mux.HandleFunc("/master/companies", tenantHandler.MasterCompanies)
	mux.HandleFunc("/master/companies/{company_id}/enter", tenantHandler.MasterEnterCompany)
	mux.HandleFunc("/master/companies/{company_id}/update", tenantHandler.MasterCompanyUpdate)
	mux.HandleFunc("/master/return", tenantHandler.MasterReturn)

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		s, _ := sessions.Get(r)
		if s.CompanyID == 0 {
			http.Redirect(w, r, "/select-company", 302)
			return
		}
		db, err := tenantRepo.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
		if err != nil {
			http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
			return
		}
		h := auth.HTTPHandler{Service: auth.Service{Repo: auth.Repository{DB: db}, Sessions: sessions}, Audit: auth.AuditRepository{DB: db}, Throttle: auth.NewLoginLimiter()}
		h.Login(w, r, s.CompanyID, s.CompanyDB, s.CompanyName)
	})
	mux.HandleFunc("/logout", func(w http.ResponseWriter, r *http.Request) {
		s, _ := sessions.Get(r)
		var audit auth.AuditRepository
		var repo auth.Repository
		if s.UserID > 0 && s.CompanyDB != "" {
			if db, err := tenantRepo.ConfiguredCompanyDB(r.Context(), s.CompanyDB); err == nil {
				audit = auth.AuditRepository{DB: db}
				repo = auth.Repository{DB: db}
			}
		}
		h := auth.HTTPHandler{Service: auth.Service{Sessions: sessions, Repo: repo}, Audit: audit}
		h.Logout(w, r)
	})
	mux.HandleFunc("/admin/users/edit/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "روش ارسال درخواست مجاز نیست.", 405)
			return
		}
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 || s.Role != "admin" {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
			return
		}
		id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/admin/users/edit/"), 10, 64)
		if err != nil {
			http.Error(w, "شناسه کاربر معتبر نیست.", 400)
			return
		}
		db, err := tenantRepo.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
		if err != nil {
			http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
			return
		} // pooled: do not close
		h := auth.HTTPHandler{Service: auth.Service{Repo: auth.Repository{DB: db}, Sessions: sessions}}
		h.EditUser(w, r, id)
	})
	mux.HandleFunc("/admin/users/production-employee/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
			return
		}
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 || s.Role != "admin" {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", http.StatusForbidden)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/admin/users/production-employee/"), "/")
		if len(parts) != 2 || parts[1] != "create" {
			http.NotFound(w, r)
			return
		}
		employeeID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			http.Error(w, "شناسه پرسنل معتبر نیست.", 400)
			return
		}
		db, err := tenantRepo.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
		if err != nil {
			http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
			return
		} // pooled: do not close
		h := auth.HTTPHandler{Service: auth.Service{Repo: auth.Repository{DB: db}, Sessions: sessions}}
		h.CreateUserForProductionEmployee(w, r, employeeID)
	})
	mux.HandleFunc("/admin/login-history", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 || s.Role != "admin" {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", http.StatusForbidden)
			return
		}
		db, err := tenantRepo.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
		if err != nil {
			http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
			return
		}
		auth.LoginHistory(w, r, auth.AuditRepository{DB: db})
	})
	mux.HandleFunc("/admin/users", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 || s.Role != "admin" {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", http.StatusForbidden)
			return
		}
		db, err := tenantRepo.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
		if err != nil {
			http.Error(w, "اتصال به پایگاه داده شرکت برقرار نشد.", 500)
			return
		}
		h := auth.HTTPHandler{Service: auth.Service{Repo: auth.Repository{DB: db}, Sessions: sessions}}
		h.AdminUsers(w, r)
	})
	mux.HandleFunc("/section-select", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 {
			http.Redirect(w, r, "/login", 302)
			return
		}
		next := auth.SafeNextURL(r.URL.Query().Get("next"), "/")
		section := r.URL.Query().Get("section")
		has := func(p string) bool {
			for _, v := range s.Permissions {
				if v == p {
					return true
				}
			}
			return false
		}
		canRepair := s.Role == "admin" || has("repair.dashboard") || has("repair.request_create") || has("repair.daily_inspection") || has("repair.preventive") || has("repair.devices") || has("repair.machine_passports") || has("repair.contractors") || has("repair.materials") || has("repair.tasks") || has("repair.work_hours_report") || has("attendance.register") || has("oil.manage") || has("oil.consume")
		canProduction := s.Role == "admin" || has("production.dashboard") || has("production.plans") || has("production.entries") || has("production.stops") || has("production.waste") || has("production.attendance") || has("production.control") || has("production.performance_quality") || has("production.oee") || has("production.planned_time") || has("production.work_calendar") || has("production.master_data") || has("production.import") || has("production.records")
		canWarehouse := s.Role == "admin" || has("warehouse.request_create") || has("warehouse.review") || has("warehouse.storekeeper_review") || has("warehouse.manager_decision")
		if section == "production" && !canProduction {
			http.Error(w, "شما مجوز ورود به بخش تولید را ندارید.", http.StatusForbidden)
			return
		}
		if section == "warehouse" && !canWarehouse {
			http.Error(w, "شما مجوز ورود به بخش انبار را ندارید.", http.StatusForbidden)
			return
		}
		if section == "repair" && !canRepair {
			http.Error(w, "شما مجوز ورود به بخش تعمیرات را ندارید.", http.StatusForbidden)
			return
		}
		if section == "repair" && next == "/" && !has("repair.dashboard") {
			if has("oil.manage") {
				next = "/oil-inventory"
			} else if has("oil.consume") {
				next = "/oil-consumption"
			} else if has("repair.work_hours_report") {
				next = "/reports/employee-hours"
			} else if has("attendance.register") {
				next = "/attendance"
			}
		}
		if section == "production" || section == "repair" || section == "warehouse" {
			s.AppSection = section
			if err := sessions.Set(w, s); err != nil {
				http.Error(w, "خطا در نشست کاربری رخ داد؛ دوباره وارد سامانه شوید.", 500)
				return
			}
			if section == "warehouse" {
				http.Redirect(w, r, "/warehouse/requests", http.StatusFound)
				return
			}
			if section == "production" && strings.HasPrefix(next, "/production") {
				http.Redirect(w, r, next, 302)
				return
			}
			if section == "production" {
				http.Redirect(w, r, "/production/dashboard", 302)
				return
			}
			http.Redirect(w, r, next, 302)
			return
		}
		web.Render(w, "section_select.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "Username": s.Username, "CanRepair": canRepair, "CanProduction": canProduction, "CanWarehouse": canWarehouse, "Next": next})
	})

	mux.Handle("/api/device-components", repair.ComponentHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions})
	mux.HandleFunc("/devices", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 {
			http.Redirect(w, r, "/login", 302)
			return
		}
		allowed := s.Role == "admin"
		if !allowed {
			for _, p := range s.Permissions {
				if p == "repair.devices" {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
			return
		}
		h := repair.DeviceHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.Devices(w, r)
	})
	mux.HandleFunc("/api/speech/transcribe", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
			return
		}
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 || s.MasterImpersonation {
			http.Error(w, "برای استفاده از تشخیص گفتار وارد سامانه شوید.", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
		pcm, err := io.ReadAll(r.Body)
		if err != nil || len(pcm) < 3200 || len(pcm)%2 != 0 {
			http.Error(w, "داده صوتی نامعتبر یا بیش از حد مجاز است.", http.StatusBadRequest)
			return
		}
		transcript, err := speech.RecognizePCM(pcm)
		if err != nil {
			log.Printf("offline speech recognition failed: %v", err)
			http.Error(w, "موتور تشخیص گفتار آماده نیست: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"text": transcript})
	})
	mux.HandleFunc("/requests/new", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.New(w, r)
	})
	legacy := repair.LegacyPageHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
	tasksHandler := repair.TaskHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/tasks", tasksHandler.ServeHTTP)
	mux.HandleFunc("/tasks/", tasksHandler.ServeHTTP)
	mux.HandleFunc("/requests/pending", legacy.Pending)
	mux.HandleFunc("/inspections/daily/new", legacy.DailyNew)
	mux.HandleFunc("/inspections/daily", legacy.DailyList)
	mux.HandleFunc("/inspections/daily/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSuffix(r.URL.Path, "/")
		if strings.HasSuffix(path, "/delete") {
			legacy.DailyDelete(w, r)
			return
		}
		if strings.HasSuffix(path, "/edit") {
			legacy.DailyEdit(w, r)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/inspections/preventive/new", legacy.PreventiveNew)
	mux.HandleFunc("/inspections/preventive/export", legacy.PreventiveExport)
	mux.HandleFunc("/inspections/preventive/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSuffix(r.URL.Path, "/")
		if strings.HasSuffix(path, "/delete") {
			legacy.PreventiveDelete(w, r)
			return
		}
		legacy.PreventiveRecord(w, r)
	})
	mux.HandleFunc("/inspections/preventive", legacy.PreventiveList)
	mux.HandleFunc("/reports/hours/export", legacy.ReportsHoursExport)
	mux.HandleFunc("/reports/hours", legacy.ReportsHours)
	workHoursHandler := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/reports/employee-hours/export", workHoursHandler.EmployeeHoursExport)
	mux.HandleFunc("/reports/employee-hours", workHoursHandler.EmployeeHours)
	workRulesHandler := repair.WorkRulesHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/admin/work-rules", workRulesHandler.ServeHTTP)

	attendanceOvertimeHandler := repair.AttendanceOvertimeHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/reports/attendance-overtime", attendanceOvertimeHandler.ServeHTTP)
	mux.HandleFunc("/reports/attendance-overtime/export", attendanceOvertimeHandler.ServeHTTP)

	attendanceHandler := repair.AttendanceHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/attendance", attendanceHandler.ServeHTTP)
	mux.HandleFunc("/attendance/", attendanceHandler.ServeHTTP)

	feedbackHandler := repair.FeedbackHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/feedback", feedbackHandler.ServeHTTP)

	keyEquipment := repair.KeyEquipmentHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/key-equipment", keyEquipment.ServeHTTP)
	mux.HandleFunc("/key-equipment/", keyEquipment.ServeHTTP)

	maintenanceRecommendations := repair.MaintenanceRecommendationHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/maintenance-recommendations", maintenanceRecommendations.ServeHTTP)
	mux.HandleFunc("/maintenance-recommendations/", maintenanceRecommendations.ServeHTTP)
	monthlyInspectionPlan := repair.MonthlyInspectionPlanHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/maintenance/monthly-plan", monthlyInspectionPlan.ServeHTTP)
	managementReport := repair.ManagementReportHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/reports/management", managementReport.ServeHTTP)
	mux.HandleFunc("/reports/management/", managementReport.ServeHTTP)
	orgReport := repair.OrganizationalKPIHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/reports/organizational-kpi", orgReport.ServeHTTP)
	mux.HandleFunc("/reports/organizational-kpi/", orgReport.ServeHTTP)
	mux.HandleFunc("/reports/oil-consumption", (repair.OilReportHandler{Tenants: tenantRepo, Sessions: sessions}).ServeHTTP)
	mux.HandleFunc("/reports/mtbf/export", legacy.ExportMTBF)
	mux.HandleFunc("/reports/mtbf/problem/", legacy.MTBFProblem)
	mux.HandleFunc("/reports/mtbf", legacy.ReportsMTBF)
	mux.HandleFunc("/contractors", legacy.Contractors)
	mux.HandleFunc("/goods", legacy.Goods)
	mux.HandleFunc("/goods/", legacy.Goods)
	warehouseRequests := repair.WarehouseRequestHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/warehouse/requests", warehouseRequests.ServeHTTP)
	purchaseList := inventory.PurchaseListHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/inventory/purchase-list", purchaseList.ServeHTTP)
	mux.HandleFunc("/warehouse/requests/export", warehouseRequests.ExportDaily)
	mux.HandleFunc("/warehouse/review", warehouseRequests.Review)
	mux.HandleFunc("/warehouse/manager-decision", warehouseRequests.ManagerDecision)
	mux.HandleFunc("/warehouse/items/delete", warehouseRequests.DeleteItem)
	mux.HandleFunc("/api/warehouse/items", warehouseRequests.SearchItems)
	mux.HandleFunc("/api/warehouse/devices", warehouseRequests.SearchDevices)

	oilInventory := repair.OilInventoryHandler{Tenants: tenantRepo, Sessions: sessions}
	mux.HandleFunc("/oil-inventory", oilInventory.ServeHTTP)
	mux.HandleFunc("/oil-inventory/", oilInventory.ServeHTTP)
	oilConsumption := repair.OilInventoryHandler{Tenants: tenantRepo, Sessions: sessions, ConsumptionOnly: true}
	mux.HandleFunc("/oil-consumption", oilConsumption.ServeHTTP)
	mux.HandleFunc("/oil-consumption/", oilConsumption.ServeHTTP)
	mux.HandleFunc("/requests", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.Search(w, r)
	})
	mux.HandleFunc("/requests/search", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.Search(w, r)
	})
	mux.HandleFunc("/requests/export", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.Export(w, r)
	})
	mux.HandleFunc("/contractor-work", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.ContractorWork(w, r)
	})
	mux.HandleFunc("/contractor-work/export", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.ContractorWorkExport(w, r)
	})
	mux.HandleFunc("/consumables", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.Consumables(w, r)
	})
	mux.HandleFunc("/consumables/export", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.ConsumablesExport(w, r)
	})
	mux.HandleFunc("/requests/", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		path := strings.TrimSuffix(r.URL.Path, "/")
		if strings.HasSuffix(path, "/edit") || strings.HasSuffix(path, "/complete") {
			h.Edit(w, r)
			return
		}
		if strings.HasSuffix(path, "/delete") && r.Method == "POST" {
			h.Delete(w, r)
			return
		}
		h.Detail(w, r)
	})
	mux.HandleFunc("/api/devices-search", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.DeviceSearch(w, r)
	})
	mux.HandleFunc("/api/materials-search", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.MaterialSearch(w, r)
	})
	mux.HandleFunc("/api/request-lock/", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.RequestEditLock(w, r)
	})
	mux.HandleFunc("/api/device-history", func(w http.ResponseWriter, r *http.Request) {
		h := repair.RequestHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.DeviceHistory(w, r)
	})
	mux.HandleFunc("/devices/", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 {
			http.Redirect(w, r, "/login", 302)
			return
		}
		allowed := s.Role == "admin"
		if !allowed {
			for _, p := range s.Permissions {
				if p == "repair.devices" {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
			return
		}
		h := repair.DeviceHandler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		if r.URL.Path == "/devices/passports/export" && r.Method == http.MethodGet {
			h.ExportAllPassports(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/delete") && r.Method == "POST" {
			h.Delete(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/profile/export") && r.Method == "GET" {
			h.ExportPassport(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/profile") {
			h.Profile(w, r)
			return
		}
		h.Devices(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s, err := sessions.Get(r)
		if err != nil || s.UserID == 0 {
			http.Redirect(w, r, "/login", 302)
			return
		}
		allowed := s.Role == "admin"
		if !allowed {
			for _, p := range s.Permissions {
				if p == "repair.dashboard" {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			http.Error(w, "شما مجوز دسترسی به این بخش را ندارید.", 403)
			return
		}
		h := repair.Handler{Config: cfg, Tenants: tenantRepo, Sessions: sessions}
		h.Dashboard(w, r)
	})
	handler := auth.SecurityHeaders(auth.CSRFMiddleware(sessions, tenant.AppMiddleware(tenantRepo, sessions, auth.ActivityMiddleware(sessions, func(r *http.Request, name string) (*sql.DB, error) {
		return tenantRepo.ConfiguredCompanyDB(r.Context(), name)
	}, mux))))
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: handler}
	log.Printf("Go application listening on %s", cfg.HTTPAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func getenv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
