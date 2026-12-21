package repair

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/web"
)

// mtbfProblemDeviceName supports both registered devices and legacy devices
// that appear only in the repair-request history.
func mtbfProblemDeviceName(ctx context.Context, db *sql.DB, code string) (string, error) {
	var name string
	err := db.QueryRowContext(ctx, "SELECT name FROM dastgahjadid WHERE cod=@p1", code).Scan(&name)
	if err == sql.ErrNoRows {
		err = db.QueryRowContext(ctx, "SELECT MAX(ISNULL(namdastgah,'')) FROM data WHERE codedastgah=@p1", code).Scan(&name)
	}
	if err == nil && strings.TrimSpace(name) == "" {
		return "", sql.ErrNoRows
	}
	return name, err
}

// legacyMTBFProblemDefaultFields supplies editable defaults for a new 8D report.
// Defaults are applied only when creating a new report, so users can clear N/A
// and saved empty values remain empty when an existing report is reopened.
func legacyMTBFProblemDefaultFields() map[string]string {
	fields := map[string]string{}
	textFields := []string{
		"f_requester", "f_shift", "f_problem_description",
		"f_process_plan", "f_occurrence_point", "f_standard", "f_deviation",
		"f_frequency", "f_affected_areas", "f_unplanned_event",
		"f_cause_materials", "f_cause_people", "f_cause_resources",
		"f_cause_environment", "f_cause_machine", "f_cause_method",
		"f_cause_measurement", "f_direct_cause_summary",
		"f_why_1", "f_why_2", "f_why_3", "f_why_4", "f_why_5",
		"f_root_cause", "f_rpn", "f_selected_solution",
		"f_distribution", "f_team_members", "f_closure_date",
		"f_containment_action_1", "f_containment_action_2", "f_containment_action_3",
		"f_containment_owner_1", "f_containment_owner_2", "f_containment_owner_3",
		"f_containment_date_1", "f_containment_date_2", "f_containment_date_3",
		"f_containment_status_1", "f_containment_status_2", "f_containment_status_3",
		"f_action_1", "f_action_2", "f_action_3", "f_action_4",
		"f_action_owner_1", "f_action_owner_2", "f_action_owner_3", "f_action_owner_4",
		"f_action_due_1", "f_action_due_2", "f_action_due_3", "f_action_due_4",
		"f_action_evidence_1", "f_action_evidence_2", "f_action_evidence_3", "f_action_evidence_4",
	}
	for _, key := range textFields {
		fields[key] = "N/A"
	}
	fields["f_detection_source"] = "نگهداری و تعمیرات"
	for i, status := range []string{"شناسایی شده", "پیاده‌سازی شده", "بازخورد گرفته شده", "بسته شده"} {
		fields[fmt.Sprintf("f_action_status_%d", i+1)] = status
	}
	return fields
}

