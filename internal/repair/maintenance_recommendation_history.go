package repair

import (
	"context"
	"database/sql"
	"math"
)

func ensureMaintenanceRecommendationHistory(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, \`IF OBJECT_ID(N'dbo.maintenance_recommendation_history', N'U') IS NULL
BEGIN
	CREATE TABLE dbo.maintenance_recommendation_history (
		id BIGINT IDENTITY(1,1) PRIMARY KEY,
		device_cod NVARCHAR(100) NOT NULL,
		component_id BIGINT NOT NULL CONSTRAINT DF_maintenance_recommendation_history_component_id DEFAULT (0),
		component_name NVARCHAR(200) NOT NULL,
		baseline_date NVARCHAR(10) NOT NULL DEFAULT '',
		recommended_date NVARCHAR(10) NOT NULL DEFAULT '',
		recommended_interval_days INT NOT NULL,
		failure_count INT NOT NULL,
		average_interval_days FLOAT NULL,
		trend NVARCHAR(50) NOT NULL DEFAULT '',
		risk_level NVARCHAR(20) NOT NULL DEFAULT '',
		reason NVARCHAR(1000) NOT NULL DEFAULT '',
		recorded_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
	);
	END;
IF OBJECT_ID(N'dbo.maintenance_recommendation_history', N'U') IS NOT NULL
	AND NOT EXISTS (SELECT 1 FROM sys.indexes WHERE object_id=OBJECT_ID(N'dbo.maintenance_recommendation_history') AND name=N'IX_maintenance_recommendation_history_device_component')
BEGIN
	CREATE INDEX IX_maintenance_recommendation_history_device_component
		ON dbo.maintenance_recommendation_history(device_cod, component_id, id DESC);
END\`);
	return err
}

func recordMaintenanceRecommendationHistory(ctx context.Context, db *sql.DB, rows []maintenanceRecommendation) error {
	if err := ensureMaintenanceRecommendationHistory(ctx, db); err != nil {
		return err
	}
	for _, row := range rows {
		var baseline, recommended, trend, risk, reason string
		var intervalDays, failureCount int
		var average sql.NullFloat64
		err := db.QueryRowContext(ctx, \`SELECT TOP 1 baseline_date, recommended_date,
			recommended_interval_days, failure_count, average_interval_days,
			ISNULL(trend,''), ISNULL(risk_level,''), ISNULL(reason,'')
			FROM dbo.maintenance_recommendation_history
			WHERE device_cod=@p1 AND component_id=@p2 AND component_name=@p3
			ORDER BY id DESC\`, row.Cod, row.ComponentID, row.ComponentName).
			Scan(&baseline, &recommended, &intervalDays, &failureCount, &average, &trend, &risk, &reason)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		sameAverage := !average.Valid && row.AverageInterval == nil
		if average.Valid && row.AverageInterval != nil {
			if current, ok := row.AverageInterval.(float64); ok {
				sameAverage = math.Abs(average.Float64-current) < 0.01
			}
		}
		if err == nil && baseline == row.BaselineDate && recommended == row.RecommendedDate &&
			intervalDays == row.RecommendedIntervalDays && failureCount == row.FailureCount &&
			sameAverage && trend == row.Trend && risk == row.RiskLevel && reason == row.Basis {
			continue
		}
		if _, err := db.ExecContext(ctx, \`INSERT INTO dbo.maintenance_recommendation_history
			(device_cod, component_id, component_name, baseline_date, recommended_date,
			 recommended_interval_days, failure_count, average_interval_days, trend, risk_level, reason)
			VALUES (@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11)\`,
			row.Cod, row.ComponentID, row.ComponentName, row.BaselineDate, row.RecommendedDate,
			row.RecommendedIntervalDays, row.FailureCount, row.AverageInterval, row.Trend, row.RiskLevel, row.Basis); err != nil {
			return err
		}
	}
	return nil
}
