package branding

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/version"
	"github.com/saiedrahimi252/industrial/internal/web"
)

const maxLogoBytes = 5 << 20

type Handler struct{}

func (Handler) Settings(w http.ResponseWriter, r *http.Request) {
	s, ok := auth.SessionFromContext(r.Context())
	if !ok || s.UserID <= 0 || s.Role != "admin" || s.MasterImpersonation || s.CompanyID <= 0 {
		http.Error(w, "فقط مدیر شرکت اجازه مدیریت لوگو را دارد.", http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodGet:
		currentPath, info, err := currentLogoPath(s.CompanyID)
		hasLogo := err == nil && currentPath != "" && info.Mode().IsRegular()
		logoVersion := ""
		if hasLogo {
			logoVersion = strconv.FormatInt(info.ModTime().UnixNano(), 10)
		}
		web.Render(w, "company_logo.html", map[string]any{
			"CompanyName": s.CompanyName, "FullName": s.FullName, "Role": s.Role, "AppSection": s.AppSection,
			"CSRFToken": s.CSRFToken, "HasLogo": hasLogo, "LogoVersion": logoVersion, "Saved": r.URL.Query().Get("saved") == "1",
			"Version": version.Current,
		})
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxLogoBytes+(1<<20))
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, "فایل لوگو معتبر نیست یا حجم آن بیش از حد مجاز است.", http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("logo")
		if err != nil {
			http.Error(w, "فایل لوگو انتخاب نشده است.", http.StatusBadRequest)
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxLogoBytes+1))
		if err != nil || len(data) == 0 || len(data) > maxLogoBytes {
			http.Error(w, "حجم لوگو باید کمتر از ۵ مگابایت باشد.", http.StatusBadRequest)
			return
		}
		ext, err := validateLogo(data)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		dir := logoDirPath(s.CompanyID)
		if err := os.MkdirAll(dir, 0750); err != nil {
			http.Error(w, "ذخیره‌سازی لوگو در سرور انجام نشد.", http.StatusInternalServerError)
			return
		}
		tmp, err := os.CreateTemp(dir, ".logo-*")
		if err != nil {
			http.Error(w, "ذخیره‌سازی لوگو در سرور انجام نشد.", http.StatusInternalServerError)
			return
		}
		tmpName := tmp.Name()
		defer os.Remove(tmpName)
		if _, err := tmp.Write(data); err != nil {
			_ = tmp.Close()
			http.Error(w, "ذخیره‌سازی لوگو انجام نشد.", http.StatusInternalServerError)
			return
		}
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			http.Error(w, "ذخیره‌سازی لوگو انجام نشد.", http.StatusInternalServerError)
			return
		}
		if err := tmp.Close(); err != nil {
			http.Error(w, "ذخیره‌سازی لوگو انجام نشد.", http.StatusInternalServerError)
			return
		}
		finalPath := filepath.Join(dir, fmt.Sprintf("logo-%020d%s", time.Now().UnixNano(), ext))
		if err := os.Rename(tmpName, finalPath); err != nil {
			http.Error(w, "جایگزینی لوگو انجام نشد.", http.StatusInternalServerError)
			return
		}
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if entry.Name() != filepath.Base(finalPath) && strings.HasPrefix(entry.Name(), "logo-") {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
		http.Redirect(w, r, "/admin/company-logo?saved=1", http.StatusSeeOther)
	default:
		http.Error(w, "روش درخواست مجاز نیست.", http.StatusMethodNotAllowed)
	}
}

func (Handler) Logo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "روش درخواست مجاز نیست.", http.StatusMethodNotAllowed)
		return
	}
	s, ok := auth.SessionFromContext(r.Context())
	if !ok || s.UserID <= 0 || s.CompanyID <= 0 {
		http.NotFound(w, r)
		return
	}
	path, _, err := currentLogoPath(s.CompanyID)
	if err != nil || path == "" {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	mime := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".svg": "image/svg+xml"}[ext]
	if mime == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	if ext == ".svg" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, f)
}

