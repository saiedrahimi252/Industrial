package repair

import (
	"database/sql"
	"net/http"
	"strings"
)

// generateOfflineDeviceInspection builds a short, device-specific checklist.
// Completed repair records are used only as signals for preventive controls;
// open requests are deliberately not turned into checklist follow-ups.
func generateOfflineDeviceInspection(r *http.Request, db *sql.DB, cod string) ([]string, error) {
	var deviceName string
	if err := db.QueryRowContext(r.Context(), "SELECT name FROM dbo.dastgahjadid WHERE cod=@p1", cod).Scan(&deviceName); err != nil {
		return nil, err
	}

	var manufacturer, technical, cooling, accessories, operation, notes, energy sql.NullString
	passportErr := db.QueryRowContext(r.Context(), "SELECT manufacturer_company,technical_info,cooling_system,accessories,operation_description,notes,energy_consumption FROM dbo.machine_passport WHERE device_cod=@p1", cod).
		Scan(&manufacturer, &technical, &cooling, &accessories, &operation, &notes, &energy)
	if passportErr != nil && passportErr != sql.ErrNoRows {
		return nil, passportErr
	}

	var productUsage sql.NullString
	_ = db.QueryRowContext(r.Context(), "SELECT product_flags FROM dbo.machine_product_usage WHERE device_cod=@p1", cod).Scan(&productUsage)

	// A non-empty completed-work field is the available completion signal in
	// the legacy repair table. Do not mix still-open repair requests into PM.
	historyRows, err := db.QueryContext(r.Context(), `SELECT TOP 100 sharhenaghs,sharhekareanjamshode
		FROM dbo.data
		WHERE codedastgah=@p1
		  AND NULLIF(LTRIM(RTRIM(ISNULL(sharhekareanjamshode,''))), '') IS NOT NULL
		ORDER BY id DESC`, cod)
	if err != nil {
		return nil, err
	}
	var failures []string
	for historyRows.Next() {
		var failure, repairWork sql.NullString
		if err := historyRows.Scan(&failure, &repairWork); err != nil {
			_ = historyRows.Close()
			return nil, err
		}
		signal := strings.TrimSpace(failure.String + " " + repairWork.String)
		if signal != "" {
			failures = append(failures, limitAIText(signal, 280))
		}
	}
	if err := historyRows.Err(); err != nil {
		_ = historyRows.Close()
		return nil, err
	}
	_ = historyRows.Close()

	components, err := listDeviceComponents(r, db, cod)
	if err != nil {
		return nil, err
	}
	existing := make([]string, 0, len(components))
	for _, component := range components {
		existing = append(existing, component.Name)
	}

	profile := strings.Join([]string{
		deviceName, manufacturer.String, technical.String, cooling.String,
		accessories.String, operation.String, notes.String, energy.String,
		productUsage.String,
	}, " ")
	return buildOfflineInspectionItems(profile, failures, existing), nil
}

type offlineInspectionCandidate struct {
	key  string
	name string
}

