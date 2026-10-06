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
	if cfg.MSSQLDatabase == "" {
		return nil, fmt.Errorf("MSSQL_DATABASE is not configured")
	}

	query := url.Values{}
	query.Set("database", cfg.MSSQLDatabase)
	query.Set("encrypt", cfg.MSSQLEncrypt)
	query.Set("trustServerCertificate", cfg.MSSQLTrustServerCert)

	if cfg.MSSQLTrustedConnection == "true" {
		query.Set("trusted_connection", "yes")
	} else {
		query.Set("user id", cfg.MSSQLUID)
		query.Set("password", cfg.MSSQLPWD)
	}

	connector := fmt.Sprintf("sqlserver://%s:%s@%s:%s?%s",
		url.QueryEscape(cfg.MSSQLUID),
		url.QueryEscape(cfg.MSSQLPWD),
		cfg.MSSQLServer,
		cfg.MSSQLPort,
		query.Encode(),
	)

	db, err := sql.Open("sqlserver", connector)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}
