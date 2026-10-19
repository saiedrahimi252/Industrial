package auth

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type User struct {
	ID               int64
	Username         string
	PasswordHash     string
	FullName         string
	Role             string
	IsActive         bool
	ProductionAccess bool
	SessionVersion   int64
}

type ProductionEmployee struct {
	ID            int64
	PersonnelCode string
	FullName      string
	IsActive      bool
	UserID        sql.NullInt64
}

type Repository struct{ DB *sql.DB }

func (r Repository) EnsureSchema(ctx context.Context) error {
	statements := []string{
		"IF COL_LENGTH('dbo.users', 'production_access') IS NULL BEGIN ALTER TABLE dbo.users ADD production_access BIT NOT NULL CONSTRAINT DF_users_production_access_auth DEFAULT 0 END",
		"IF OBJECT_ID('dbo.permission_migration_state','U') IS NULL BEGIN CREATE TABLE dbo.permission_migration_state (migration_key NVARCHAR(100) PRIMARY KEY, applied_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()) END",
		"IF COL_LENGTH('dbo.users', 'session_version') IS NULL BEGIN ALTER TABLE dbo.users ADD session_version INT NOT NULL CONSTRAINT DF_users_session_version DEFAULT 0 END",
		"IF COL_LENGTH('dbo.users', 'active_session_version') IS NULL BEGIN ALTER TABLE dbo.users ADD active_session_version INT NOT NULL CONSTRAINT DF_users_active_session_version DEFAULT 0 END",
		"IF COL_LENGTH('dbo.users', 'active_session_until') IS NULL BEGIN ALTER TABLE dbo.users ADD active_session_until DATETIME2 NULL END",
		"IF OBJECT_ID('dbo.user_permissions','U') IS NULL BEGIN CREATE TABLE dbo.user_permissions (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permissions UNIQUE(user_id, permission_key)) END",
		"IF OBJECT_ID('dbo.user_permission_modes','U') IS NULL BEGIN CREATE TABLE dbo.user_permission_modes (id INT IDENTITY(1,1) PRIMARY KEY, user_id INT NOT NULL, permission_key NVARCHAR(100) NOT NULL, access_mode NVARCHAR(10) NOT NULL DEFAULT 'write', created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(), CONSTRAINT UQ_user_permission_modes UNIQUE(user_id, permission_key), CONSTRAINT CK_user_permission_modes_access_mode CHECK (access_mode IN ('view','write'))) END",
	}
	for _, stmt := range statements {
		if _, err := r.DB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("ensure auth schema: %w", err)
		}
	}
	return nil
}

func (r Repository) FindUser(ctx context.Context, username string) (*User, error) {
	row := r.DB.QueryRowContext(ctx, "SELECT id, username, password_hash, ISNULL(full_name,''), role, ISNULL(is_active,1), ISNULL(production_access,0), ISNULL(session_version,0) FROM users WHERE username=@p1", username)
	var u User
	var active, production bool
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName, &u.Role, &active, &production, &u.SessionVersion); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	u.IsActive = active
	u.ProductionAccess = production
	return &u, nil
}

func (r Repository) Permissions(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx, "SELECT permission_key FROM user_permissions WHERE user_id=@p1", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	return out, rows.Err()
}

func (r Repository) PermissionModes(ctx context.Context, userID int64) (map[string]string, error) {
	rows, err := r.DB.QueryContext(ctx, "SELECT permission_key, access_mode FROM user_permission_modes WHERE user_id=@p1", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, mode string
		if err := rows.Scan(&key, &mode); err != nil {
			return nil, err
		}
		if mode != "view" {
			mode = "write"
		}
		out[key] = mode
	}
	return out, rows.Err()
}

func (r Repository) CurrentSessionVersion(ctx context.Context, userID int64) (int64, error) {
	var v int64
	err := r.DB.QueryRowContext(ctx, "SELECT CASE WHEN active_session_until > SYSUTCDATETIME() THEN ISNULL(active_session_version,0) ELSE 0 END FROM users WHERE id=@p1", userID).Scan(&v)
	return v, err
}

