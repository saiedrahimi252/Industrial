package tenant

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"

	"github.com/saiedrahimi252/industrial/internal/config"
	"github.com/saiedrahimi252/industrial/internal/database"
)

var Plans = map[string]Plan{
	"free":       {Name: "رایگان", MaxUsers: intPtr(20), MaxDevices: intPtr(50)},
	"pro":        {Name: "حرفه‌ای", MaxUsers: intPtr(100), MaxDevices: intPtr(250)},
	"enterprise": {Name: "سازمانی"},
}

type Plan struct {
	Name       string
	MaxUsers   *int
	MaxDevices *int
}

type Company struct {
	ID        int64
	Name      string
	DBName    string
	PlanCode  string
	IsActive  bool
	StartsAt  sql.NullString
	ExpiresAt sql.NullString
	CreatedAt string
	Notes     sql.NullString
}

type Repository struct {
	Config config.Config
	Pool   *database.Pool
}

func intPtr(v int) *int { return &v }

func (r Repository) ConfiguredCompanyDB(ctx context.Context, dbName string) (*sql.DB, error) {
	if r.Pool != nil {
		return r.Pool.Get(ctx, dbName)
	}
	return database.OpenDatabase(r.Config, dbName)
}

func (r Repository) MasterDB(ctx context.Context) (*sql.DB, error) {
	if r.Pool != nil {
		return r.Pool.Get(ctx, "repair_master")
	}
	return database.OpenDatabase(r.Config, "repair_master")
}

func (r Repository) EnsureMasterDatabase(ctx context.Context) error {
	root, err := database.OpenDatabase(r.Config, "master")
	if err != nil {
		return fmt.Errorf("open SQL Server master database: %w", err)
	}
	defer root.Close()
	var exists int
	if err := root.QueryRowContext(ctx, "SELECT COUNT(*) FROM sys.databases WHERE name=@p1", "repair_master").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		if _, err := root.ExecContext(ctx, "CREATE DATABASE [repair_master]"); err != nil {
			return fmt.Errorf("create repair_master: %w", err)
		}
	}
	return r.EnsureSchema(ctx)
}

func (r Repository) EnsureSchema(ctx context.Context) error {
	db, err := r.MasterDB(ctx)
	if err != nil {
		return err
	}
	// pooled: do not close company DB
	_, err = db.ExecContext(ctx, `IF OBJECT_ID('dbo.companies','U') IS NULL
	BEGIN
		CREATE TABLE dbo.companies (
			id INT IDENTITY(1,1) PRIMARY KEY,
			name NVARCHAR(255) NOT NULL UNIQUE,
			db_name NVARCHAR(128) NOT NULL UNIQUE,
			plan_code NVARCHAR(30) NOT NULL DEFAULT 'free',
			is_active INT NOT NULL DEFAULT 1,
			starts_at NVARCHAR(40),
			expires_at NVARCHAR(40),
			created_at NVARCHAR(40) NOT NULL,
			notes NVARCHAR(MAX)
		)
	END
	IF OBJECT_ID('dbo.master_users','U') IS NULL
	BEGIN
		CREATE TABLE dbo.master_users (
			id INT IDENTITY(1,1) PRIMARY KEY,
			username NVARCHAR(255) NOT NULL UNIQUE,
			password_hash NVARCHAR(MAX) NOT NULL,
			full_name NVARCHAR(MAX),
			is_active INT NOT NULL DEFAULT 1,
			created_at NVARCHAR(40) NOT NULL
		)
	END`)
	if err != nil {
		return fmt.Errorf("ensure tenant schema: %w", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dbo.companies").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		now := time.Now().Format(time.RFC3339)
		_, err := db.ExecContext(ctx, "INSERT INTO dbo.companies (name,db_name,plan_code,is_active,starts_at,created_at,notes) VALUES (@p1,@p2,@p3,1,@p4,@p4,@p5)", "شرکت قطعه سازان ايتوک", "repair", "enterprise", now, "شرکت اول؛ دیتابیس repair فعلی حفظ شده است.")
		if err != nil {
			return fmt.Errorf("seed initial company: %w", err)
		}
	}
	return nil
}

func (r Repository) GetCompany(ctx context.Context, id int64) (*Company, error) {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return nil, err
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return nil, err
	}
	// pooled: do not close company DB
	return scanCompany(db.QueryRowContext(ctx, "SELECT id,name,db_name,plan_code,is_active,starts_at,expires_at,created_at,notes FROM companies WHERE id=@p1", id))
}

