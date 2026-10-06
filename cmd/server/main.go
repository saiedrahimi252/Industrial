package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/saiedrahimi252/game/internal/auth"
	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/database"
	"github.com/saiedrahimi252/game/internal/tenant"
)

func main() {
	cfg := config.FromEnv()
	if cfg.SessionSecret == "" { log.Fatal("SESSION_SECRET is required") }
	db, err := database.Open(cfg)
	if err != nil { log.Printf("database is not available at startup: %v", err) } else { defer db.Close() }

	secure := strings.EqualFold(getenv("SESSION_COOKIE_SECURE","0"), "1")
	sessions, err := auth.NewSessionManager(cfg.SessionSecret, secure)
	if err != nil { log.Fatal(err) }

	tenantRepo := tenant.Repository{Config: cfg}
	tenantHandler := tenant.HTTPHandler{Repo: tenantRepo, Sessions: sessions}

	mux := http.NewServeMux()
	mux.HandleFunc("/select-company", tenantHandler.SelectCompany)
	mux.HandleFunc("/setup", tenantHandler.MasterSetup)
	mux.HandleFunc("/master/setup", tenantHandler.MasterSetup)
	mux.HandleFunc("/master/login", tenantHandler.MasterLogin)
	mux.HandleFunc("/master/logout", tenantHandler.MasterLogout)
	mux.HandleFunc("/master/companies", tenantHandler.MasterCompanies)
	mux.HandleFunc("/master/companies/{company_id}/enter", tenantHandler.MasterEnterCompany)
	mux.HandleFunc("/master/companies/{company_id}/update", tenantHandler.MasterCompanyUpdate)
	mux.HandleFunc("/master/return", tenantHandler.MasterReturn)

	mux.HandleFunc("/login", func(w http.ResponseWriter,r *http.Request){
		s, _ := sessions.Get(r)
		if s.CompanyID==0 { http.Redirect(w,r,"/select-company",302); return }
		db,err:=tenantRepo.ConfiguredCompanyDB(r.Context(),s.CompanyDB);if err!=nil{http.Error(w,"company database unavailable",500);return};defer db.Close()
		h := auth.HTTPHandler{Service:auth.Service{Repo:auth.Repository{DB:db},Sessions:sessions},Throttle:auth.NewLoginLimiter()}
		h.Login(w,r,s.CompanyID,s.CompanyDB,s.CompanyName)
	})
	mux.HandleFunc("/logout",func(w http.ResponseWriter,r *http.Request){ h:=auth.HTTPHandler{Service:auth.Service{Sessions:sessions},Sessions:sessions}; h.Logout(w,r) })
	mux.HandleFunc("/section-select",func(w http.ResponseWriter,r *http.Request){
		s,err:=sessions.Get(r);if err!=nil{http.Redirect(w,r,"/login",302);return}
		section:=r.URL.Query().Get("section")
		if section!="production"&&section!="repair"{w.WriteHeader(200);_,_=w.Write([]byte("section-select"));return}
		s.AppSection=section;_ = sessions.Set(w,s)
		next:=auth.SafeNextURL(r.URL.Query().Get("next"),"/")
		if section=="production"&&strings.HasPrefix(next,"/production"){http.Redirect(w,r,next,302);return}
		if section=="production"{http.Redirect(w,r,"/production/dashboard",302);return}
		http.Redirect(w,r,next,302)
	})

	mux.HandleFunc("/",func(w http.ResponseWriter,r *http.Request){w.WriteHeader(http.StatusNotImplemented);_,_=w.Write([]byte("Repair Go migration is in progress. See MIGRATION_STATUS.md."))})
	handler := auth.SecurityHeaders(auth.CSRFMiddleware(sessions, tenant.AppMiddleware(tenantRepo,sessions,mux)))
	server := &http.Server{Addr:cfg.HTTPAddr,Handler:handler}
	log.Printf("Go application listening on %s",cfg.HTTPAddr)
	if err:=server.ListenAndServe();err!=nil&&err!=http.ErrServerClosed{log.Fatal(err)}
}

func getenv(k, fallback string) string { if v:=strings.TrimSpace(os.Getenv(k));v!=""{return v};return fallback }