// ActivateSessionVersion atomically reserves the account for one active login.
// The monotonically increasing version prevents an old cookie from becoming valid again.
func (r Repository) ActivateSessionVersion(ctx context.Context, userID int64) (int64, error) {
	var v int64
	err := r.DB.QueryRowContext(ctx, "UPDATE dbo.users SET session_version=ISNULL(session_version,0)+1, active_session_version=ISNULL(session_version,0)+1, active_session_until=DATEADD(second,20,SYSUTCDATETIME()) OUTPUT inserted.session_version WHERE id=@p1 AND (ISNULL(active_session_version,0)=0 OR active_session_until<=SYSUTCDATETIME() OR active_session_until IS NULL)", userID).Scan(&v)
	return v, err
}

// TouchSessionVersion keeps an actively used login reserved for another 20 seconds.
func (r Repository) TouchSessionVersion(ctx context.Context, userID, version int64) error {
	_, err := r.DB.ExecContext(ctx, "UPDATE dbo.users SET active_session_until=DATEADD(second,20,SYSUTCDATETIME()) WHERE id=@p1 AND active_session_version=@p2 AND active_session_until>SYSUTCDATETIME()", userID, version)
	return err
}

func (r Repository) ReleaseSessionVersion(ctx context.Context, userID, version int64) error {
	_, err := r.DB.ExecContext(ctx, "UPDATE dbo.users SET active_session_version=0, active_session_until=NULL WHERE id=@p1 AND active_session_version=@p2", userID, version)
	return err
}

func (r Repository) IncrementSessionVersion(ctx context.Context, userID int64) error {
	_, err := r.DB.ExecContext(ctx, "UPDATE users SET session_version=ISNULL(session_version,0)+1, active_session_version=0, active_session_until=NULL WHERE id=@p1", userID)
	return err
}

func (r Repository) SetUserPermissions(ctx context.Context, userID int64, permissions map[string]string) error {
	if err := r.EnsureSchema(ctx); err != nil {
		return err
	}
	if _, err := r.DB.ExecContext(ctx, "DELETE FROM user_permissions WHERE user_id=@p1", userID); err != nil {
		return err
	}
	if _, err := r.DB.ExecContext(ctx, "DELETE FROM user_permission_modes WHERE user_id=@p1", userID); err != nil {
		return err
	}
	for key, mode := range permissions {
		if _, ok := PermissionLabel(key); !ok {
			continue
		}
		if mode != "view" {
			mode = "write"
		}
		if _, err := r.DB.ExecContext(ctx, "INSERT INTO user_permissions(user_id,permission_key) VALUES(@p1,@p2)", userID, key); err != nil {
			return err
		}
		if _, err := r.DB.ExecContext(ctx, "INSERT INTO user_permission_modes(user_id,permission_key,access_mode) VALUES(@p1,@p2,@p3)", userID, key, mode); err != nil {
			return err
		}
	}
	return nil
}

func (r Repository) PermissionWriteAllowed(ctx context.Context, userID int64, role, permissionKey string) (bool, error) {
	if role == "admin" {
		return true, nil
	}
	perms, err := r.Permissions(ctx, userID)
	if err != nil {
		return false, err
	}
	found := false
	for _, p := range perms {
		if p == permissionKey {
			found = true
			break
		}
	}
	if !found {
		return false, nil
	}
	modes, err := r.PermissionModes(ctx, userID)
	if err != nil {
		return false, err
	}
	return modes[permissionKey] != "view", nil
}

