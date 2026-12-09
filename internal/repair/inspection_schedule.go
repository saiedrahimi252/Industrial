package repair

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
)

type DeviceInspectionScheduleItem struct {
	ID             int64
	Title          string
	DueDate        string
	IntervalText   string
	InspectionType string
	Discipline     string
	StatusLabel    string
	FormURL        string
}

func ensureInspectionScheduleSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `IF OBJECT_ID(N'dbo.device_inspection_schedule', N'U') IS NULL
BEGIN
 CREATE TABLE dbo.device_inspection_schedule (
  id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
  device_cod NVARCHAR(100) NOT NULL,
  source_key NVARCHAR(450) NOT NULL,
  source_type NVARCHAR(30) NOT NULL,
  title NVARCHAR(500) NOT NULL,
  inspection_type NVARCHAR(30) NOT NULL,
  due_date NVARCHAR(10) NOT NULL,
  interval_days INT NOT NULL CONSTRAINT DF_device_inspection_schedule_interval_days DEFAULT (0),
  interval_text NVARCHAR(50) NOT NULL DEFAULT N'',
  status NVARCHAR(20) NOT NULL CONSTRAINT DF_device_inspection_schedule_status DEFAULT (N'planned'),
  last_synced_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(),
  completed_inspection_id BIGINT NULL,
  completed_at DATETIME2 NULL,
  created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
 )
END
IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE object_id=OBJECT_ID(N'dbo.device_inspection_schedule') AND name=N'UX_device_inspection_schedule_source_due')
 CREATE UNIQUE INDEX UX_device_inspection_schedule_source_due ON dbo.device_inspection_schedule(device_cod,source_key,due_date)
IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE object_id=OBJECT_ID(N'dbo.device_inspection_schedule') AND name=N'IX_device_inspection_schedule_device_status')
 CREATE INDEX IX_device_inspection_schedule_device_status ON dbo.device_inspection_schedule(device_cod,status,due_date)`)
	return err
}

func inspectionScheduleIdentity(rec maintenanceRecommendation) (sourceType, sourceKey, title, inspectionType string) {
	rawTitle := strings.TrimSpace(rec.ComponentName)
	discipline := strings.TrimSpace(rec.Discipline)
	if discipline != "برق" && discipline != "مکانیک" {
		discipline = "نامشخص"
	}
	title = discipline + " | " + rawTitle
	if runes := []rune(title); len(runes) > 500 {
		title = string(runes[:500])
	}
	inspectionType = strings.TrimSpace(rec.Type)
	switch {
	case inspectionType == "پیشگیرانه", inspectionType == "پیش‌بینانه", inspectionType == "هر دو":
	case strings.Contains(inspectionType, "پیشگیرانه") && strings.Contains(inspectionType, "پیش‌بینانه"):
		inspectionType = "هر دو"
	default:
		inspectionType = "پیشگیرانه"
	}
	if strings.HasPrefix(rawTitle, "خرابی تکراری:") {
		sourceType = "failure"
		fault := strings.TrimSpace(strings.TrimPrefix(rawTitle, "خرابی تکراری:"))
		hash := sha256.Sum256([]byte(norm(fault)))
		sourceKey = "failure:" + hex.EncodeToString(hash[:]) + "|discipline:" + discipline
		return
	}
	if rec.ComponentID > 0 {
		sourceType = "component"
		sourceKey = fmt.Sprintf("component:%d|discipline:%s", rec.ComponentID, discipline)
		return
	}
	sourceType = "device"
	sourceKey = "device:base|discipline:" + discipline
	return
}


