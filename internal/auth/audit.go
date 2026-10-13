package auth

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"
)

type AuditRepository struct{ DB *sql.DB }

func (a AuditRepository) EnsureSchema(ctx context.Context) error {
	_, err := a.DB.ExecContext(ctx, `IF OBJECT_ID('dbo.audit_log','U') IS NULL
	BEGIN
		CREATE TABLE dbo.audit_log (
			id INT IDENTITY(1,1) PRIMARY KEY,
			user_id BIGINT,
			username NVARCHAR(MAX),
			action NVARCHAR(MAX) NOT NULL,
			event_time NVARCHAR(MAX) NOT NULL,
			ip_address NVARCHAR(MAX),
			user_agent NVARCHAR(MAX)
		)
	END`)
	if err != nil {
		return fmt.Errorf("ensure audit schema: %w", err)
	}
	return nil
}

func (a AuditRepository) Record(ctx context.Context, userID int64, username, action string, r *http.Request) error {
	if a.DB == nil {
		return fmt.Errorf("audit database is nil")
	}
	if err := a.EnsureSchema(ctx); err != nil {
		return err
	}
	if r == nil {
		return fmt.Errorf("audit request is nil")
	}
	ua := r.UserAgent()
	if len(ua) > 500 {
		ua = ua[:500]
	}
	_, err := a.DB.ExecContext(ctx,
		"INSERT INTO audit_log (user_id, username, action, event_time, ip_address, user_agent) VALUES (@p1,@p2,@p3,@p4,@p5,@p6)",
		userID, username, action, time.Now().Format(time.RFC3339Nano), r.RemoteAddr, ua)
	return err
}
