package auth

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/saiedrahimi252/industrial/internal/web"
)

type HTTPHandler struct {
	Service   Service
	Audit     AuditRepository
	Throttle  *LoginLimiter
	UserLimit *int
}

type LoginLimiter struct {
	inner *struct{}
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{}
}

func (l *LoginLimiter) TooMany(key string) bool {
	return TooManyLoginAttempts(key)
}

func (l *LoginLimiter) Record(key string) {
	RecordLoginAttempt(key)
}

func (l *LoginLimiter) Clear(key string) {
	ClearLoginAttempts(key)
}

func (h HTTPHandler) Login(w http.ResponseWriter, r *http.Request, companyID int64, companyDB, companyName string) {
	if r.Method == http.MethodGet {
		csrf := ""
		if session, err := h.Service.Sessions.Get(r); err == nil {
			csrf = session.CSRFToken
			if csrf == "" {
				csrf, err = auth.NewCSRFToken()
				if err == nil {
					session.CSRFToken = csrf
					err = h.Service.Sessions.Set(w, session)
				}
				if err != nil {
					http.Error(w, "session error", http.StatusInternalServerError)
					return
				}
			}
		} else {
			csrf, err = auth.NewCSRFToken()
			if err != nil {
				http.Error(w, "session error", http.StatusInternalServerError)
				return
			}
			if err := h.Service.Sessions.Set(w, auth.Session{CSRFToken: csrf}); err != nil {
				http.Error(w, "session error", http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		web.Render(w, "login.html", map[string]any{"CompanyName": companyName, "CSRF": csrf})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	key := r.RemoteAddr
	csrf := ""
	if sess, err := h.Service.Sessions.Get(r); err == nil {
		csrf = sess.CSRFToken
	}
	renderError := func(status int, message string) {
		w.WriteHeader(status)
		web.Render(w, "login.html", map[string]any{"CompanyName": companyName, "CSRF": csrf, "Error": message})
	}
	security, securityErr := h.Service.Repo.LoginSecurity(r.Context(), username)
	if securityErr != nil {
		log.Printf("login security status check failed: %v", securityErr)
		renderError(http.StatusInternalServerError, "بررسی وضعیت ورود انجام نشد؛ لطفاً دوباره تلاش کنید.")
		return
	}
	if security.PermanentlyDisabled {
		renderError(http.StatusForbidden, "این حساب به‌دلیل تکرار تلاش‌های ناموفق غیرفعال شده است. برای بررسی و فعال‌سازی با مدیر تماس بگیرید.")
		return
	}
	if security.Locked {
		if security.LockedUntil.IsZero() {
			renderError(http.StatusForbidden, "این حساب غیرفعال است. برای فعال‌سازی با مدیر تماس بگیرید.")
		} else {
			renderError(http.StatusTooManyRequests, "به‌دلیل ۵ تلاش ناموفق، حساب موقتاً قفل شده است. ۱۵ دقیقه بعد دوباره تلاش کنید.")
		}
		return
	}
	if h.Throttle != nil && h.Throttle.TooMany(key) {
		renderError(http.StatusTooManyRequests, "تعداد تلاش‌های ورود بیش از حد مجاز است. چند دقیقه بعد دوباره تلاش کنید.")
		return
	}

	user, perms, modes, err := h.Service.Authenticate(r.Context(), username, password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			if h.Throttle != nil {
				h.Throttle.Record(key)
			}
			status, lockErr := h.Service.Repo.RecordLoginFailure(r.Context(), username)
			if lockErr != nil {
				renderError(http.StatusInternalServerError, "ثبت تلاش ورود انجام نشد؛ لطفاً دوباره تلاش کنید.")
				return
			}
			if status.PermanentlyDisabled {
				renderError(http.StatusForbidden, "پس از تکرار قفل موقت، حساب غیرفعال شد. مدیر باید حساب را بررسی و فعال کند.")
				return
			}
			if status.Locked {
				renderError(http.StatusTooManyRequests, "۵ تلاش ناموفق ثبت شد؛ حساب برای ۱۵ دقیقه قفل شد.")
				return
			}
			renderError(http.StatusUnauthorized, "نام کاربری یا رمز عبور اشتباه است.")
			return
		}
		if errors.Is(err, ErrInactiveUser) {
			renderError(http.StatusForbidden, "ورود به این حساب مجاز نیست. با مدیر سیستم تماس بگیرید.")
			return
		}
		renderError(http.StatusInternalServerError, "ورود انجام نشد؛ لطفاً دوباره تلاش کنید.")
		return
	}

	if err := h.Service.Repo.ClearLoginFailures(r.Context(), username); err != nil {
		renderError(http.StatusInternalServerError, "ورود انجام شد اما وضعیت تلاش‌ها ذخیره نشد؛ با مدیر سیستم تماس بگیرید.")
		return
	}
	if h.Throttle != nil {
		h.Throttle.Clear(key)
	}
	csrf, err = NewCSRFToken()
	if err != nil {
		http.Error(w, "unable to create session", http.StatusInternalServerError)
		return
	}
	activeVersion, err := h.Service.Repo.ActivateSessionVersion(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			renderError(http.StatusConflict, "این حساب هم‌اکنون در برنامه وارد شده است. ابتدا باید از حساب قبلی خارج شوید.")
			return
		}
		log.Printf("activate login session failed: user_id=%d err=%v", user.ID, err)
		renderError(http.StatusInternalServerError, "ثبت نشست ورود انجام نشد؛ لطفاً دوباره تلاش کنید.")
		return
	}
	s := Session{
		UserID: user.ID, Username: user.Username, FullName: user.FullName,
		Role: user.Role, ProductionAccess: user.ProductionAccess,
		Permissions: perms, PermissionModes: modes, SessionVersion: activeVersion,
		CompanyID: companyID, CompanyDB: companyDB, CompanyName: companyName,
		CSRFToken: csrf,
	}
	if err := h.Service.Sessions.Set(w, s); err != nil {
		_ = h.Service.Repo.ReleaseSessionVersion(r.Context(), user.ID, activeVersion)
		http.Error(w, "unable to create session", http.StatusInternalServerError)
		return
	}
	if h.Audit.DB != nil {
		_ = h.Audit.Record(context.Background(), user.ID, user.Username, "login", r)
	}
	next := SafeNextURL(r.URL.Query().Get("next"), "/")
	http.Redirect(w, r, "/section-select?next="+urlQueryEscape(next), http.StatusFound)
}

func (h HTTPHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if h.Service.Sessions != nil {
		if s, err := h.Service.Sessions.Get(r); err == nil {
			if h.Audit.DB != nil {
				_ = h.Audit.Record(context.Background(), s.UserID, s.Username, "logout", r)
			}
			if h.Service.Repo.DB != nil && s.UserID > 0 && s.SessionVersion > 0 {
				if err := h.Service.Repo.ReleaseSessionVersion(r.Context(), s.UserID, s.SessionVersion); err != nil {
					log.Printf("release login session failed: user_id=%d err=%v", s.UserID, err)
				}
			}
		}
		h.Service.Sessions.Clear(w)
	}
	http.Redirect(w, r, "/select-company", http.StatusFound)
}