func (r Repository) ListCompanies(ctx context.Context) ([]Company, error) {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return nil, err
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return nil, err
	}
	// pooled: do not close company DB
	rows, err := db.QueryContext(ctx, "SELECT id,name,db_name,plan_code,is_active,starts_at,expires_at,created_at,notes FROM companies ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Company
	for rows.Next() {
		c, err := scanCompanyRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r Repository) Allowed(c *Company, now time.Time) bool {
	if c == nil || !c.IsActive {
		return false
	}
	if !c.ExpiresAt.Valid || c.ExpiresAt.String == "" {
		return true
	}
	expires, err := time.Parse(time.RFC3339Nano, c.ExpiresAt.String)
	if err != nil {
		expires, err = time.Parse(time.RFC3339, c.ExpiresAt.String)
	}
	if err != nil {
		return true
	}
	return !expires.Before(now)
}

func scanCompany(row *sql.Row) (*Company, error) {
	var c Company
	var active int
	if err := row.Scan(&c.ID, &c.Name, &c.DBName, &c.PlanCode, &active, &c.StartsAt, &c.ExpiresAt, &c.CreatedAt, &c.Notes); err != nil {
		return nil, err
	}
	c.IsActive = active != 0
	return &c, nil
}

type rowScanner interface{ Scan(...any) error }

func scanCompanyRows(row rowScanner) (*Company, error) {
	var c Company
	var active int
	if err := row.Scan(&c.ID, &c.Name, &c.DBName, &c.PlanCode, &active, &c.StartsAt, &c.ExpiresAt, &c.CreatedAt, &c.Notes); err != nil {
		return nil, err
	}
	c.IsActive = active != 0
	return &c, nil
}

func safeDBName(name string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9_]`)
	v := strings.Trim(re.ReplaceAllString(strings.TrimSpace(name), "_"), "_")
	if v == "" {
		v = "company"
	}
	if len(v) > 80 {
		v = v[:80]
	}
	return v
}

func (r Repository) MasterUsersExist(ctx context.Context) (bool, error) {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return false, err
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return false, err
	}
	var n int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM master_users").Scan(&n)
	return n > 0, err
}

func (r Repository) CreateMasterUser(ctx context.Context, username, password, fullName string) error {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return err
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO master_users (username,password_hash,full_name,created_at) VALUES (@p1,@p2,@p3,@p4)", username, hash, fullName, time.Now().Format(time.RFC3339))
	return err
}

func (r Repository) VerifyMasterUser(ctx context.Context, username, password string) (int64, string, string, bool, error) {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return 0, "", "", false, err
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return 0, "", "", false, err
	}
	var id int64
	var hash, fullName string
	var active int
	err = db.QueryRowContext(ctx, "SELECT id,password_hash,ISNULL(full_name,''),is_active FROM master_users WHERE LOWER(LTRIM(RTRIM(username)))=LOWER(LTRIM(RTRIM(@p1)))", username).Scan(&id, &hash, &fullName, &active)
	if err == sql.ErrNoRows {
		return 0, "", "", false, nil
	}
	if err != nil {
		return 0, "", "", false, err
	}
	if active == 0 || !auth.VerifyWerkzeugPasswordHash(password, hash) {
		return 0, "", "", false, nil
	}
	return id, fullName, username, true, nil
}

func (r Repository) CompanyLimit(ctx context.Context, companyID int64, kind string) (*Company, int, *int, error) {
	c, err := r.GetCompany(ctx, companyID)
	if err != nil {
		return nil, 0, nil, err
	}
	if kind != "users" && kind != "devices" {
		return c, 0, nil, fmt.Errorf("invalid limit kind")
	}
	db, err := r.ConfiguredCompanyDB(ctx, c.DBName)
	if err != nil {
		return c, 0, nil, err
	}
	// pooled: do not close company DB
	table := "users"
	maximum := Plans[c.PlanCode].MaxUsers
	if kind == "devices" {
		table = "dastgahjadid"
		maximum = Plans[c.PlanCode].MaxDevices
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dbo."+table).Scan(&count); err != nil {
		return c, 0, maximum, err
	}
	return c, count, maximum, nil
}

func (r Repository) RecordMasterAccess(ctx context.Context, masterUserID, companyID int64, companyName, ipAddress string) error {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return err
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return err
	}
	// pooled: do not close company DB
	if _, err := db.ExecContext(ctx, `IF OBJECT_ID('dbo.master_access_log','U') IS NULL
	BEGIN
		CREATE TABLE dbo.master_access_log (
			id INT IDENTITY(1,1) PRIMARY KEY,
			master_user_id INT,
			company_id INT,
			company_name NVARCHAR(255),
			access_time NVARCHAR(40) NOT NULL,
			ip_address NVARCHAR(100)
		)
	END`); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO dbo.master_access_log (master_user_id,company_id,company_name,access_time,ip_address) VALUES (@p1,@p2,@p3,@p4,@p5)", masterUserID, companyID, companyName, time.Now().Format(time.RFC3339), ipAddress)
	return err
}

func (r Repository) UpdateCompany(ctx context.Context, id int64, planCode string, active bool, expiresAt *string) error {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return err
	}
	if _, ok := Plans[planCode]; !ok {
		return fmt.Errorf("invalid plan")
	}
	db, err := r.MasterDB(ctx)
	if err != nil {
		return err
	}
	var expiry any
	if expiresAt != nil && strings.TrimSpace(*expiresAt) != "" {
		expiry = strings.TrimSpace(*expiresAt)
	}
	_, err = db.ExecContext(ctx, "UPDATE companies SET plan_code=@p1,is_active=@p2,expires_at=@p3 WHERE id=@p4", planCode, boolInt(active), expiry, id)
	return err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (r Repository) CreateCompany(ctx context.Context, name, adminUsername, adminPassword, adminFullName, planCode string) error {
	if err := r.EnsureMasterDatabase(ctx); err != nil {
		return err
	}
	if _, ok := Plans[planCode]; !ok {
		return fmt.Errorf("پلن نامعتبر است.")
	}
	name, adminUsername, adminFullName = strings.TrimSpace(name), strings.TrimSpace(adminUsername), strings.TrimSpace(adminFullName)
	if name == "" || adminUsername == "" || len(adminPassword) < 8 {
		return fmt.Errorf("نام شرکت، نام کاربری مدیر و رمز حداقل ۸ کاراکتری الزامی است.")
	}
	master, err := r.MasterDB(ctx)
	if err != nil {
		return err
	}
	var n int
	if err = master.QueryRowContext(ctx, "SELECT COUNT(*) FROM companies WHERE name=@p1", name).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("این نام شرکت قبلاً ثبت شده است.")
	}
	// Persian company names are not valid ASCII database-name slugs. If sanitizing
	// the company name leaves only the generic "repair" prefix, use the ASCII
	// admin username as a readable fallback instead of colliding with the legacy DB.
	base := safeDBName("repair_" + name)
	if base == "repair" || base == "company" {
		base = safeDBName("company_" + adminUsername)
	}
	root, err := database.OpenDatabase(r.Config, "master")
	if err != nil {
		return err
	}
	defer root.Close()

	// Find a name unused both by tenant records and by SQL Server itself.
	// The latter protects databases that exist but are not listed in companies.
	candidate := base
	for suffix := 2; ; suffix++ {
		var companyCount, databaseCount int
		if err = master.QueryRowContext(ctx, "SELECT COUNT(*) FROM companies WHERE db_name=@p1", candidate).Scan(&companyCount); err != nil {
			return err
		}
		if err = root.QueryRowContext(ctx, "SELECT COUNT(*) FROM sys.databases WHERE name=@p1", candidate).Scan(&databaseCount); err != nil {
			return err
		}
		if companyCount == 0 && databaseCount == 0 {
			break
		}
		candidate = fmt.Sprintf("%s_%d", base, suffix)
		if suffix > 1000 {
			return fmt.Errorf("امکان ساخت نام یکتای دیتابیس وجود ندارد.")
		}
	}
	if _, err = root.ExecContext(ctx, "CREATE DATABASE ["+strings.ReplaceAll(candidate, "]", "]]")+"]"); err != nil {
		return err
	}
	companyDB, err := database.OpenDatabase(r.Config, candidate)
	if err != nil {
		return err
	}
	defer companyDB.Close()
	hash, err := auth.HashPassword(adminPassword)
	if err != nil {
		return err
	}
	if _, err = companyDB.ExecContext(ctx, "INSERT INTO users (username,password_hash,full_name,role,created_at) VALUES (@p1,@p2,@p3,'admin',@p4)", adminUsername, hash, adminFullName, time.Now().Format(time.RFC3339)); err != nil {
		return err
	}
	_, err = master.ExecContext(ctx, "INSERT INTO companies(name,db_name,plan_code,is_active,starts_at,created_at) VALUES (@p1,@p2,@p3,1,@p4,@p4)", name, candidate, planCode, time.Now().Format(time.RFC3339))
	return err
}
