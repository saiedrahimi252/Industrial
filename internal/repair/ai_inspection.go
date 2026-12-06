package repair

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/saiedrahimi252/industrial/internal/config"
)

type aiInspectionHistoryItem struct {
	Date       string `json:"date"`
	Failure    string `json:"failure"`
	RepairWork string `json:"repair_work"`
}

type aiInspectionInput struct {
	DeviceCode        string                    `json:"device_code"`
	DeviceName        string                    `json:"device_name"`
	Manufacturer      string                    `json:"manufacturer"`
	TechnicalInfo     string                    `json:"technical_info"`
	CoolingSystem     string                    `json:"cooling_system"`
	Accessories       string                    `json:"accessories"`
	Operation         string                    `json:"operation_description"`
	Notes             string                    `json:"notes"`
	Energy            string                    `json:"energy_consumption"`
	UsefulLife        string                    `json:"useful_life"`
	ProductUsage      string                    `json:"product_usage_json"`
	FailureHistory    []aiInspectionHistoryItem `json:"failure_history"`
	ExistingChecklist []string                  `json:"existing_checklist"`
}

var aiQuotaCooldownMu sync.Mutex
var aiQuotaBlockedUntil time.Time

func aiQuotaCooldown(cfg config.Config) time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(cfg.AIQuotaCooldown))
	if err != nil || d < time.Minute { return 10 * time.Minute }
	if d > 24*time.Hour { return 24 * time.Hour }
	return d
}

type aiChatCompletionRequest struct {
	Model          string                    `json:"model"`
	Temperature    float64                   `json:"temperature"`
	ResponseFormat map[string]string         `json:"response_format"`
	Messages       []aiChatCompletionMessage `json:"messages"`
}

type aiChatCompletionMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatCompletionResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func generateDeviceInspection(r *http.Request, cfg config.Config, db *sql.DB, cod string) ([]string, error) {
	if strings.TrimSpace(cfg.AIAPIKey) == "" {
		return nil, fmt.Errorf("کلید API هوش مصنوعی روی سرور تنظیم نشده است؛ مقدار AI_API_KEY را در محیط سرویس ثبت کنید.")
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.AIProvider))
	if provider == "" { provider = "gemini" }
	if provider != "gemini" && provider != "openai" {
		return nil, fmt.Errorf("ارائه‌دهنده هوش مصنوعی پشتیبانی نمی‌شود.")
	}
	if provider == "gemini" {
		aiQuotaCooldownMu.Lock()
		blockedUntil := aiQuotaBlockedUntil
		aiQuotaCooldownMu.Unlock()
		if time.Now().Before(blockedUntil) {
			return nil, fmt.Errorf("سهمیه یا محدودیت درخواست هوش مصنوعی فعال است. پس از پایان زمان انتظار دوباره تلاش کنید.")
		}
	}
	endpoint := strings.TrimSpace(cfg.AIAPIURL)
	if provider == "gemini" {
		if endpoint == "" { endpoint = "https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent" }
		model := strings.TrimSpace(cfg.AIModel)
		if model == "" { model = "gemini-3.8-flash" }
		if strings.Contains(endpoint, "%s") { endpoint = fmt.Sprintf(endpoint, url.PathEscape(model)) }
	} else if endpoint == "" {
		endpoint = "https://api.openai.com/v1/chat/completions"
	}
	parsedURL, err := url.ParseRequestURI(endpoint)
	if err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "https" && !(parsedURL.Scheme == "http" && (parsedURL.Hostname() == "localhost" || parsedURL.Hostname() == "127.0.0.1"))) {
		return nil, fmt.Errorf("نشانی سرویس هوش مصنوعی معتبر یا امن نیست.")
	}

	var input aiInspectionInput
	input.DeviceCode = cod
	if err := db.QueryRowContext(r.Context(), "SELECT name FROM dastgahjadid WHERE cod=@p1", cod).Scan(&input.DeviceName); err != nil {
		return nil, fmt.Errorf("اطلاعات دستگاه برای تحلیل خوانده نشد.")
	}

	var manufacturer, technical, cooling, accessories, operation, notes, energy, usefulLife sql.NullString
	passportErr := db.QueryRowContext(r.Context(), "SELECT manufacturer_company,technical_info,cooling_system,accessories,operation_description,notes,energy_consumption,useful_life FROM machine_passport WHERE device_cod=@p1", cod).Scan(&manufacturer, &technical, &cooling, &accessories, &operation, &notes, &energy, &usefulLife)
	if passportErr != nil && passportErr != sql.ErrNoRows {
		return nil, fmt.Errorf("اطلاعات فنی شناسنامه دستگاه خوانده نشد.")
	}
	input.Manufacturer = limitAIText(manufacturer.String, 1200)
	input.TechnicalInfo = limitAIText(technical.String, 5000)
	input.CoolingSystem = limitAIText(cooling.String, 1200)
	input.Accessories = limitAIText(accessories.String, 1800)
	input.Operation = limitAIText(operation.String, 2500)
	input.Notes = limitAIText(notes.String, 1800)
	input.Energy = limitAIText(energy.String, 500)
	input.UsefulLife = limitAIText(usefulLife.String, 300)

	var productUsage sql.NullString
	if err := db.QueryRowContext(r.Context(), "SELECT product_flags FROM machine_product_usage WHERE device_cod=@p1", cod).Scan(&productUsage); err == nil {
		input.ProductUsage = limitAIText(productUsage.String, 3000)
	}

	rows, err := db.QueryContext(r.Context(), "SELECT TOP 80 tarikhdarkhast,sharhenaghs,sharhekareanjamshode FROM data WHERE codedastgah=@p1 ORDER BY id DESC", cod)
	if err != nil {
		return nil, fmt.Errorf("سوابق خرابی دستگاه خوانده نشد.")
	}
	for rows.Next() {
		var date, failure, repairWork sql.NullString
		if err := rows.Scan(&date, &failure, &repairWork); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("خواندن سوابق خرابی دستگاه ناموفق بود.")
		}
		input.FailureHistory = append(input.FailureHistory, aiInspectionHistoryItem{
			Date:       limitAIText(date.String, 80),
			Failure:    limitAIText(failure.String, 700),
			RepairWork: limitAIText(repairWork.String, 700),
		})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("خواندن سوابق خرابی دستگاه کامل نشد.")
	}
	_ = rows.Close()

	components, err := listDeviceComponents(r, db, cod)
	if err != nil {
		return nil, fmt.Errorf("چک‌لیست فعلی دستگاه خوانده نشد.")
	}
	for _, component := range components {
		input.ExistingChecklist = append(input.ExistingChecklist, limitAIText(component.Name, 200))
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("آماده‌سازی اطلاعات دستگاه برای تحلیل ناموفق بود.")
	}

	systemPrompt := "شما کارشناس ارشد نگهداری و تعمیرات ماشین‌آلات صنعتی هستید. فقط بر اساس مشخصات همین دستگاه و سوابق خرابی ارسالی، چک‌لیست بازدید اختصاصی و اجرایی تولید کنید. نام و نوع دستگاه را جدی بگیرید؛ چک‌لیست عمومی و یکسان برای همه دستگاه‌ها نسازید. خرابی‌های پرتکرار و تعمیرات قبلی را به کنترل‌های قابل مشاهده یا قابل اندازه‌گیری تبدیل کنید. موارد موجود در چک‌لیست فعلی را تکرار نکنید. اگر اطلاعات کافی نیست، از ساختن قطعه، سیستم، عدد، تلرانس یا دستورالعمل سازنده خودداری کنید و فقط کنترل‌های قابل دفاع پیشنهاد دهید. موارد باید کوتاه، روشن و قابل ثبت توسط بازرس باشند. برای کارهای برقی یا مکانیکی خطرناک، رعایت توقف دستگاه، ایزوله‌سازی انرژی و قفل و برچسب‌گذاری را در متن کنترل یادآوری کنید؛ هیچ تست خطرناک روی دستگاه در حال کار پیشنهاد نکنید. حداکثر ۳۵ مورد ارائه کنید. فقط JSON معتبر با ساختار {\"items\":[\"...\"]} برگردانید و هیچ متن دیگری ننویسید."
	userPrompt := "اطلاعات دستگاه و سوابق تعمیراتی به صورت JSON:\n" + string(payload) + "\nفقط موارد جدید و اختصاصی این دستگاه را در خروجی قرار بده."
	var body []byte
	if provider == "gemini" {
		body, err = buildGeminiInspectionRequest(systemPrompt, userPrompt)
	} else {
		requestBody := aiChatCompletionRequest{
			Model: strings.TrimSpace(cfg.AIModel), Temperature: 0.2,
			ResponseFormat: map[string]string{"type":"json_object"},
			Messages: []aiChatCompletionMessage{{Role:"system",Content:systemPrompt},{Role:"user",Content:userPrompt}},
		}
		if requestBody.Model == "" { requestBody.Model = "gpt-4.1-mini" }
		body, err = json.Marshal(requestBody)
	}
	if err != nil { return nil, fmt.Errorf("ساخت درخواست هوش مصنوعی ناموفق بود.") }
	if provider == "gemini" {
		q := parsedURL.Query()
		q.Set("key", strings.TrimSpace(cfg.AIAPIKey))
		parsedURL.RawQuery = q.Encode()
		endpoint = parsedURL.String()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ساخت اتصال هوش مصنوعی ناموفق بود.")
	}
	if provider == "openai" { req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.AIAPIKey)) }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 55 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("اتصال به سرویس هوش مصنوعی برقرار نشد؛ اینترنت و تنظیمات API را بررسی کنید.")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errorBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if resp.StatusCode == http.StatusTooManyRequests || strings.Contains(string(errorBytes), "RESOURCE_EXHAUSTED") || strings.Contains(strings.ToLower(string(errorBytes)), "quota") {
			aiQuotaCooldownMu.Lock()
			aiQuotaBlockedUntil = time.Now().Add(aiQuotaCooldown(cfg))
			aiQuotaCooldownMu.Unlock()
			return nil, fmt.Errorf("سهمیه رایگان هوش مصنوعی تمام شده یا محدودیت درخواست فعال شده است. لطفاً بعداً دوباره تلاش کنید.")
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("کلید API هوش مصنوعی معتبر نیست یا دسترسی لازم را ندارد.")
		}
		return nil, fmt.Errorf("سرویس هوش مصنوعی پاسخ ناموفق داد (HTTP %d). تنظیمات سرویس را بررسی کنید.", resp.StatusCode)
	}
	responseBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("پاسخ سرویس هوش مصنوعی خوانده نشد.")
	}
	var responseText string
	if provider == "gemini" {
		responseText, err = parseGeminiInspectionResponse(responseBytes)
		if err != nil { return nil, err }
	} else {
		var completion aiChatCompletionResponse
		if err := json.Unmarshal(responseBytes, &completion); err != nil || len(completion.Choices) == 0 {
			return nil, fmt.Errorf("ساختار پاسخ هوش مصنوعی معتبر نیست.")
		}
		responseText = completion.Choices[0].Message.Content
	}
	items, err := parseAIInspectionContent(responseText)
	if err != nil {
		return nil, err
	}
	return filterUniqueAIInspectionItems(items, input.ExistingChecklist), nil
}