func logoDirPath(companyID int64) string {
	root := strings.TrimSpace(os.Getenv("CMMS_DATA_DIR"))
	if root == "" {
		if exe, err := os.Executable(); err == nil {
			root = filepath.Join(filepath.Dir(exe), "data")
		} else {
			root = "data"
		}
	}
	return filepath.Join(root, "company-logos", strconv.FormatInt(companyID, 10))
}

func currentLogoPath(companyID int64) (string, os.FileInfo, error) {
	entries, err := os.ReadDir(logoDirPath(companyID))
	if err != nil {
		return "", nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		name := entries[i].Name()
		ext := strings.ToLower(filepath.Ext(name))
		if !strings.HasPrefix(name, "logo-") || (ext != ".png" && ext != ".jpg" && ext != ".svg") {
			continue
		}
		info, err := entries[i].Info()
		if err == nil && info.Mode().IsRegular() {
			return filepath.Join(logoDirPath(companyID), name), info, nil
		}
	}
	return "", nil, os.ErrNotExist
}

// ReadLogoForRequest returns the authenticated tenant's current logo for document exports.
func ReadLogoForRequest(r *http.Request) ([]byte, string, error) {
	s, ok := auth.SessionFromContext(r.Context())
	if !ok || s.CompanyID <= 0 {
		return nil, "", os.ErrNotExist
	}
	path, _, err := currentLogoPath(s.CompanyID)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	return data, strings.ToLower(filepath.Ext(path)), nil
}

func validateLogo(data []byte) (string, error) {
	if len(data) == 0 || len(data) > maxLogoBytes {
		return "", errors.New("حجم لوگو باید کمتر از ۵ مگابایت باشد.")
	}
	mediaType := http.DetectContentType(data)
	switch mediaType {
	case "image/png", "image/jpeg":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 6000 || cfg.Height > 6000 || int64(cfg.Width)*int64(cfg.Height) > 24000000 {
			return "", errors.New("تصویر لوگو خراب است یا ابعاد آن بیش از حد مجاز است.")
		}
		if mediaType == "image/png" {
			return ".png", nil
		}
		return ".jpg", nil
	}
	if strings.HasPrefix(strings.TrimSpace(string(data)), "<?xml") || strings.HasPrefix(strings.TrimSpace(string(data)), "<svg") {
		if err := validateSVG(data); err != nil {
			return "", errors.New("فایل SVG امن یا معتبر نیست.")
		}
		return ".svg", nil
	}
	return "", errors.New("فقط فایل‌های PNG، JPG و SVG قابل بارگذاری هستند.")
}

func validateSVG(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	rootSeen := false
	styleDepth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.Directive:
			return errors.New("XML directives are not allowed")
		case xml.ProcInst:
			if !strings.EqualFold(t.Target, "xml") {
				return errors.New("processing instructions are not allowed")
			}
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !rootSeen {
				if name != "svg" {
					return errors.New("root element must be svg")
				}
				rootSeen = true
			}
			switch name {
			case "script", "foreignobject", "iframe", "object", "embed", "audio", "video", "animate", "animatemotion", "animatetransform", "set":
				return fmt.Errorf("unsafe SVG element: %s", name)
			case "style":
				styleDepth++
			}
			for _, a := range t.Attr {
				key := strings.ToLower(a.Name.Local)
				value := strings.ToLower(strings.TrimSpace(a.Value))
				if strings.HasPrefix(key, "on") {
					return errors.New("SVG event attributes are not allowed")
				}
				if key == "href" && value != "" && !strings.HasPrefix(value, "#") {
					return errors.New("external SVG references are not allowed")
				}
				if key == "style" && (strings.Contains(value, "url(") || strings.Contains(value, "@import") || strings.Contains(value, "expression") || strings.Contains(value, "javascript:")) {
					return errors.New("unsafe SVG styles are not allowed")
				}
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "style") && styleDepth > 0 {
				styleDepth--
			}
		case xml.CharData:
			if styleDepth > 0 {
				value := strings.ToLower(string(t))
				if strings.Contains(value, "url(") || strings.Contains(value, "@import") || strings.Contains(value, "expression") || strings.Contains(value, "javascript:") {
					return errors.New("unsafe SVG styles are not allowed")
				}
			}
		}
	}
	if !rootSeen {
		return errors.New("SVG element not found")
	}
	return nil
}
