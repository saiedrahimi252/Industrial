package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type LoginSecurityStatus struct {
	Locked              bool
	PermanentlyDisabled bool
	LockedUntil         time.Time
}

func (r Repository) EnsureLoginSecuritySchema(ctx context.Context) error {
	for _, stmt := range []string{
		"IF COL_LENGTH('dbo.users','login_failed_attempts') IS NULL ALTER TABLE dbo.users ADD login_failed_attempts INT NOT NULL CONSTRAINT DF_users_login_failed_attempts DEFAULT 0",
		"IF COL_LENGTH('dbo.users','login_lockout_count') IS NULL ALTER TABLE dbo.users ADD login_lockout_count INT NOT NULL CONSTRAINT DF_users_login_lockout_count DEFAULT 0",
		"IF COL_LENGTH('dbo.users','login_locked_until') IS NULL ALTER TABLE dbo.users ADD login_locked_until DATETIME2 NULL",
		"IF COL_LENGTH('dbo.users','login_permanently_locked') IS NULL ALTER TABLE dbo.users ADD login_permanently_locked BIT NOT NULL CONSTRAINT DF_users_login_permanently_locked DEFAULT 0",
	} {
		if _, err := r.DB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("ensure login security schema: %w", err)
		}
	}
	return nil
}

func (r Repository) LoginSecurity(ctx context.Context, username string) (LoginSecurityStatus, error) {
	if err := r.EnsureLoginSecuritySchema(ctx); err != nil {
		return LoginSecurityStatus{}, err
	}
	var s LoginSecurityStatus
	var active bool
	var until sql.NullTime
	err := r.DB.QueryRowContext(ctx, "SELECT ISNULL(login_permanently_locked,0), ISNULL(is_active,1), login_locked_until FROM dbo.users WHERE username=@p1", strings.TrimSpace(username)).Scan(&s.PermanentlyDisabled, &active, &until)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if s.PermanentlyDisabled || !active {
		s.PermanentlyDisabled = true
		s.Locked = true
		return s, nil
	}
	if until.Valid && until.Time.After(time.Now().UTC()) {
		s.Locked = true
		s.LockedUntil = until.Time.UTC()
	}
	return s, nil
}

func (r Repository) RecordLoginFailure(ctx context.Context, username string) (LoginSecurityStatus, error) {
	if err := r.EnsureLoginSecuritySchema(ctx); err != nil {
		return LoginSecurityStatus{}, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return LoginSecurityStatus{}, err
	}
	defer tx.Rollback()
	var id int64
	var failed, lockouts int
	var active, permanent bool
	var until sql.NullTime
	err = tx.QueryRowContext(ctx, "SELECT id, ISNULL(login_failed_attempts,0), ISNULL(login_lockout_count,0), ISNULL(is_active,1), ISNULL(login_permanently_locked,0), login_locked_until FROM dbo.users WITH (UPDLOCK, ROWLOCK) WHERE username=@p1", strings.TrimSpace(username)).Scan(&id, &failed, &lockouts, &active, &permanent, &until)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginSecurityStatus{}, nil
	}
	if err != nil {
		return LoginSecurityStatus{}, err
	}
	if permanent || !active {
		return LoginSecurityStatus{Locked: true, PermanentlyDisabled: true}, nil
	}
	now := time.Now().UTC()
	if until.Valid && until.Time.After(now) {
		return LoginSecurityStatus{Locked: true, LockedUntil: until.Time.UTC()}, nil
	}
	if until.Valid {
		failed = 0
	}
	failed++
	if failed >= 5 {
		failed = 0
		lockouts++
		if lockouts == 1 {
			untilTime := now.Add(15 * time.Minute)
			_, err = tx.ExecContext(ctx, "UPDATE dbo.users SET login_failed_attempts=0, login_lockout_count=@p1, login_locked_until=@p2 WHERE id=@p3", lockouts, untilTime, id)
			if err != nil {
				return LoginSecurityStatus{}, err
			}
			if err = tx.Commit(); err != nil {
				return LoginSecurityStatus{}, err
			}
			return LoginSecurityStatus{Locked: true, LockedUntil: untilTime}, nil
		}
		_, err = tx.ExecContext(ctx, "UPDATE dbo.users SET login_failed_attempts=0, login_lockout_count=@p1, login_locked_until=NULL, login_permanently_locked=1, is_active=0, session_version=ISNULL(session_version,0)+1 WHERE id=@p2", lockouts, id)
		if err != nil {
			return LoginSecurityStatus{}, err
		}
		if err = tx.Commit(); err != nil {
			return LoginSecurityStatus{}, err
		}
		return LoginSecurityStatus{Locked: true, PermanentlyDisabled: true}, nil
	}
	_, err = tx.ExecContext(ctx, "UPDATE dbo.users SET login_failed_attempts=@p1, login_locked_until=NULL WHERE id=@p2", failed, id)
	if err != nil {
		return LoginSecurityStatus{}, err
	}
	if err = tx.Commit(); err != nil {
		return LoginSecurityStatus{}, err
	}
	return LoginSecurityStatus{}, nil
}

func (r Repository) ClearLoginFailures(ctx context.Context, username string) error {
	if err := r.EnsureLoginSecuritySchema(ctx); err != nil {
		return err
	}
	_, err := r.DB.ExecContext(ctx, "UPDATE dbo.users SET login_failed_attempts=0, login_locked_until=NULL WHERE username=@p1 AND ISNULL(login_permanently_locked,0)=0", strings.TrimSpace(username))
	return err
}

func (r Repository) AdminUnlockUser(ctx context.Context, userID int64, active bool) error {
	if err := r.EnsureLoginSecuritySchema(ctx); err != nil {
		return err
	}
	if active {
		_, err := r.DB.ExecContext(ctx, "UPDATE dbo.users SET is_active=1, login_failed_attempts=0, login_lockout_count=0, login_locked_until=NULL, login_permanently_locked=0, session_version=ISNULL(session_version,0)+1 WHERE id=@p1", userID)
		return err
	}
	_, err := r.DB.ExecContext(ctx, "UPDATE dbo.users SET is_active=0, session_version=ISNULL(session_version,0)+1 WHERE id=@p1", userID)
	return err
}