func buildGeminiInspectionRequest(systemPrompt, userPrompt string) ([]byte, error) {
	request := map[string]any{
		"systemInstruction": map[string]any{"parts": []any{map[string]string{"text": systemPrompt}}},
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]string{"text": userPrompt}}}},
		"generationConfig": map[string]any{"temperature": 0.2, "responseMimeType": "application/json"},
	}
	return json.Marshal(request)
}

func parseGeminiInspectionResponse(data []byte) (string, error) {
	var response struct {
		Candidates []struct {
			Content struct {
				Parts []struct { Text string `json:"text"` } `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(data, &response); err != nil || len(response.Candidates) == 0 || len(response.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("ساختار پاسخ Gemini معتبر نیست.")
	}
	return response.Candidates[0].Content.Parts[0].Text, nil
}

func parseAIInspectionContent(content string) ([]string, error) {
	content = strings.TrimSpace(content)
	if strings.HasPrefix(content, "\x60\x60\x60") {
		if newline := strings.IndexByte(content, '\n'); newline >= 0 {
			content = strings.TrimSpace(content[newline+1:])
		}
		content = strings.TrimSuffix(content, "\x60\x60\x60")
		content = strings.TrimSpace(content)
	}
	var result struct {
		Items []string `json:"items"`
	}
	if err := json.Unmarshal([]byte(content), &result); err != nil || len(result.Items) == 0 {
		return nil, fmt.Errorf("هوش مصنوعی چک‌لیست معتبر تولید نکرد؛ دوباره تلاش کنید.")
	}
	return filterUniqueAIInspectionItems(result.Items, nil), nil
}

func filterUniqueAIInspectionItems(items, existing []string) []string {
	seen := make(map[string]bool, len(items)+len(existing))
	for _, name := range existing {
		key := normalizeAIInspectionName(name)
		if key != "" {
			seen[key] = true
		}
	}
	out := make([]string, 0, len(items))
	for _, raw := range items {
		name := strings.TrimSpace(raw)
		if name == "" || len([]rune(name)) > 200 || len(out) >= 50 {
			continue
		}
		key := normalizeAIInspectionName(name)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	return out
}

func normalizeAIInspectionName(value string) string {
	value = strings.NewReplacer(
		"ي", "ی", "ك", "ک",
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
		"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
		"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
		"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	).Replace(strings.ToLower(strings.TrimSpace(value)))
	var b strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func limitAIText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return value
}
