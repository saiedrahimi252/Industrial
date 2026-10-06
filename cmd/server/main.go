package main

import (
	"log"
	"net/http"
	"os"

	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/database"
)

func main() {
	cfg := config.FromEnv()
	db, err := database.Open(cfg)
	if err != nil {
		log.Printf("database is not available at startup: %v", err)
	}

	if db != nil {
		defer db.Close()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write([]byte("Repair Go migration is in progress. See MIGRATION_STATUS.md."))
	})

	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: mux,
	}

	log.Printf("Go application listening on %s", cfg.HTTPAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
