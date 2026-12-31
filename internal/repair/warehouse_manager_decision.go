package repair

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/jalali"
)

func ensureWarehouseManagerDecisionSchema(db *sql.DB) error {
	statements := []string{
		`IF COL_LENGTH('dbo.warehouse_requests','manager_decision_by_user_id') IS NULL ALTER TABLE dbo.warehouse_requests ADD manager_decision_by_user_id BIGINT NULL`,
		`IF COL_LENGTH('dbo.warehouse_requests','manager_decision_by_name') IS NULL ALTER TABLE dbo.warehouse_requests ADD manager_decision_by_name NVARCHAR(255) NULL`,
		`IF COL_LENGTH('dbo.warehouse_requests','manager_decision_date') IS NULL ALTER TABLE dbo.warehouse_requests ADD manager_decision_date NVARCHAR(10) NULL`,
		`IF COL_LENGTH('dbo.warehouse_requests','manager_decision_note') IS NULL ALTER TABLE dbo.warehouse_requests ADD manager_decision_note NVARCHAR(500) NULL`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func (h WarehouseRequestHandler) ManagerDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "روش ارسال درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	db, s, err := h.database(r)
	if err != nil || !warehouseHasPermission(s, "warehouse.manager_decision") {
		http.Error(w, "شما مجوز تصمیم نهایی درخواست‌های انبار را ندارید.", http.StatusForbidden)
		return
	}
	if err := ensureWarehouseRequestSchema(db); err != nil {
		http.Error(w, "ساختار اطلاعات درخواست انبار آماده نیست.", http.StatusInternalServerError)
		return
	}
	if err := ensureWarehouseManagerDecisionSchema(db); err != nil {
		http.Error(w, "افزودن اطلاعات تصمیم مدیر به ساختار درخواست‌ها انجام نشد.", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "اطلاعات تصمیم معتبر نیست.", http.StatusBadRequest)
		return
	}
	requestID, err := strconv.ParseInt(r.FormValue("request_id"), 10, 64)
	if err != nil || requestID <= 0 {
		http.Error(w, "شناسه درخواست معتبر نیست.", http.StatusBadRequest)
		return
	}
	decision := strings.TrimSpace(r.FormValue("decision"))
	if decision != "approved" && decision != "rejected" {
		http.Error(w, "تصمیم نهایی معتبر نیست.", http.StatusBadRequest)
		return
	}
	note := strings.TrimSpace(r.FormValue("manager_note"))
	if decision == "rejected" && note == "" {
		http.Error(w, "برای رد درخواست، درج علت رد الزامی است.", http.StatusBadRequest)
		return
	}
	if len([]rune(note)) > 500 {
		http.Error(w, "توضیحات بیش از حد مجاز است.", http.StatusBadRequest)
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "ثبت تصمیم آغاز نشد.", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(r.Context(), `SELECT status FROM dbo.warehouse_requests WITH (UPDLOCK, ROWLOCK) WHERE id=@p1`, requestID).Scan(&status); err != nil {
		http.Error(w, "درخواست پیدا نشد.", http.StatusNotFound)
		return
	}
	if status != "in_review" {
		http.Error(w, "این درخواست هنوز بررسی اولیه انباردار را کامل نکرده یا قبلاً تعیین تکلیف شده است.", http.StatusConflict)
		return
	}
	var pending int
	if err := tx.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM dbo.warehouse_request_items WHERE request_id=@p1 AND deleted_at IS NULL AND availability_status='pending'`, requestID).Scan(&pending); err != nil {
		http.Error(w, "بررسی تکمیل پاسخ انباردار انجام نشد.", http.StatusInternalServerError)
		return
	}
	if pending > 0 {
		http.Error(w, "تا بررسی همه اقلام توسط انباردار، تصمیم نهایی ممکن نیست.", http.StatusConflict)
		return
	}
	manager := strings.TrimSpace(s.FullName)
	if manager == "" {
		manager = s.Username
	}
	finalStatus := "manager_approved"
	if decision == "rejected" {
		finalStatus = "manager_rejected"
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE dbo.warehouse_requests SET status=@p1,manager_decision_by_user_id=@p2,manager_decision_by_name=@p3,manager_decision_date=@p4,manager_decision_note=@p5 WHERE id=@p6 AND status='in_review'`, finalStatus, s.UserID, manager, jalali.TodayString(), note, requestID)
	if err != nil {
		http.Error(w, "ثبت تصمیم مدیر انجام نشد.", http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		http.Error(w, "وضعیت درخواست هم‌زمان تغییر کرده است.", http.StatusConflict)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "ثبت نهایی تصمیم مدیر انجام نشد.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/warehouse/requests", http.StatusSeeOther)
}