func buildOfflineInspectionItems(profile string, failures, existing []string) []string {
	profileText := normalizeOfflineInspectionText(profile)
	historyText := normalizeOfflineInspectionText(strings.Join(failures, " "))

	// Start with a compact baseline. History adds or prioritizes relevant
	// inspection controls, never a copy of the original failure description.
	candidates := []offlineInspectionCandidate{
		{"general_visual", "بازدید ظاهری بدنه و اجزای قابل مشاهده از نظر ترک، شکستگی، خوردگی یا شل‌شدگی"},
		{"general_noise", "کنترل صدا و لرزش غیرعادی دستگاه در شرایط کار عادی و ایمن"},
		{"general_leak", "بررسی نشتی روغن، آب یا هوای فشرده در بخش‌های مربوط"},
		{"safety", "بررسی سلامت حفاظ‌ها و تجهیزات ایمنی و اطمینان از دسترس‌پذیری توقف اضطراری"},
		{"general_clean", "بررسی تمیزی دستگاه و تجمع براده یا گردوغبار در نقاط قابل دسترس"},
	}

	type rule struct {
		key      string
		name     string
		keywords []string
	}
	rules := []rule{
		{"spindle", "بررسی اسپیندل از نظر صدا، لرزش و افزایش دمای غیرعادی", []string{"اسپیندل", "spindle", "کلاچ اسپیندل", "کوپلینگ اسپیندل"}},
		{"drive_axis", "بررسی آلارم‌های تکراری درایو، سروو و محورهای حرکتی", []string{"درایو", "اینورتر", "سروو", "محور", "فالت محور", "plc"}},
		{"table_pallet", "کنترل حرکت، موقعیت‌یابی و قفل‌شدن میز یا پالت در سیکل ایمن", []string{"میز", "پالت", "table", "pallet"}},
		{"tool_clamp", "کنترل عملکرد کلمپ و آنکلمپ ابزار و نگهدارنده ابزار", []string{"کلمپ ابزار", "کلمپ اسپیندل", "تعویض ابزار", "جا نرفتن ابزار", "atc"}},
		{"coolant", "بررسی عملکرد پمپ، نازل‌ها و مسیر گردش مایع خنک‌کاری", []string{"آبصابون", "آب صابون", "خنک کاری", "مایع خنک", "coolant"}},
		{"deburring", "کنترل حرکت، استحکام و وضعیت حفاظ واحد پلیسه‌گیری", []string{"پلیسه کش", "پلیسه‌کش", "پلیسه گیری", "deburr"}},
		{"pneumatic", "بررسی نشتی و عملکرد شیلنگ‌ها، اتصالات و عملگرهای پنوماتیک", []string{"پنوماتیک", "نشتی باد", "هوای فشرده", "شیلنگ باد", "pneumatic"}},
		{"hydraulic", "بررسی نشتی و وضعیت آب‌بندی جک‌ها، کلمپ‌ها و مدار هیدرولیک", []string{"هیدرولیک", "نشتی روغن", "جک", "اورینگ", "ایکسینگ", "آب بند", "پاورپک"}},
		{"lubrication", "کنترل عملکرد روانکاری مرکزی و بازبودن مسیرهای گریس‌کاری", []string{"گریس کاری", "گریس‌کاری", "گریس خور", "روانکاری", "روغن کاری", "روغن‌کاری"}},
		{"electrical", "بررسی آلارم‌ها و نشانه‌های داغی در تجهیزات برق و کنترل", []string{"برق", "تابلو", "کابل", "اتصال", "لامپ", "روشنایی", "مانیتور"}},
	}

	seenKeys := make(map[string]bool, len(candidates)+len(rules))
	seenNames := make(map[string]bool, len(candidates)+len(existing))
	for _, name := range existing {
		key := normalizeAIInspectionName(name)
		if key != "" {
			seenNames[key] = true
		}
	}
	out := make([]string, 0, 15)
	add := func(candidate offlineInspectionCandidate) {
		if len(out) >= 15 || seenKeys[candidate.key] {
			return
		}
		seenKeys[candidate.key] = true
		nameKey := normalizeAIInspectionName(candidate.name)
		if nameKey == "" || seenNames[nameKey] {
			return
		}
		seenNames[nameKey] = true
		out = append(out, candidate.name)
	}

	for _, candidate := range candidates {
		add(candidate)
	}
	for _, item := range rules {
		matchedHistory := offlineHasAny(historyText, item.keywords...)
		matchedProfile := false
		switch item.key {
		case "spindle", "drive_axis", "table_pallet", "tool_clamp", "coolant", "deburring":
			matchedProfile = offlineHasAny(profileText, "cnc", "فرز", "تراش", "ماشینکاری", "اسپیندل", "spindle")
		case "pneumatic":
			matchedProfile = offlineHasAny(profileText, "پنوماتیک", "هوای فشرده", "pneumatic")
		case "hydraulic":
			matchedProfile = offlineHasAny(profileText, "هیدرولیک", "hydraulic")
		case "lubrication":
			matchedProfile = offlineHasAny(profileText, "روانکاری", "روغن", "گریس", "lubric")
		case "electrical":
			matchedProfile = offlineHasAny(profileText, "برق", "تابلو", "plc", "اینورتر", "سروو", "servo")
		}
		if matchedHistory || matchedProfile {
			add(offlineInspectionCandidate{key: item.key, name: item.name})
		}
	}
	return out
}

func normalizeOfflineInspectionText(value string) string {
	value = strings.ToLower(value)
	return strings.NewReplacer(
		"ي", "ی", "ى", "ی", "ك", "ک", "ۀ", "ه", "ة", "ه",
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
		"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	).Replace(value)
}

func offlineHasAny(text string, keywords ...string) bool {
	for _, keyword := range keywords {
		if strings.Contains(text, normalizeOfflineInspectionText(keyword)) {
			return true
		}
	}
	return false
}

func isCriticalInspectionItem(name string) bool {
	text := normalizeOfflineInspectionText(name)
	return offlineHasAny(text,
		"ایمنی", "حفاظ", "توقف اضطراری", "کلید ایمنی", "کلیدهای ایمنی",
		"قفل درب", "ایزوله", "قطع و ایزوله", "emergency stop", "safety interlock",
	)
}
