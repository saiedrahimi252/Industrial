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
	ID                                                                                       int64
	FullName, Username, Category, Subject, Message, CreatedAt, Status, AdminReply, RepliedAt string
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

	isAdmin := s.Role == "admin"
	if r.Method == http.MethodPost {
		action := strings.TrimSpace(r.FormValue("action"))
		if action == "update-status" || action == "reply" {
			if !isAdmin {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			id, parseErr := strconv.ParseInt(r.FormValue("id"), 10, 64)
			if parseErr != nil || id < 1 {
				http.Error(w, "شناسه پیام معتبر نیست", http.StatusBadRequest)
				return
			}
			if action == "update-status" {
				status := strings.TrimSpace(r.FormValue("status"))
				if status != "ثبت‌شده" && status != "در حال بررسی" && status != "انجام‌شده" {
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

			reply := strings.TrimSpace(r.FormValue("admin_reply"))
			if reply == "" || len([]rune(reply)) > 5000 {
				http.Error(w, "پاسخ مدیر الزامی است و حداکثر ۵۰۰۰ نویسه می‌تواند باشد", http.StatusBadRequest)
				return
			}
			result, err := db.ExecContext(r.Context(), "UPDATE dbo.feedback_messages SET admin_reply=@p1, replied_at=SYSDATETIME(), status=N'انجام‌شده' WHERE id=@p2", reply, id)
			if err != nil {
				log.Printf("feedback reply failed: %v", err)
				http.Error(w, "ثبت پاسخ انجام نشد؛ دوباره تلاش کنید", http.StatusInternalServerError)
				return
			}
			affected, err := result.RowsAffected()
			if err != nil || affected == 0 {
				http.Error(w, "پیام موردنظر پیدا نشد", http.StatusNotFound)
				return
			}
			http.Redirect(w, r, "/feedback?replied=1", http.StatusSeeOther)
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
		_, err = db.ExecContext(r.Context(), "INSERT INTO dbo.feedback_messages (user_id, username, full_name, category, subject, message, created_at, status) VALUES (@p1,@p2,@p3,@p4,@p5,@p6,SYSDATETIME(),N'ثبت‌شده')",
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

	data := map[string]any{
		"CompanyName": s.CompanyName, "FullName": s.FullName, "IsAdmin": isAdmin,
		"CSRFToken": s.CSRFToken, "Sent": r.URL.Query().Get("sent") == "1",
		"Updated": r.URL.Query().Get("updated") == "1", "Replied": r.URL.Query().Get("replied") == "1",
	}
	query := "SELECT TOP 200 id, ISNULL(full_name,''), ISNULL(username,''), category, subject, message, CONVERT(varchar(19),created_at,120), status, ISNULL(admin_reply,''), ISNULL(CONVERT(varchar(19),replied_at,120),'') FROM dbo.feedback_messages ORDER BY id DESC"
	var rows *sql.Rows
	if isAdmin {
		rows, err = db.QueryContext(r.Context(), query)
	} else {
		query = "SELECT TOP 200 id, ISNULL(full_name,''), ISNULL(username,''), category, subject, message, CONVERT(varchar(19),created_at,120), status, ISNULL(admin_reply,''), ISNULL(CONVERT(varchar(19),replied_at,120),'') FROM dbo.feedback_messages WHERE user_id=@p1 ORDER BY id DESC"
		rows, err = db.QueryContext(r.Context(), query, s.UserID)
	}
	if err != nil {
		log.Printf("feedback list failed: %v", err)
		http.Error(w, "خطا در دریافت نظرات", http.StatusInternalServerError)
		return
	}
	items := make([]feedbackItem, 0)
	for rows.Next() {
		var x feedbackItem
		if err := rows.Scan(&x.ID, &x.FullName, &x.Username, &x.Category, &x.Subject, &x.Message, &x.CreatedAt, &x.Status, &x.AdminReply, &x.RepliedAt); err != nil {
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
        message NVARCHAR(MAX) NOT NULL,
        created_at DATETIME2 NOT NULL CONSTRAINT DF_feedback_messages_created_at DEFAULT SYSDATETIME(),
        status NVARCHAR(30) NOT NULL CONSTRAINT DF_feedback_messages_status DEFAULT N'ثبت‌شده',
        admin_reply NVARCHAR(MAX) NULL,
        replied_at DATETIME2 NULL
    )
END
IF COL_LENGTH(N'dbo.feedback_messages', N'admin_reply') IS NULL
    ALTER TABLE dbo.feedback_messages ADD admin_reply NVARCHAR(MAX) NULL;
IF COL_LENGTH(N'dbo.feedback_messages', N'replied_at') IS NULL
    ALTER TABLE dbo.feedback_messages ADD replied_at DATETIME2 NULL;
`)
	return err
}
