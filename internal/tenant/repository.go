package tenant

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/saiedrahimi252/game/internal/config"
	"github.com/saiedrahimi252/game/internal/database"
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
}

func intPtr(v int) *int { return &v }

func (r Repository) MasterDB(ctx context.Context) (*sql.DB, error) {
	db, err := database.OpenDatabase(r.Config, "repair_master")
	if err != nil {
		return nil, err
	}
	return db, nil
}

func (r Repository) EnsureSchema(ctx context.Context) error {
	db, err := r.MasterDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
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
	return nil
}

func (r Repository) GetCompany(ctx context.Context, id int64) (*Company, error) {
	db, err := r.MasterDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return scanCompany(db.QueryRowContext(ctx, "SELECT id,name,db_name,plan_code,is_active,starts_at,expires_at,created_at,notes FROM companies WHERE id=@p1", id))
}

func (r Repository) ListCompanies(ctx context.Context) ([]Company, error) {
	db, err := r.MasterDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT id,name,db_name,plan_code,is_active,starts_at,expires_at,created_at,notes FROM companies ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Company
	for rows.Next() {
		c, err := scanCompanyRows(rows)
		if err != nil { return nil, err }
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
	if err := row.Scan(&c.ID,&c.Name,&c.DBName,&c.PlanCode,&active,&c.StartsAt,&c.ExpiresAt,&c.CreatedAt,&c.Notes); err != nil {
		return nil, err
	}
	c.IsActive = active != 0
	return &c,nil
}

type rowScanner interface { Scan(...any) error }

func scanCompanyRows(row rowScanner) (*Company,error) {
	var c Company
	var active int
	if err:=row.Scan(&c.ID,&c.Name,&c.DBName,&c.PlanCode,&active,&c.StartsAt,&c.ExpiresAt,&c.CreatedAt,&c.Notes);err!=nil{return nil,err}
	c.IsActive=active!=0
	return &c,nil
}