func inspectionDisciplineBaseline(ctx context.Context, db *sql.DB, cod, discipline string, fallback time.Time) (time.Time, error) {
	var groupVisit sql.NullString
	err := db.QueryRowContext(ctx, `SELECT TOP 1 tarikh
FROM dbo.bazdid_pishgirane
WHERE kod_dastgah=@p1 AND inspection_discipline=@p2 AND ISNULL(tarikh,'')<>''
ORDER BY tarikh DESC,id DESC`, cod, discipline).Scan(&groupVisit)
	if err != nil && err != sql.ErrNoRows {
		return time.Time{}, err
	}
	if groupVisit.Valid {
		if parsed, ok := jalali.ParseJalaliDate(groupVisit.String); ok {
			return *parsed, nil
		}
	}
	prefix := "device:base|discipline:" + discipline + "|%"
	var completedAt sql.NullTime
	err := db.QueryRowContext(ctx, `SELECT TOP 1 completed_at
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND source_key LIKE @p2 AND status=N'completed' AND completed_at IS NOT NULL
ORDER BY completed_at DESC,id DESC`, cod, prefix).Scan(&completedAt)
	if err != nil && err != sql.ErrNoRows {
		return time.Time{}, err
	}
	if completedAt.Valid {
		return completedAt.Time, nil
	}
	var dueDate sql.NullString
	var intervalDays sql.NullInt64
	err = db.QueryRowContext(ctx, `SELECT TOP 1 due_date,interval_days
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND source_key LIKE @p2 AND status IN (N'planned',N'due')
ORDER BY created_at DESC,id DESC`, cod, prefix).Scan(&dueDate, &intervalDays)
	if err != nil && err != sql.ErrNoRows {
		return time.Time{}, err
	}
	if dueDate.Valid && intervalDays.Valid && intervalDays.Int64 > 0 {
		if parsed, ok := jalali.ParseJalaliDate(dueDate.String); ok {
			return parsed.AddDate(0, 0, -int(intervalDays.Int64)), nil
		}
	}
	var legacyVisit sql.NullString
	err = db.QueryRowContext(ctx, `SELECT TOP 1 tarikh
FROM dbo.bazdid_pishgirane
WHERE kod_dastgah=@p1 AND (inspection_discipline IS NULL OR LTRIM(RTRIM(inspection_discipline))=N'') AND ISNULL(tarikh,'')<>''
ORDER BY tarikh DESC,id DESC`, cod).Scan(&legacyVisit)
	if err != nil && err != sql.ErrNoRows {
		return time.Time{}, err
	}
	if legacyVisit.Valid {
		if parsed, ok := jalali.ParseJalaliDate(legacyVisit.String); ok {
			return *parsed, nil
		}
	}
	var categorizedVisits int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(1) FROM dbo.bazdid_pishgirane WHERE kod_dastgah=@p1 AND ISNULL(inspection_discipline,N'')<>N''`, cod).Scan(&categorizedVisits); err != nil {
		return time.Time{}, err
	}
	if categorizedVisits > 0 {
		if today, ok := jalali.ParseJalaliDate(jalali.TodayString()); ok {
			return *today, nil
		}
	}
	return fallback, nil
}

func inspectionScheduleTypes(inspectionType string) []string {
	if inspectionType == "پیشگیرانه" || inspectionType == "پیش‌بینانه" || inspectionType == "هر دو" {
		return []string{inspectionType}
	}
	return []string{"پیشگیرانه"}
}

func inspectionScheduleStatus(dueDate, today string) string {
	if dueDate <= today {
		return "due"
	}
	return "planned"
}

// A completed recurring-failure visit starts a fresh inspection interval. The
// original fault-derived due date remains the minimum; a late inspection cannot
// cause the next appointment to be scheduled in the past.
func nextFailureScheduleDate(recommendationDate string, completedAt sql.NullTime, intervalDays int) string {
	if !completedAt.Valid || intervalDays < 1 {
		return recommendationDate
	}
	recommended, ok := jalali.ParseJalaliDate(recommendationDate)
	if !ok {
		return recommendationDate
	}
	nextAfterInspection := completedAt.Time.AddDate(0, 0, intervalDays)
	if nextAfterInspection.After(*recommended) {
		return jalaliDateString(nextAfterInspection)
	}
	return recommendationDate
}

func syncDeviceInspectionSchedule(ctx context.Context, db *sql.DB) error {
	if err := ensureInspectionScheduleSchema(ctx, db); err != nil {
		return fmt.Errorf("ensure inspection schedule schema: %w", err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://localhost/", nil).WithContext(ctx)
	recommendations, err := calculateMaintenanceRecommendations(req, db)
	if err != nil {
		return fmt.Errorf("calculate maintenance recommendations: %w", err)
	}
	today := jalali.TodayString()
	runAt := time.Now().UTC()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range recommendations {
		dueDate := strings.TrimSpace(rec.RecommendedDate)
		if _, ok := jalali.ParseJalaliDate(dueDate); !ok {
			continue
		}
		sourceType, baseKey, title, inspectionType := inspectionScheduleIdentity(rec)
		if baseKey == "" || title == "" {
			continue
		}
		intervalDays := rec.RecommendedIntervalDays
		if intervalDays < 1 {
			intervalDays = 1
		}
		if sourceType == "failure" {
			var lastCompleted sql.NullTime
			err := tx.QueryRowContext(ctx, `SELECT TOP 1 completed_at
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND source_key LIKE @p2 AND status=N'completed' AND completed_at IS NOT NULL
ORDER BY completed_at DESC,id DESC`, rec.Cod, baseKey+"|%").Scan(&lastCompleted)
			if err != nil && err != sql.ErrNoRows {
				return fmt.Errorf("read completed failure schedule for device %s: %w", rec.Cod, err)
			}
			dueDate = nextFailureScheduleDate(dueDate, lastCompleted, intervalDays)
		}
		intervalText := strings.TrimSpace(rec.RecommendedIntervalText)
		if intervalText == "" {
			intervalText = fmt.Sprintf("%d روز", intervalDays)
		}
		status := inspectionScheduleStatus(dueDate, today)
		for _, scheduledType := range inspectionScheduleTypes(inspectionType) {
			sourceKey := baseKey + "|" + dueDate + "|" + scheduledType
			res, err := tx.ExecContext(ctx, `UPDATE dbo.device_inspection_schedule
SET title=@p1,source_type=@p2,inspection_type=@p3,interval_days=@p4,interval_text=@p5,
    status=CASE WHEN status=N'completed' THEN status ELSE @p6 END,last_synced_at=@p7
WHERE device_cod=@p8 AND source_key=@p9 AND due_date=@p10`,
				title, sourceType, scheduledType, intervalDays, intervalText, status, runAt, rec.Cod, sourceKey, dueDate)
			if err != nil {
				return fmt.Errorf("update schedule for device %s: %w", rec.Cod, err)
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if affected == 0 {
				if _, err := tx.ExecContext(ctx, `INSERT INTO dbo.device_inspection_schedule
(device_cod,source_key,source_type,title,inspection_type,due_date,interval_days,interval_text,status,last_synced_at)
VALUES(@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10)`,
					rec.Cod, sourceKey, sourceType, title, scheduledType, dueDate, intervalDays, intervalText, status, runAt); err != nil {
					return fmt.Errorf("insert schedule for device %s: %w", rec.Cod, err)
				}
			}
		}
	}
	// A source removed from the current plan is cancelled, never deleted. Completed
	// rows are immutable history and are deliberately excluded.
	if _, err := tx.ExecContext(ctx, `UPDATE dbo.device_inspection_schedule
SET status=N'cancelled',last_synced_at=@p1
WHERE status IN (N'planned',N'due') AND last_synced_at < @p1`, runAt); err != nil {
		return fmt.Errorf("cancel obsolete inspection schedules: %w", err)
	}
	return tx.Commit()
}

func listDeviceInspectionSchedule(ctx context.Context, db *sql.DB, cod, deviceName string) ([]DeviceInspectionScheduleItem, error) {
	if err := ensureInspectionScheduleSchema(ctx, db); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT TOP 100 id,title,due_date,interval_text,status,inspection_type,source_type,source_key
FROM dbo.device_inspection_schedule
WHERE device_cod=@p1 AND status IN (N'planned',N'due')
ORDER BY due_date,id`, cod)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]DeviceInspectionScheduleItem, 0)
	today := jalali.TodayString()
	for rows.Next() {
		var item DeviceInspectionScheduleItem
		var status, sourceType, sourceKey string
		if err := rows.Scan(&item.ID, &item.Title, &item.DueDate, &item.IntervalText, &status, &item.InspectionType, &sourceType, &sourceKey); err != nil {
			return nil, err
		}
		switch status {
		case "due":
			if item.DueDate < today {
				item.StatusLabel = "عقب‌افتاده"
			} else {
				item.StatusLabel = "موعد رسیده"
			}
		default:
			item.StatusLabel = "برنامه‌ریزی‌شده"
		}
		q := url.Values{}
		q.Set("cod", cod)
		q.Set("name", deviceName)
		formType := item.InspectionType
		if formType == "هر دو" {
			formType = "پیشگیرانه"
		}
		q.Set("type", formType)
		q.Set("schedule_id", strconv.FormatInt(item.ID, 10))
		parts := strings.Split(sourceKey, "|")
		if len(parts) > 1 && strings.HasPrefix(parts[1], "discipline:") {
			item.Discipline = strings.TrimPrefix(parts[1], "discipline:")
		}
		q.Set("discipline", item.Discipline)
		if sourceType == "component" {
			componentPart := strings.TrimPrefix(strings.SplitN(sourceKey, "|", 2)[0], "component:")
			if _, err := strconv.ParseInt(componentPart, 10, 64); err == nil {
				q.Set("components", componentPart)
			}
		}
		if sourceType == "failure" {
			q.Set("notes", "بازدید پیگیری خرابی تکراری: "+strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(item.Title, item.Discipline+" | "), "خرابی تکراری:")))
		}
		item.FormURL = "/inspections/preventive/new?" + q.Encode()
		items = append(items, item)
	}
	return items, rows.Err()
}

// RunInspectionScheduleSync performs an initial synchronization and then refreshes
// every active tenant once per day. Each tenant is isolated so one unavailable
// company database does not stop scheduling for the others.
func RunInspectionScheduleSync(ctx context.Context, tenants tenant.Repository) {
	syncAll := func() {
		companies, err := tenants.ListCompanies(ctx)
		if err != nil {
			log.Printf("inspection schedule: cannot list companies: %v", err)
			return
		}
		for _, company := range companies {
			if !tenants.Allowed(&company, time.Now()) {
				continue
			}
			companyCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			db, err := tenants.ConfiguredCompanyDB(companyCtx, company.DBName)
			if err == nil {
				err = syncDeviceInspectionSchedule(companyCtx, db)
			}
			cancel()
			if err != nil {
				log.Printf("inspection schedule sync failed for company %q (%s): %v", company.Name, company.DBName, err)
			} else {
				log.Printf("inspection schedule synchronized for company %q (%s)", company.Name, company.DBName)
			}
		}
	}
	syncAll()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			syncAll()
		}
	}
}
