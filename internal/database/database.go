package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	_ "github.com/microsoft/go-mssqldb"
	"github.com/saiedrahimi252/industrial/internal/config"
)

// Pool caches *sql.DB per database name so request handlers do not open/close
// a connection pool on every HTTP request.
type Pool struct {
	cfg config.Config
	mu  sync.Mutex
	dbs map[string]*sql.DB
}

func NewPool(cfg config.Config) *Pool {
	return &Pool{cfg: cfg, dbs: make(map[string]*sql.DB)}
}

// Get returns a shared *sql.DB for the given database name.
// Callers must NOT Close the returned DB; call Pool.Close on shutdown.
// A cached *sql.DB is a connection-pool manager, not a single connection.
// database/sql handles stale connections itself, so do not Ping it on every
// request. Only a newly created pool is checked by OpenDatabase.
func (p *Pool) Get(_ context.Context, databaseName string) (*sql.DB, error) {
	if databaseName == "" {
		return nil, fmt.Errorf("MSSQL database is not configured")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if db, ok := p.dbs[databaseName]; ok {
		return db, nil
	}

	db, err := OpenDatabase(p.cfg, databaseName)
	if err != nil {
		return nil, err
	}
	p.dbs[databaseName] = db
	return db, nil
}

// Close closes every cached database handle. Call once on process shutdown.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for name, db := range p.dbs {
		_ = db.Close()
		delete(p.dbs, name)
	}
}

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
	server := cfg.MSSQLServer
	instance := ""
	if strings.Contains(server, "\\") {
		parts := strings.SplitN(server, "\\", 2)
		server = parts[0]
		instance = parts[1]
	}
	var connector string
	if cfg.MSSQLTrustedConnection == "true" {
		if instance != "" {
			connector = fmt.Sprintf("sqlserver://%s/%s?%s",
				server, url.PathEscape(instance), query.Encode())
		} else if cfg.MSSQLPort != "" {
			connector = fmt.Sprintf("sqlserver://%s:%s?%s",
				server, cfg.MSSQLPort, query.Encode())
		} else {
			connector = fmt.Sprintf("sqlserver://%s?%s", server, query.Encode())
		}
	} else if instance != "" {
		connector = fmt.Sprintf("sqlserver://%s:%s@%s/%s?%s",
			url.QueryEscape(cfg.MSSQLUID), url.QueryEscape(cfg.MSSQLPWD),
			server, url.PathEscape(instance), query.Encode())
	} else if cfg.MSSQLPort != "" {
		connector = fmt.Sprintf("sqlserver://%s:%s@%s:%s?%s",
			url.QueryEscape(cfg.MSSQLUID), url.QueryEscape(cfg.MSSQLPWD),
			server, cfg.MSSQLPort, query.Encode())
	} else {
		connector = fmt.Sprintf("sqlserver://%s:%s@%s?%s",
			url.QueryEscape(cfg.MSSQLUID), url.QueryEscape(cfg.MSSQLPWD),
			server, query.Encode())
	}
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
	if databaseName != "master" && databaseName != "repair_master" {
		if err := EnsureCoreSchema(context.Background(), db); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

// EnsureCoreSchema bootstraps additive cross-cutting tables required by every company database.
func EnsureCoreSchema(ctx context.Context, db *sql.DB) error {
	statements := []string{
		"IF OBJECT_ID('dbo.dastgahjadid','U') IS NULL BEGIN CREATE TABLE dbo.dastgahjadid (cod NVARCHAR(255) NOT NULL PRIMARY KEY, name NVARCHAR(MAX) NOT NULL, hadaftedadkharabi FLOAT DEFAULT 0, pazireshtedadkharabi FLOAT DEFAULT 0, hadafzamantavaghof FLOAT DEFAULT 0, pazireshzamantavaghof FLOAT DEFAULT 0, target_mttr_hours FLOAT NULL, target_mtbf_hours FLOAT NULL) END",

		"IF COL_LENGTH('dbo.dastgahjadid','hadaftedadkharabi') IS NULL ALTER TABLE dbo.dastgahjadid ADD hadaftedadkharabi FLOAT NULL",
		"IF COL_LENGTH('dbo.dastgahjadid','pazireshtedadkharabi') IS NULL ALTER TABLE dbo.dastgahjadid ADD pazireshtedadkharabi FLOAT NULL",
		"IF COL_LENGTH('dbo.dastgahjadid','hadafzamantavaghof') IS NULL ALTER TABLE dbo.dastgahjadid ADD hadafzamantavaghof FLOAT NULL",
		"IF COL_LENGTH('dbo.dastgahjadid','pazireshzamantavaghof') IS NULL ALTER TABLE dbo.dastgahjadid ADD pazireshzamantavaghof FLOAT NULL", "IF OBJECT_ID('dbo.mojryjadid','U') IS NULL BEGIN CREATE TABLE dbo.mojryjadid (cod BIGINT NOT NULL PRIMARY KEY, name NVARCHAR(MAX) NOT NULL) END",
		"IF OBJECT_ID('dbo.kalajadid','U') IS NULL BEGIN CREATE TABLE dbo.kalajadid (cod NVARCHAR(255) NOT NULL PRIMARY KEY, name NVARCHAR(MAX) NOT NULL, vahed NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.data','U') IS NULL BEGIN CREATE TABLE dbo.data (id INT IDENTITY(1,1) PRIMARY KEY, shomare_darkhast BIGINT, etefaghi BIGINT DEFAULT 0, pishgirane BIGINT DEFAULT 0, asasy BIGINT DEFAULT 0, tekrary BIGINT DEFAULT 0, sayer BIGINT DEFAULT 0, namdastgah NVARCHAR(MAX), codedastgah NVARCHAR(MAX), sharhenaghs NVARCHAR(MAX), barghi BIGINT DEFAULT 0, mekanik BIGINT DEFAULT 0, abzarsazi BIGINT DEFAULT 0, taminghate BIGINT DEFAULT 0, kontrol BIGINT DEFAULT 0, tasisat BIGINT DEFAULT 0, tolid BIGINT DEFAULT 0, sayertakhir BIGINT DEFAULT 0, darkhastkonande NVARCHAR(MAX), sharhekareanjamshode NVARCHAR(MAX), tarikhdarkhast NVARCHAR(MAX), timedarkhast NVARCHAR(MAX), tarikhstart NVARCHAR(MAX), timestart NVARCHAR(MAX), tarikhend NVARCHAR(MAX), timeEnd NVARCHAR(MAX), timetavaghofdastgah NVARCHAR(MAX), tozihat NVARCHAR(MAX), status NVARCHAR(50), is_completed BIT DEFAULT 0, device_operational_status NVARCHAR(50), review_locked_at DATETIME2 NULL) END",

		"IF COL_LENGTH('dbo.data','darkhastkonande') IS NULL ALTER TABLE dbo.data ADD darkhastkonande NVARCHAR(MAX) NULL",
		"IF COL_LENGTH('dbo.data','is_completed') IS NULL ALTER TABLE dbo.data ADD is_completed BIT NOT NULL CONSTRAINT DF_data_is_completed_migration DEFAULT 0",
		"IF COL_LENGTH('dbo.data','tarikhdarkhast') IS NULL ALTER TABLE dbo.data ADD tarikhdarkhast NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','timedarkhast') IS NULL ALTER TABLE dbo.data ADD timedarkhast NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','sharhekareanjamshode') IS NULL ALTER TABLE dbo.data ADD sharhekareanjamshode NVARCHAR(MAX) NULL",
		"IF COL_LENGTH('dbo.data','tarikhstart') IS NULL ALTER TABLE dbo.data ADD tarikhstart NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','timestart') IS NULL ALTER TABLE dbo.data ADD timestart NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','tarikhend') IS NULL ALTER TABLE dbo.data ADD tarikhend NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','timeEnd') IS NULL ALTER TABLE dbo.data ADD timeEnd NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','timetavaghofdastgah') IS NULL ALTER TABLE dbo.data ADD timetavaghofdastgah NVARCHAR(50) NULL",
		"IF COL_LENGTH('dbo.data','tozihat') IS NULL ALTER TABLE dbo.data ADD tozihat NVARCHAR(MAX) NULL", "IF OBJECT_ID('dbo.mojry','U') IS NULL BEGIN CREATE TABLE dbo.mojry (id INT IDENTITY(1,1) PRIMARY KEY, kod_mojri BIGINT, nam_mojri NVARCHAR(MAX), shomare_darkhast BIGINT, tarikh NVARCHAR(MAX), saat NVARCHAR(MAX), kod_dastgah NVARCHAR(MAX), entered_by_user_id INT NULL) END",
		"IF OBJECT_ID('dbo.mvademasrafi','U') IS NULL BEGIN CREATE TABLE dbo.mvademasrafi (id INT IDENTITY(1,1) PRIMARY KEY, code NVARCHAR(MAX), name NVARCHAR(MAX), qty FLOAT, vahed NVARCHAR(MAX), shomare_darkhast BIGINT, kod_dastgah NVARCHAR(MAX), tarikh NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.bazdid_rozane','U') IS NULL BEGIN CREATE TABLE dbo.bazdid_rozane (id INT IDENTITY(1,1) PRIMARY KEY, kod_dastgah NVARCHAR(MAX), nam_dastgah NVARCHAR(MAX), tarikh NVARCHAR(MAX), ravankari BIGINT DEFAULT 0, seday_ghyrmoadi BIGINT DEFAULT 0, nashti BIGINT DEFAULT 0, hefazha_imeni BIGINT DEFAULT 0, sim_keshi_bargh BIGINT DEFAULT 0, tamizi_mohit BIGINT DEFAULT 0, feshar_hava_roghan BIGINT DEFAULT 0, stop_ezterari BIGINT DEFAULT 0, abzar_janebi BIGINT DEFAULT 0, damaye_dastgah BIGINT DEFAULT 0, bazresh_konande NVARCHAR(MAX), tozihat NVARCHAR(MAX), created_at NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.machine_passport','U') IS NULL BEGIN CREATE TABLE dbo.machine_passport (device_cod NVARCHAR(255) NOT NULL PRIMARY KEY, device_name NVARCHAR(MAX), source_name NVARCHAR(MAX), source_cod NVARCHAR(MAX), manufacturer_country NVARCHAR(MAX), manufacturer_company NVARCHAR(MAX), useful_life NVARCHAR(MAX), manufacture_date NVARCHAR(MAX), serial_number NVARCHAR(MAX), commissioning_date NVARCHAR(MAX), purchase_condition NVARCHAR(MAX), technical_info NVARCHAR(MAX), energy_consumption NVARCHAR(MAX), other_energy NVARCHAR(MAX), cooling_system NVARCHAR(MAX), dimensions_length NVARCHAR(MAX), dimensions_width NVARCHAR(MAX), dimensions_height NVARCHAR(MAX), accessories NVARCHAR(MAX), operation_description NVARCHAR(MAX), notes NVARCHAR(MAX), updated_at NVARCHAR(MAX)) END",
		"IF COL_LENGTH('dbo.machine_passport','central_goods_code') IS NULL ALTER TABLE dbo.machine_passport ADD central_goods_code NVARCHAR(MAX) NULL",
		"IF COL_LENGTH('dbo.machine_passport','energy_cutting') IS NULL ALTER TABLE dbo.machine_passport ADD energy_cutting NVARCHAR(MAX) NULL",
		"IF COL_LENGTH('dbo.machine_passport','energy_hydraulic') IS NULL ALTER TABLE dbo.machine_passport ADD energy_hydraulic NVARCHAR(MAX) NULL",
		"IF COL_LENGTH('dbo.machine_passport','oil_consumption') IS NULL ALTER TABLE dbo.machine_passport ADD oil_consumption NVARCHAR(MAX) NULL",
		"IF OBJECT_ID('dbo.machine_product_usage','U') IS NULL BEGIN CREATE TABLE dbo.machine_product_usage (device_cod NVARCHAR(255) NOT NULL PRIMARY KEY, product_flags NVARCHAR(MAX) DEFAULT '', updated_at NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.machine_passport_meta','U') IS NULL BEGIN CREATE TABLE dbo.machine_passport_meta ([key] NVARCHAR(255) NOT NULL PRIMARY KEY, [value] NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.key_equipment','U') IS NULL BEGIN CREATE TABLE dbo.key_equipment (cod NVARCHAR(255) NOT NULL PRIMARY KEY, name NVARCHAR(MAX) NOT NULL, linked_device_cod NVARCHAR(MAX), machine_count NVARCHAR(MAX), bottleneck NVARCHAR(MAX), product_count NVARCHAR(MAX), shift_work NVARCHAR(MAX), mtbf NVARCHAR(MAX), external_parts NVARCHAR(MAX), downtime_hours NVARCHAR(MAX), machine_age NVARCHAR(MAX), spare_parts NVARCHAR(MAX), repeated_stops NVARCHAR(MAX), customer_impact NVARCHAR(MAX), quality_impact NVARCHAR(MAX), score NVARCHAR(MAX), classification NVARCHAR(MAX), substitute_codes NVARCHAR(MAX), substitute_names NVARCHAR(MAX), contractor_alternative NVARCHAR(MAX), manual_fields NVARCHAR(MAX) DEFAULT '', updated_at NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.key_equipment_meta','U') IS NULL BEGIN CREATE TABLE dbo.key_equipment_meta ([key] NVARCHAR(255) NOT NULL PRIMARY KEY, [value] NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.bazdid_pishgirane','U') IS NULL BEGIN CREATE TABLE dbo.bazdid_pishgirane (id INT IDENTITY(1,1) PRIMARY KEY, kod_dastgah NVARCHAR(MAX), nam_dastgah NVARCHAR(MAX), tarikh NVARCHAR(MAX), noe_bazdid NVARCHAR(MAX), bearing_motor BIGINT DEFAULT 0, tasme_coupling BIGINT DEFAULT 0, filter_roghan BIGINT DEFAULT 0, filter_hava BIGINT DEFAULT 0, larzesh_motor BIGINT DEFAULT 0, damaye_motor BIGINT DEFAULT 0, ettesalat_bargh BIGINT DEFAULT 0, roghan_gearbox BIGINT DEFAULT 0, sistem_hydrolic BIGINT DEFAULT 0, calibration_sensor BIGINT DEFAULT 0, limit_switch_imeni BIGINT DEFAULT 0, zanjir_tasme_naghale BIGINT DEFAULT 0, tamizkari_gireskari BIGINT DEFAULT 0, panel_bargh_control BIGINT DEFAULT 0, vaziat_kolli NVARCHAR(MAX), tarikh_bazdid_badi NVARCHAR(MAX), bazresh_konande NVARCHAR(MAX), tozihat NVARCHAR(MAX), created_at NVARCHAR(MAX)) END",
		"IF OBJECT_ID('dbo.users','U') IS NULL BEGIN CREATE TABLE dbo.users (id INT IDENTITY(1,1) PRIMARY KEY, username NVARCHAR(255) NOT NULL UNIQUE, password_hash NVARCHAR(MAX) NOT NULL, full_name NVARCHAR(MAX), role NVARCHAR(50) NOT NULL CONSTRAINT DF_users_role DEFAULT 'viewer', is_active BIGINT NOT NULL CONSTRAINT DF_users_is_active DEFAULT 1, production_access BIT NOT NULL CONSTRAINT DF_users_production_access DEFAULT 0, created_at NVARCHAR(MAX), session_version INT NOT NULL CONSTRAINT DF_users_session_version DEFAULT 0) END\nIF COL_LENGTH('dbo.users','production_access') IS NULL ALTER TABLE dbo.users ADD production_access BIT NOT NULL CONSTRAINT DF_users_production_access_migration DEFAULT 0\nIF COL_LENGTH('dbo.users','session_version') IS NULL ALTER TABLE dbo.users ADD session_version INT NOT NULL CONSTRAINT DF_users_session_version_migration DEFAULT 0",
		"IF OBJECT_ID('dbo.user_permissions','U') IS NULL BEGIN CREATE TABLE dbo.user_permissions (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permissions UNIQUE(user_id, permission_key)) END",
		"IF OBJECT_ID('dbo.permission_migration_state','U') IS NULL BEGIN CREATE TABLE dbo.permission_migration_state (migration_key NVARCHAR(100) PRIMARY KEY, applied_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.user_permission_modes','U') IS NULL BEGIN CREATE TABLE dbo.user_permission_modes (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, access_mode NVARCHAR(10) NOT NULL DEFAULT 'write', created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permission_modes UNIQUE(user_id, permission_key), CONSTRAINT CK_user_permission_modes_access_mode CHECK (access_mode IN ('view','write'))) END",
		"IF OBJECT_ID('dbo.audit_log','U') IS NULL BEGIN CREATE TABLE dbo.audit_log (id INT IDENTITY(1,1) PRIMARY KEY, user_id BIGINT, username NVARCHAR(MAX), action NVARCHAR(MAX) NOT NULL, event_time NVARCHAR(MAX) NOT NULL, ip_address NVARCHAR(MAX), user_agent NVARCHAR(MAX)) END",
		"IF COL_LENGTH('dbo.mojry','entered_by_user_id') IS NULL ALTER TABLE dbo.mojry ADD entered_by_user_id INT NULL",
		"IF COL_LENGTH('dbo.mvademasrafi','entered_by_user_id') IS NULL ALTER TABLE dbo.mvademasrafi ADD entered_by_user_id INT NULL",
		"IF OBJECT_ID('dbo.repair_request_events','U') IS NULL BEGIN CREATE TABLE dbo.repair_request_events (id INT IDENTITY(1,1) PRIMARY KEY, request_id INT NOT NULL, event_type NVARCHAR(100) NOT NULL, description NVARCHAR(MAX), user_id INT NULL, username NVARCHAR(255), event_time DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF OBJECT_ID('dbo.app_notifications','U') IS NULL BEGIN CREATE TABLE dbo.app_notifications (id INT IDENTITY(1,1) PRIMARY KEY, recipient_user_id INT NOT NULL, notification_type NVARCHAR(100) NOT NULL, title NVARCHAR(255) NOT NULL, message NVARCHAR(MAX) NOT NULL, url NVARCHAR(1000), is_read BIT NOT NULL DEFAULT 0, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_repair_request_events_request' AND object_id=OBJECT_ID('dbo.repair_request_events')) CREATE INDEX IX_repair_request_events_request ON dbo.repair_request_events(request_id)",
		"IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_app_notifications_recipient' AND object_id=OBJECT_ID('dbo.app_notifications')) CREATE INDEX IX_app_notifications_recipient ON dbo.app_notifications(recipient_user_id,is_read)",
		"IF OBJECT_ID('dbo.production_employees','U') IS NULL BEGIN CREATE TABLE dbo.production_employees (id INT IDENTITY(1,1) PRIMARY KEY, personnel_code NVARCHAR(100) NOT NULL UNIQUE, full_name NVARCHAR(255) NOT NULL, is_active BIT NOT NULL DEFAULT 1, user_id INT NULL) END",
		"IF OBJECT_ID('dbo.mtbf_problem_reports','U') IS NULL BEGIN CREATE TABLE dbo.mtbf_problem_reports (id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY, device_cod NVARCHAR(255) NOT NULL, device_name NVARCHAR(MAX) NULL, metric_type NVARCHAR(20) NOT NULL, metric_value NVARCHAR(100) NULL, target_value NVARCHAR(100) NULL, acceptance_value NVARCHAR(100) NULL, period_from NVARCHAR(20) NULL, period_to NVARCHAR(20) NULL, daily_hours NVARCHAR(50) NULL, report_date NVARCHAR(20) NULL, form_data NVARCHAR(MAX) NOT NULL, created_by_user_id BIGINT NULL, created_by_name NVARCHAR(255) NULL, updated_by_user_id BIGINT NULL, updated_by_name NVARCHAR(255) NULL, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), updated_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name='IX_mtbf_problem_reports_device' AND object_id=OBJECT_ID('dbo.mtbf_problem_reports')) CREATE INDEX IX_mtbf_problem_reports_device ON dbo.mtbf_problem_reports(device_cod,created_at DESC)",
	}
	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("ensure core schema: %w", err)
		}
	}
	return nil
}
