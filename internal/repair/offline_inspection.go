package repair

import (
	"database/sql"
	"net/http"
	"strings"
)

// generateOfflineDeviceInspection builds a practical checklist from the device
// passport and recorded failures. It deliberately makes no network/API calls.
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

	historyRows, err := db.QueryContext(r.Context(), "SELECT TOP 80 tarikhdarkhast,sharhenaghs,sharhekareanjamshode FROM dbo.data WHERE codedastgah=@p1 ORDER BY id DESC", cod)
	if err != nil {
		return nil, err
	}
	var failures []string
	for historyRows.Next() {
		var date, failure, repairWork sql.NullString
		if err := historyRows.Scan(&date, &failure, &repairWork); err != nil {
			_ = historyRows.Close()
			return nil, err
		}
		if strings.TrimSpace(failure.String) != "" {
			failures = append(failures, limitAIText(failure.String, 140))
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

func buildOfflineInspectionItems(profile string, failures, existing []string) []string {
	text := normalizeOfflineInspectionText(profile)
	items := []string{
		"بازدید ظاهری بدنه و اجزای قابل مشاهده از نظر ترک، شکستگی، خوردگی یا شل‌شدگی",
		"کنترل صدا و لرزش غیرعادی دستگاه در شرایط کار عادی و ایمن",
		"بررسی نشتی روغن، آب یا هوای فشرده در بخش‌های مربوط",
		"بررسی سلامت حفاظ‌ها و تجهیزات ایمنی و اطمینان از دسترس‌پذیری توقف اضطراری",
		"بررسی تمیزی دستگاه و تجمع براده یا گردوغبار در نقاط قابل دسترس",
	}

	if offlineHasAny(text, "موتور", "الکتروموتور", "motor") {
		items = append(items,
			"کنترل دمای غیرعادی موتور و وضعیت تهویه و فن خنک‌کننده",
			"بررسی وضعیت یاتاقان‌های موتور از نظر صدا، لرزش و نشانه‌های داغی",
			"بازدید ظاهری کابل، جعبه ترمینال و اتصالات موتور پس از ایزوله‌سازی انرژی",
		)
	}
	if offlineHasAny(text, "هیدرولیک", "hydraulic") {
		items = append(items,
			"کنترل سطح و وضعیت ظاهری روغن هیدرولیک طبق نشانگر و دستورالعمل دستگاه",
			"بررسی نشتی در شیلنگ‌ها، اتصالات، سیلندرها و مجموعه پاورپک هیدرولیک",
			"بررسی وضعیت فیلترها و نشانگر گرفتگی فیلتر هیدرولیک",
			"کنترل صدای غیرعادی پمپ و نوسان غیرعادی نشانگر فشار",
		)
	}
	if offlineHasAny(text, "پنوماتیک", "هوای فشرده", "pneumatic") {
		items = append(items,
			"بررسی نشتی هوای فشرده در شیلنگ‌ها، اتصالات و واحد مراقبت",
			"کنترل وضعیت فیلتر، رگلاتور و تخلیه آب واحد مراقبت پنوماتیک",
			"بررسی عملکرد ظاهری شیرها و عملگرهای پنوماتیک",
		)
	}
	if offlineHasAny(text, "گیربکس", "جعبه دنده", "gearbox") {
		items = append(items,
			"کنترل سطح و نشتی روغن گیربکس طبق نشانگر دستگاه",
			"بررسی صدای غیرعادی، داغی و لرزش مجموعه گیربکس",
			"بازدید کوپلینگ و اتصالات انتقال قدرت از نظر لقی یا آسیب",
		)
	}
	if offlineHasAny(text, "پمپ", "pump") {
		items = append(items,
			"بررسی نشتی آب‌بند و اتصالات مکش و دهش پمپ",
			"کنترل صدای غیرعادی، لرزش و وضعیت یاتاقان‌های پمپ",
			"بررسی تغییر غیرعادی جریان یا فشار خروجی نسبت به وضعیت معمول بهره‌برداری",
		)
	}
	if offlineHasAny(text, "کمپرسور", "compressor") {
		items = append(items,
			"بررسی وضعیت فیلترهای ورودی و مسیر خنک‌کاری کمپرسور",
			"کنترل نشتی هوا و تخلیه کندانس از مخزن و جداکننده‌ها",
			"بررسی دمای کارکرد و صدای غیرعادی کمپرسور",
		)
	}
	if offlineHasAny(text, "نقاله", "کانوایر", "conveyor") {
		items = append(items,
			"بررسی وضعیت تسمه یا زنجیر نقاله از نظر سایش، پارگی و کشش غیرعادی",
			"بازدید رولیک‌ها، چرخ‌زنجیرها و یاتاقان‌های مسیر انتقال",
			"کنترل حفاظ‌ها و کلیدهای توقف اضطراری مسیر نقاله",
		)
	}
	if offlineHasAny(text, "cnc", "فرز", "تراش", "ماشینکاری", "اسپیندل", "spindle") {
		items = append(items,
			"بررسی صدای غیرعادی و لرزش اسپیندل و وضعیت خنک‌کاری آن",
			"کنترل روانکاری راهنماها و محورهای حرکتی طبق دستورالعمل سازنده",
			"بررسی عملکرد تعویض ابزار و وضعیت نگهدارنده ابزار",
			"کنترل تخلیه براده و وضعیت سیستم خنک‌کاری و جمع‌آوری مایع برش",
			"بررسی قفل درب، حفاظ‌ها و کلیدهای ایمنی دستگاه",
		)
	}
	if offlineHasAny(text, "تابلو", "برق", "plc", "اینورتر", "سروو", "servo") {
		items = append(items,
			"بررسی وضعیت فن‌ها و فیلترهای تهویه تابلو برق و کنترل",
			"بازدید ظاهری کابل‌ها و اتصالات تابلو پس از قطع و ایزوله‌سازی کامل انرژی",
			"بررسی ثبت آلارم‌های تکراری در PLC، درایوها و اینورترها",
			"کنترل آثار داغی، تغییر رنگ یا بوی غیرعادی در تجهیزات برقی بدون تماس با قسمت برق‌دار",
		)
	}
	if offlineHasAny(text, "روانکاری", "روغن", "گریس", "lubric") {
		items = append(items,
			"کنترل سطح مخازن روغن و وضعیت روانکاری نقاط تعریف‌شده طبق برنامه سازنده",
			"بررسی نشتی و گرفتگی ظاهری مسیرهای روغن‌کاری و گریس‌کاری",
		)
	}
	for _, failure := range failures {
		failure = strings.TrimSpace(failure)
		if failure == "" {
			continue
		}
		items = append(items, "پیگیری مجدد و اطمینان از رفع خرابی ثبت‌شده: "+limitAIText(failure, 120))
	}
	return filterUniqueAIInspectionItems(items, existing)
}

func normalizeOfflineInspectionText(value string) string {
	value = strings.ToLower(value)
	return strings.NewReplacer(
		"ي", "ی", "ى", "ی", "ك", "ک", "ۀ", "ه", "ة", "ه",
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
