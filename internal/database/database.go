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
		"IF OBJECT_ID('dbo.users','U') IS NULL BEGIN CREATE TABLE dbo.users (id INT IDENTITY(1,1) PRIMARY KEY, username NVARCHAR(255) NOT NULL UNIQUE, password_hash NVARCHAR(MAX) NOT NULL, full_name NVARCHAR(MAX), role NVARCHAR(50) NOT NULL CONSTRAINT DF_users_role DEFAULT 'viewer', is_active BIGINT NOT NULL CONSTRAINT DF_users_is_active DEFAULT 1, production_access BIT NOT NULL CONSTRAINT DF_users_production_access DEFAULT 0, created_at NVARCHAR(MAX), session_version INT NOT NULL CONSTRAINT DF_users_session_version DEFAULT 0) END\nIF COL_LENGTH('dbo.users','production_access') IS NULL ALTER TABLE dbo.users ADD production_access BIT NOT NULL CONSTRAINT DF_users_production_access_migration DEFAULT 0\nIF COL_LENGTH('dbo.users','session_version') IS NULL ALTER TABLE dbo.users ADD session_version INT NOT NULL CONSTRAINT DF_users_session_version_migration DEFAULT 0",
		"IF OBJECT_ID('dbo.user_permissions','U') IS NULL BEGIN CREATE TABLE dbo.user_permissions (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permissions UNIQUE(user_id, permission_key)) END",
		"IF OBJECT_ID('dbo.permission_migration_state','U') IS NULL BEGIN CREATE TABLE dbo.permission_migration_state (migration_key NVARCHAR(100) PRIMARY KEY, applied_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.user_permission_modes','U') IS NULL BEGIN CREATE TABLE dbo.user_permission_modes (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, access_mode NVARCHAR(10) NOT NULL DEFAULT 'write', created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permission_modes UNIQUE(user_id, permission_key), CONSTRAINT CK_user_permission_modes_access_mode CHECK (access_mode IN ('view','write'))) END",
		"IF OBJECT_ID('dbo.audit_log','U') IS NULL BEGIN CREATE TABLE dbo.audit_log (id INT IDENTITY(1,1) PRIMARY KEY, user_id BIGINT, username NVARCHAR(MAX), action NVARCHAR(MAX) NOT NULL, event_time NVARCHAR(MAX) NOT NULL, ip_address NVARCHAR(MAX), user_agent NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.production_employees','U') IS NULL BEGIN CREATE TABLE dbo.production_employees (id INT IDENTITY(1,1) PRIMARY KEY, personnel_code NVARCHAR(100) NOT NULL UNIQUE, full_name NVARCHAR(255) NOT NULL, is_active BIT NOT NULL DEFAULT 1, user_id INT NULL) END",
		"IF OBJECT_ID('dbo.production_products','U') IS NULL BEGIN CREATE TABLE dbo.production_products (id INT IDENTITY(1,1) PRIMARY KEY, code NVARCHAR(100) NOT NULL UNIQUE, name NVARCHAR(255) NOT NULL, unit NVARCHAR(50), is_active BIT NOT NULL DEFAULT 1, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.production_stations','U') IS NULL BEGIN CREATE TABLE dbo.production_stations (id INT IDENTITY(1,1) PRIMARY KEY, code NVARCHAR(100) NOT NULL UNIQUE, name NVARCHAR(255) NOT NULL, stage_name NVARCHAR(255), standard_qty_8h FLOAT, standard_qty_1h FLOAT, cycle_time_seconds FLOAT, time_weight FLOAT, previous_station_id INT NULL, is_active BIT NOT NULL DEFAULT 1) END",
		"IF OBJECT_ID('dbo.production_machines','U') IS NULL BEGIN CREATE TABLE dbo.production_machines (id INT IDENTITY(1,1) PRIMARY KEY, code NVARCHAR(100) NOT NULL UNIQUE, name NVARCHAR(255) NOT NULL, cmms_device_code NVARCHAR(255) NULL, station_id INT NOT NULL, is_active BIT NOT NULL DEFAULT 1, CONSTRAINT FK_prod_machine_station FOREIGN KEY(station_id) REFERENCES dbo.production_stations(id)) END",
		"IF OBJECT_ID('dbo.production_station_products','U') IS NULL BEGIN CREATE TABLE dbo.production_station_products (id INT IDENTITY(1,1) PRIMARY KEY, station_id INT NOT NULL, product_id INT NOT NULL, standard_cycle_time_seconds FLOAT NULL, standard_qty_1h FLOAT NULL, allowed_waste_percent FLOAT NULL, is_active BIT NOT NULL DEFAULT 1, CONSTRAINT UQ_prod_station_product UNIQUE(station_id,product_id), CONSTRAINT FK_prod_sp_station FOREIGN KEY(station_id) REFERENCES dbo.production_stations(id), CONSTRAINT FK_prod_sp_product FOREIGN KEY(product_id) REFERENCES dbo.production_products(id)) END",
		"IF OBJECT_ID('dbo.production_shifts','U') IS NULL BEGIN CREATE TABLE dbo.production_shifts (id INT IDENTITY(1,1) PRIMARY KEY, code NVARCHAR(50) NOT NULL UNIQUE, name NVARCHAR(100) NOT NULL, start_time TIME NOT NULL, end_time TIME NOT NULL, crosses_midnight BIT NOT NULL DEFAULT 0, is_active BIT NOT NULL DEFAULT 1) END",
	}
	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt); err != nil { return fmt.Errorf("ensure core schema: %w", err) }
	}
	return nil
}
