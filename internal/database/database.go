package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	"github.com/saiedrahimi252/game/internal/config"
	_ "github.com/microsoft/go-mssqldb"
)

func Open(cfg config.Config) (*sql.DB, error) {
	return OpenDatabase(cfg, cfg.MSSQLDatabase)
}

func OpenDatabase(cfg config.Config, databaseName string) (*sql.DB, error) {
	if databaseName == "" {
		return nil, fmt.Errorf("MSSQL database is not configured")
	}
	query := url.Values{}
	query.Set("database", databaseName)
	query.Set("encrypt", cfg.MSSQLEncrypt)
	query.Set("trustServerCertificate", cfg.MSSQLTrustServerCert)
	if cfg.MSSQLTrustedConnection == "true" {
		query.Set("trusted_connection", "yes")
	}
	connector := fmt.Sprintf("sqlserver://%s:%s@%s:%s?%s",
		url.QueryEscape(cfg.MSSQLUID), url.QueryEscape(cfg.MSSQLPWD),
		cfg.MSSQLServer, cfg.MSSQLPort, query.Encode())
	db, err := sql.Open("sqlserver", connector)
	if err != nil { return nil, err }
	db.SetMaxOpenConns(20); db.SetMaxIdleConns(10); db.SetConnMaxLifetime(30*time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second); defer cancel()
	if err := db.PingContext(ctx); err != nil { db.Close(); return nil, err }
	return db, nil
}
