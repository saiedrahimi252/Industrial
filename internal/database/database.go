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
	if databaseName != "master" && databaseName != "repair_master" {
		if err := EnsureCoreSchema(context.Background(), db); err != nil { db.Close(); return nil, err }
	}
	return db, nil
}

// EnsureCoreSchema bootstraps additive cross-cutting tables required by every company database.
func EnsureCoreSchema(ctx context.Context, db *sql.DB) error {
	statements := []string{
		"IF OBJECT_ID('dbo.users','U') IS NULL BEGIN CREATE TABLE dbo.users (id INT IDENTITY(1,1) PRIMARY KEY, username NVARCHAR(255) NOT NULL UNIQUE, password_hash NVARCHAR(MAX) NOT NULL, full_name NVARCHAR(MAX), role NVARCHAR(50) NOT NULL CONSTRAINT DF_users_role DEFAULT 'viewer', is_active BIGINT NOT NULL CONSTRAINT DF_users_is_active DEFAULT 1, production_access BIT NOT NULL CONSTRAINT DF_users_production_access DEFAULT 0, created_at NVARCHAR(MAX) NOT NULL, session_version INT NOT NULL CONSTRAINT DF_users_session_version DEFAULT 0) END\nIF COL_LENGTH('dbo.users','production_access') IS NULL ALTER TABLE dbo.users ADD production_access BIT NOT NULL CONSTRAINT DF_users_production_access_migration DEFAULT 0\nIF COL_LENGTH('dbo.users','session_version') IS NULL ALTER TABLE dbo.users ADD session_version INT NOT NULL CONSTRAINT DF_users_session_version_migration DEFAULT 0",
		"IF OBJECT_ID('dbo.user_permissions','U') IS NULL BEGIN CREATE TABLE dbo.user_permissions (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permissions UNIQUE(user_id, permission_key)) END",
		"IF OBJECT_ID('dbo.permission_migration_state','U') IS NULL BEGIN CREATE TABLE dbo.permission_migration_state (migration_key NVARCHAR(100) PRIMARY KEY, applied_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.user_permission_modes','U') IS NULL BEGIN CREATE TABLE dbo.user_permission_modes (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, access_mode NVARCHAR(10) NOT NULL DEFAULT 'write', created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permission_modes UNIQUE(user_id, permission_key), CONSTRAINT CK_user_permission_modes_access_mode CHECK (access_mode IN ('view','write'))) END",
		"IF OBJECT_ID('dbo.audit_log','U') IS NULL BEGIN CREATE TABLE dbo.audit_log (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT, username NVARCHAR(MAX), action NVARCHAR(MAX) NOT NULL, event_time NVARCHAR(MAX) NOT NULL, ip_address NVARCHAR(MAX), user_agent NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.production_employees','U') IS NULL BEGIN CREATE TABLE dbo.production_employees (id INT IDENTITY(1,1) PRIMARY KEY, personnel_code NVARCHAR(100) NOT NULL UNIQUE, full_name NVARCHAR(255) NOT NULL, is_active BIT NOT NULL DEFAULT 1, user_id INT NULL) END",
	}
	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt); err != nil { return fmt.Errorf("ensure core schema: %w", err) }
	}
	return nil
}