// MTBFProblem opens and persists an FM 073 / 8D problem-solving report.
// The report is stored in the currently selected company's operational database.
func (h LegacyPageHandler) MTBFProblem(w http.ResponseWriter, r *http.Request) {
	db, s, err := h.db(r)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if !legacyAllowed(s, "repair.reports") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodPost && s.PermissionModes["repair.reports"] == "view" {
		http.Error(w, "این دسترسی فقط برای مشاهده است", http.StatusForbidden)
		return
	}

	pathID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/reports/mtbf/problem/"), "/")
	reportID := int64(0)
	if pathID != "" && pathID != "new" {
		reportID, err = strconv.ParseInt(pathID, 10, 64)
		if err != nil || reportID <= 0 {
			http.NotFound(w, r)
			return
		}
	}

	type reportView struct {
		ID, DeviceCode, DeviceName, MetricType, MetricLabel string
		MetricValue, TargetValue, AcceptanceValue           string
		PeriodFrom, PeriodTo, DailyHours, ReportDate        string
		Fields                                              map[string]string
		CSRFToken, Saved                                    string
	}
	view := reportView{Fields: map[string]string{}, ReportDate: jalali.TodayString()}
	view.CSRFToken = s.CSRFToken

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "فرم ارسالی قابل خواندن نیست", http.StatusBadRequest)
			return
		}
		view.DeviceCode = strings.TrimSpace(r.FormValue("device_cod"))
		view.MetricType = strings.TrimSpace(r.FormValue("metric_type"))
		if view.DeviceCode == "" || (view.MetricType != "mttr" && view.MetricType != "mtbf") {
			http.Error(w, "دستگاه یا شاخص گزارش نامعتبر است", http.StatusBadRequest)
			return
		}
		if view.DeviceName, err = mtbfProblemDeviceName(r.Context(), db, view.DeviceCode); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "دستگاه انتخاب‌شده وجود ندارد", http.StatusNotFound)
			} else {
				http.Error(w, "خطا در بررسی دستگاه", http.StatusInternalServerError)
			}
			return
		}
		view.MetricValue = strings.TrimSpace(r.FormValue("metric_value"))
		view.TargetValue = strings.TrimSpace(r.FormValue("target_value"))
		view.AcceptanceValue = strings.TrimSpace(r.FormValue("acceptance_value"))
		view.PeriodFrom = strings.TrimSpace(r.FormValue("period_from"))
		view.PeriodTo = strings.TrimSpace(r.FormValue("period_to"))
		view.DailyHours = strings.TrimSpace(r.FormValue("daily_hours"))
		view.ReportDate = strings.TrimSpace(r.FormValue("report_date"))
		if view.ReportDate == "" {
			view.ReportDate = jalali.TodayString()
		}
		for key, values := range r.PostForm {
			if strings.HasPrefix(key, "f_") && len(values) > 0 {
				view.Fields[key] = values[0]
			}
		}
		if (view.PeriodFrom != "" && !validLegacyJalaliDate(view.PeriodFrom)) || (view.PeriodTo != "" && !validLegacyJalaliDate(view.PeriodTo)) {
			http.Error(w, "بازه تاریخ فرم نامعتبر است", http.StatusBadRequest)
			return
		}
		if view.PeriodFrom != "" && view.PeriodTo != "" {
			start, okStart := jalali.ParseJalaliDate(view.PeriodFrom)
			end, okEnd := jalali.ParseJalaliDate(view.PeriodTo)
			if !okStart || !okEnd || end.Before(*start) {
				http.Error(w, "تاریخ پایان فرم نباید قبل از تاریخ شروع باشد", http.StatusBadRequest)
				return
			}
		}
		if status := strings.TrimSpace(view.Fields["f_workflow_status"]); status == "تکمیل‌شده" {
			view.Fields["f_workflow_status"] = status
		} else {
			view.Fields["f_workflow_status"] = "در حال بررسی"
		}
		payload, marshalErr := json.Marshal(view.Fields)
		if marshalErr != nil {
			http.Error(w, "ساخت اطلاعات فرم ناموفق بود", http.StatusInternalServerError)
			return
		}
		userName := strings.TrimSpace(s.FullName)
		if userName == "" {
			userName = s.Username
		}
		tx, txErr := db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
		if txErr != nil {
			http.Error(w, "شروع ذخیره گزارش ناموفق بود", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback()

		var duplicateID int64
		duplicateErr := tx.QueryRowContext(r.Context(), `SELECT TOP 1 id FROM dbo.mtbf_problem_reports WITH (UPDLOCK,HOLDLOCK)
			WHERE device_cod=@p1 AND metric_type=@p2 AND ISNULL(period_from,'')=@p3 AND ISNULL(period_to,'')=@p4 AND id<>@p5
			ORDER BY id DESC`, view.DeviceCode, view.MetricType, view.PeriodFrom, view.PeriodTo, reportID).Scan(&duplicateID)
		if duplicateErr != nil && duplicateErr != sql.ErrNoRows {
			http.Error(w, "بررسی فرم تکراری ناموفق بود", http.StatusInternalServerError)
			return
		}
		if duplicateErr == nil {
			http.Error(w, "برای این دستگاه، شاخص و بازه زمانی قبلاً فرم 8D ثبت شده است؛ فرم موجود را باز کنید", http.StatusConflict)
			return
		}

		if reportID > 0 {
			var existingCode string
			if err := tx.QueryRowContext(r.Context(), "SELECT device_cod FROM dbo.mtbf_problem_reports WHERE id=@p1", reportID).Scan(&existingCode); err != nil || existingCode != view.DeviceCode {
				http.Error(w, "گزارش موردنظر یافت نشد", http.StatusNotFound)
				return
			}
			_, err = tx.ExecContext(r.Context(), `UPDATE dbo.mtbf_problem_reports SET device_name=@p1,metric_type=@p2,metric_value=@p3,target_value=@p4,acceptance_value=@p5,period_from=@p6,period_to=@p7,daily_hours=@p8,report_date=@p9,form_data=@p10,updated_by_user_id=@p11,updated_by_name=@p12,updated_at=SYSUTCDATETIME() WHERE id=@p13`,
				view.DeviceName, view.MetricType, view.MetricValue, view.TargetValue, view.AcceptanceValue, view.PeriodFrom, view.PeriodTo, view.DailyHours, view.ReportDate, string(payload), s.UserID, userName, reportID)
		} else {
			err = tx.QueryRowContext(r.Context(), `INSERT INTO dbo.mtbf_problem_reports
				(device_cod,device_name,metric_type,metric_value,target_value,acceptance_value,period_from,period_to,daily_hours,report_date,form_data,created_by_user_id,created_by_name,updated_by_user_id,updated_by_name)
				OUTPUT INSERTED.id VALUES (@p1,@p2,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p12,@p13)`,
				view.DeviceCode, view.DeviceName, view.MetricType, view.MetricValue, view.TargetValue, view.AcceptanceValue, view.PeriodFrom, view.PeriodTo, view.DailyHours, view.ReportDate, string(payload), s.UserID, userName).Scan(&reportID)
		}
		if err != nil {
			http.Error(w, "ذخیره گزارش ناموفق بود", http.StatusInternalServerError)
			return
		}
		if err = tx.Commit(); err != nil {
			http.Error(w, "نهایی‌سازی ذخیره گزارش ناموفق بود", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/reports/mtbf/problem/%d?saved=1", reportID), http.StatusSeeOther)
		return
	}

	if reportID > 0 {
		var metricType, payload string
		err = db.QueryRowContext(r.Context(), `SELECT device_cod,device_name,metric_type,metric_value,target_value,acceptance_value,period_from,period_to,daily_hours,report_date,form_data
			FROM dbo.mtbf_problem_reports WHERE id=@p1`, reportID).Scan(
			&view.DeviceCode, &view.DeviceName, &metricType, &view.MetricValue, &view.TargetValue, &view.AcceptanceValue,
			&view.PeriodFrom, &view.PeriodTo, &view.DailyHours, &view.ReportDate, &payload)
		if err != nil {
			if err == sql.ErrNoRows {
				http.NotFound(w, r)
			} else {
				http.Error(w, "خواندن گزارش ناموفق بود", http.StatusInternalServerError)
			}
			return
		}
		view.ID = strconv.FormatInt(reportID, 10)
		view.MetricType = metricType
		if err := json.Unmarshal([]byte(payload), &view.Fields); err != nil {
			view.Fields = map[string]string{}
		}
		for i, status := range []string{"شناسایی شده", "پیاده‌سازی شده", "بازخورد گرفته شده", "بسته شده"} {
			key := fmt.Sprintf("f_action_status_%d", i+1)
			if strings.TrimSpace(view.Fields[key]) == "" {
				view.Fields[key] = status
			}
		}
		if strings.TrimSpace(view.Fields["f_workflow_status"]) != "تکمیل‌شده" {
			view.Fields["f_workflow_status"] = "در حال بررسی"
		}
	} else {
		view.DeviceCode = strings.TrimSpace(r.URL.Query().Get("device_cod"))
		view.MetricType = strings.TrimSpace(r.URL.Query().Get("metric"))
		if view.MetricType != "mttr" && view.MetricType != "mtbf" {
			http.Error(w, "نوع شاخص نامعتبر است", http.StatusBadRequest)
			return
		}
		if view.DeviceCode == "" {
			http.Error(w, "کد دستگاه مشخص نشده است", http.StatusBadRequest)
			return
		}
		if view.DeviceName, err = mtbfProblemDeviceName(r.Context(), db, view.DeviceCode); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "دستگاه انتخاب‌شده وجود ندارد", http.StatusNotFound)
			} else {
				http.Error(w, "خطا در خواندن دستگاه", http.StatusInternalServerError)
			}
			return
		}
		view.MetricValue = r.URL.Query().Get("metric_value")
		view.TargetValue = r.URL.Query().Get("target_value")
		view.AcceptanceValue = r.URL.Query().Get("acceptance_value")
		view.PeriodFrom = r.URL.Query().Get("period_from")
		view.PeriodTo = r.URL.Query().Get("period_to")
		view.DailyHours = r.URL.Query().Get("daily_hours")
		if (view.PeriodFrom != "" && !validLegacyJalaliDate(view.PeriodFrom)) || (view.PeriodTo != "" && !validLegacyJalaliDate(view.PeriodTo)) {
			http.Error(w, "بازه تاریخ فرم نامعتبر است", http.StatusBadRequest)
			return
		}
		if view.PeriodFrom != "" && view.PeriodTo != "" {
			start, okStart := jalali.ParseJalaliDate(view.PeriodFrom)
			end, okEnd := jalali.ParseJalaliDate(view.PeriodTo)
			if !okStart || !okEnd || end.Before(*start) {
				http.Error(w, "تاریخ پایان فرم نباید قبل از تاریخ شروع باشد", http.StatusBadRequest)
				return
			}
		}
		var existingID int64
		existingErr := db.QueryRowContext(r.Context(), `SELECT TOP 1 id FROM dbo.mtbf_problem_reports
			WHERE device_cod=@p1 AND metric_type=@p2 AND ISNULL(period_from,'')=@p3 AND ISNULL(period_to,'')=@p4
			ORDER BY id DESC`, view.DeviceCode, view.MetricType, view.PeriodFrom, view.PeriodTo).Scan(&existingID)
		if existingErr == nil {
			http.Redirect(w, r, fmt.Sprintf("/reports/mtbf/problem/%d", existingID), http.StatusSeeOther)
			return
		}
		if existingErr != sql.ErrNoRows {
			http.Error(w, "بررسی فرم قبلی ناموفق بود", http.StatusInternalServerError)
			return
		}
		view.Fields = legacyMTBFProblemDefaultFields()
	}
	if view.MetricType == "mttr" {
		view.MetricLabel = "میانگین زمان تعمیر (MTTR)"
	} else {
		view.MetricLabel = "میانگین زمان بین خرابی‌ها (MTBF)"
	}
	view.Saved = r.URL.Query().Get("saved")
	web.Render(w, "mtbf_problem.html", map[string]any{"Report": view})
}