func (r Repository) MigrateLegacyPermissions(ctx context.Context) error {
	if err := r.EnsureSchema(ctx); err != nil {
		return err
	}
	var applied int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM permission_migration_state WHERE migration_key=@p1", "legacy_roles_to_permissions_v1").Scan(&applied); err != nil {
		return err
	}
	if applied > 0 {
		return nil
	}
	rows, err := r.DB.QueryContext(ctx, "SELECT id, role, ISNULL(production_access,0) FROM users")
	if err != nil {
		return err
	}
	defer rows.Close()
	legacy := map[string][]string{
		"viewer":     {"repair.dashboard", "repair.request_search", "repair.reports", "repair.maintenance", "repair.key_equipment", "repair.daily_inspection", "repair.preventive"},
		"requester":  {"repair.dashboard", "repair.request_create", "repair.request_search", "repair.reports", "repair.daily_inspection"},
		"reviewer":   {"repair.dashboard", "repair.request_search", "repair.request_review", "repair.reports", "repair.preventive", "repair.daily_inspection", "repair.maintenance", "repair.key_equipment"},
		"operator":   {"repair.dashboard", "repair.daily_inspection"},
		"production": AllPermissions(),
		"user":       {},
	}
	for rows.Next() {
		var id int64
		var role string
		var production bool
		if err := rows.Scan(&id, &role, &production); err != nil {
			return err
		}
		if role == "admin" {
			continue
		}
		var count int
		if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_permissions WHERE user_id=@p1", id).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			keys := append([]string(nil), legacy[role]...)
			if production {
				keys = append(keys, AllPermissions()...)
			}
			seen := map[string]bool{}
			for _, key := range keys {
				// This report is deliberately opt-in; a legacy production role must not
				// silently grant access to maintenance employee work details.
				if key == "repair.work_hours_report" {
					continue
				}
				if seen[key] {
					continue
				}
				seen[key] = true
				if _, err := r.DB.ExecContext(ctx, "INSERT INTO user_permissions(user_id,permission_key) VALUES(@p1,@p2)", id, key); err != nil {
					return err
				}
				if _, err := r.DB.ExecContext(ctx, "INSERT INTO user_permission_modes(user_id,permission_key,access_mode) VALUES(@p1,@p2,'write')", id, key); err != nil {
					return err
				}
			}
		}
		if role != "user" {
			if _, err := r.DB.ExecContext(ctx, "UPDATE users SET role='user' WHERE id=@p1", id); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = r.DB.ExecContext(ctx, "INSERT INTO permission_migration_state(migration_key) VALUES(@p1)", "legacy_roles_to_permissions_v1")
	return err
}

func (r Repository) ListProductionEmployees(ctx context.Context, unlinkedOnly bool) ([]ProductionEmployee, error) {
	query := "SELECT id,personnel_code,full_name,is_active,user_id FROM production_employees"
	if unlinkedOnly {
		query += " WHERE user_id IS NULL"
	}
	query += " ORDER BY personnel_code"
	rows, err := r.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProductionEmployee
	for rows.Next() {
		var e ProductionEmployee
		var active bool
		if err := rows.Scan(&e.ID, &e.PersonnelCode, &e.FullName, &active, &e.UserID); err != nil {
			return nil, err
		}
		e.IsActive = active
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r Repository) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := r.DB.QueryContext(ctx, "SELECT id,username,password_hash,ISNULL(full_name,''),role,is_active,production_access,ISNULL(session_version,0) FROM users ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var active, prod bool
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName, &u.Role, &active, &prod, &u.SessionVersion); err != nil {
			return nil, err
		}
		u.IsActive = active
		u.ProductionAccess = prod
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r Repository) CreateUser(ctx context.Context, username, password, fullName, role string, productionAccess bool) (int64, error) {
	username = strings.TrimSpace(username)
	fullName = strings.TrimSpace(fullName)
	if role != "admin" && role != "user" {
		return 0, fmt.Errorf("invalid role")
	}
	if username == "" || len(password) < 8 {
		return 0, fmt.Errorf("username is required and password must be at least 8 characters")
	}
	if role == "admin" {
		var n int
		if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='admin'").Scan(&n); err != nil {
			return 0, err
		}
		if n > 0 {
			return 0, fmt.Errorf("only one admin is allowed")
		}
	}
	var exists int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE username=@p1", username).Scan(&exists); err != nil {
		return 0, err
	}
	if exists > 0 {
		return 0, fmt.Errorf("username already exists")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return 0, err
	}
	_, err = r.DB.ExecContext(ctx, "INSERT INTO users(username,password_hash,full_name,role,production_access,created_at) VALUES(@p1,@p2,@p3,@p4,@p5,@p6)", username, hash, fullName, role, func() int {
		if productionAccess {
			return 1
		}
		return 0
	}(), time.Now().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	var id int64
	if err := r.DB.QueryRowContext(ctx, "SELECT id FROM users WHERE username=@p1", username).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}
