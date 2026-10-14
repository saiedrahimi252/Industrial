package repair

import (
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
)

type FeedbackHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type feedbackItem struct {
	ID                                                                int64
	FullName, Username, Category, Subject, Message, CreatedAt, Status string
}

func (h FeedbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, err := h.Sessions.Get(r)
	if err != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	db, err := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if err != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	if err := ensureFeedbackTable(r, db); err != nil {
		log.Printf("feedback table setup failed: %v", err)
		http.Error(w, "خطا در آماده‌سازی بخش نظرات", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		if r.FormValue("action") == "update-status" {
			if s.Role != "admin" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			id, parseErr := strconv.ParseInt(r.FormValue("id"), 10, 64)
			status := strings.TrimSpace(r.FormValue("status"))
			if parseErr != nil || id < 1 || (status != "ثبت‌شده" && status != "در حال بررسی" && status != "انجام‌شده") {
				http.Error(w, "invalid feedback status", http.StatusBadRequest)
				return
			}
			if _, err := db.ExecContext(r.Context(), "UPDATE dbo.feedback_messages SET status=@p1 WHERE id=@p2", status, id); err != nil {
				log.Printf("feedback status update failed: %v", err)
				http.Error(w, "خطا در تغییر وضعیت نظر", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/feedback?updated=1", http.StatusSeeOther)
			return
		}
		category := strings.TrimSpace(r.FormValue("category"))
		subject := strings.TrimSpace(r.FormValue("subject"))
		message := strings.TrimSpace(r.FormValue("message"))
		if category != "پیشنهاد" && category != "گزارش مشکل" && category != "درخواست قابلیت جدید" {
			http.Error(w, "نوع پیام معتبر نیست", http.StatusBadRequest)
			return
		}
		if subject == "" || message == "" || len([]rune(subject)) > 200 || len([]rune(message)) > 5000 {
			http.Error(w, "موضوع و شرح پیام الزامی است (موضوع حداکثر ۲۰۰ و شرح حداکثر ۵۰۰۰ نویسه)", http.StatusBadRequest)
			return
		}
		_, err := db.ExecContext(r.Context(), "INSERT INTO dbo.feedback_messages (user_id, username, full_name, category, subject, message, created_at, status) VALUES (@p1,@p2,@p3,@p4,@p5,@p6,SYSDATETIME(),N'ثبت‌شده')",
			s.UserID, s.Username, s.FullName, category, subject, message)
		if err != nil {
			log.Printf("feedback insert failed: %v", err)
			http.Error(w, "ثبت نظر انجام نشد؛ دوباره تلاش کنید", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/feedback?sent=1", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	data := map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "IsAdmin": s.Role == "admin", "CSRFToken": s.CSRFToken, "Sent": r.URL.Query().Get("sent") == "1", "Updated": r.URL.Query().Get("updated") == "1"}
	if s.Role == "admin" {
		rows, err := db.QueryContext(r.Context(), "SELECT TOP 200 id, ISNULL(full_name,''), ISNULL(username,''), category, subject, message, CONVERT(varchar(19),created_at,120), status FROM dbo.feedback_messages ORDER BY id DESC")
		if err != nil {
			log.Printf("feedback list failed: %v", err)
			http.Error(w, "خطا در دریافت نظرات", http.StatusInternalServerError)
			return
		}
		items := make([]feedbackItem, 0)
		for rows.Next() {
			var x feedbackItem
			if err := rows.Scan(&x.ID, &x.FullName, &x.Username, &x.Category, &x.Subject, &x.Message, &x.CreatedAt, &x.Status); err != nil {
				rows.Close()
				http.Error(w, "خطا در خواندن نظرات", http.StatusInternalServerError)
				return
			}
			items = append(items, x)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			http.Error(w, "خطا در خواندن نظرات", http.StatusInternalServerError)
			return
		}
		rows.Close()
		data["Items"] = items
	}
	web.Render(w, "feedback.html", data)
}

func ensureFeedbackTable(r *http.Request, db *sql.DB) error {
	_, err := db.ExecContext(r.Context(), `
IF OBJECT_ID(N'dbo.feedback_messages', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.feedback_messages (
        id BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        user_id BIGINT NOT NULL,
        username NVARCHAR(150) NOT NULL,
        full_name NVARCHAR(200) NOT NULL,
        category NVARCHAR(50) NOT NULL,
        subject NVARCHAR(200) NOT NULL,
        message NVARCHAR(5000) NOT NULL,
        created_at DATETIME2 NOT NULL CONSTRAINT DF_feedback_messages_created_at DEFAULT SYSDATETIME(),
        status NVARCHAR(30) NOT NULL CONSTRAINT DF_feedback_messages_status DEFAULT N'ثبت‌شده'
    )
END`)
	return err
}
