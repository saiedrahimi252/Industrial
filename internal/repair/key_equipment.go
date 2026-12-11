package repair

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/saiedrahimi252/industrial/internal/auth"
	"github.com/saiedrahimi252/industrial/internal/jalali"
	"github.com/saiedrahimi252/industrial/internal/tenant"
	"github.com/saiedrahimi252/industrial/internal/web"
	"github.com/xuri/excelize/v2"
)

//go:embed key_equipment_template.xlsx
var keyEquipmentTemplateFS embed.FS

type KeyEquipmentHandler struct {
	Tenants  tenant.Repository
	Sessions *auth.SessionManager
}

type keyEquipmentRow struct {
	Cod, Name, LinkedDeviceCod                                                       string
	MachineCount, Bottleneck, ProductCount, ShiftWork, MTBF                          string
	ExternalParts, DowntimeHours, MachineAge, SpareParts, RepeatedStops              string
	CustomerImpact, QualityImpact, Score, Classification                             string
	SubstituteCodes, SubstituteNames, ContractorAlternative, ManualFields, UpdatedAt string
}
type keyEquipmentField struct {
	Key, Label string
	Options    []string
}

var keyEquipmentFields = []keyEquipmentField{
	{"machine_count", "تعداد ماشین در سازمان", []string{"1", "2", ">2"}},
	{"bottleneck", "تجهیز گلوگاهی است؟", []string{"بله", "خیر"}},
	{"product_count", "تولید چند قطعه متفاوت؟", []string{"بله", "خیر"}},
	{"mtbf", "MTBF", []string{"<430", ">=430"}},
	{"external_parts", "امکان تامین قطعه از خارج شرکت؟", []string{"خیر", "0.5", "1"}},
	{"downtime_hours", "جمع توقفات یک سال گذشته (ساعت)", []string{">100", "50-100", "<50"}},
	{"machine_age", "سن کاری ماشین", []string{">10سال", "<=10سال"}},
	{"spare_parts", "دسترسی قطعات یدکی", []string{"بله", "خیر"}},
	{"repeated_stops", "توقفات تکراری طی سال گذشته", []string{">3", "2-3", "<2"}},
	{"customer_impact", "تاثیر در سفارش مشتری", []string{"زیاد", "متوسط", "کم"}},
	{"quality_impact", "تاثیر در کیفیت محصول", []string{"زیاد", "متوسط", "کم"}},
}
var keyEquipmentWeights = map[string]map[string]int{
	"machine_count": {"1": 30, "2": 9, ">2": 0}, "bottleneck": {"بله": 10, "خیر": 0},
	"product_count": {"بله": 30, "خیر": 0}, "mtbf": {"<430": 5, ">=430": 3},
	"external_parts": {"خیر": 20, "0.5": 6, "1": 0}, "downtime_hours": {">100": 30, "50-100": 15, "<50": 0},
	"machine_age": {">10سال": 0, "<=10سال": 5}, "spare_parts": {"بله": 0, "خیر": 5},
	"repeated_stops": {">3": 30, "2-3": 15, "<2": 0}, "customer_impact": {"زیاد": 30, "متوسط": 15, "کم": 0},
	"quality_impact": {"زیاد": 5, "متوسط": 3, "کم": 0},
}

func keyEquipmentScore(v map[string]string) int {
	n := 0
	for k, w := range keyEquipmentWeights {
		n += w[strings.TrimSpace(v[k])]
	}
	return n
}
func keyEquipmentClass(n int) string {
	if n > 100 {
		return "کلیدی"
	}
	if n < 80 {
		return "عادی"
	}
	return "نیمه کلیدی"
}
func keyEquipmentNormalize(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.NewReplacer("ي", "ی", "ك", "ک", "ۀ", "ه", "‌", " ", "_", " ").Replace(v)
	return strings.Join(strings.Fields(v), " ")
}
func keyEquipmentCode(v string) string {
	v = strings.ToUpper(strings.ReplaceAll(keyEquipmentNormalize(v), " ", ""))
	i := 0
	for i < len(v) {
		r, size := utf8.DecodeRuneInString(v[i:])
		if !unicode.IsLetter(r) {
			break
		}
		i += size
	}
	if i == 0 || i == len(v) {
		return v
	}
	digits := strings.TrimLeft(v[i:], "0")
	if digits == "" {
		digits = "0"
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return v
	}
	return v[:i] + fmt.Sprintf("%03d", n)
}
func keyEquipmentMachine(name string) bool {
	n := keyEquipmentNormalize(name)
	for _, p := range []string{"سالن", "انبار", "ساختمان", "متفرقه"} {
		if strings.Contains(n, p) {
			return false
		}
	}
	return n != "" && n != "ساخت"
}
func keyEquipmentTokens(name string) map[string]bool {
	stop := map[string]bool{
		"دستگاه": true, "ماشین": true, "ماشين": true, "cnc": true, "پژو": true,
		"نيسان": true, "نیسان": true, "پرايد": true, "پراید": true, "بازاری": true,
		"بازاري": true, "ef7": true, "tu5": true, "ohv": true,
		"1": true, "2": true, "3": true, "4": true, "5": true, "6": true, "7": true,
		"8": true, "9": true, "10": true, "11": true, "12": true, "13": true,
		"14": true, "15": true, "16": true, "17": true, "18": true, "19": true,
		"20": true, "21": true, "22": true, "23": true, "24": true, "25": true,
		"26": true, "27": true,
	}
	out := map[string]bool{}
	n := strings.NewReplacer("-", " ", "/", " ").Replace(keyEquipmentNormalize(name))
	for _, t := range strings.FieldsFunc(n, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(t)) > 2 && !stop[t] {
			out[t] = true
		}
	}
	return out
}

type keyEquipmentDevice struct{ Cod, Name string }
type keyEquipmentSubstitute struct {
	Score     int
	Cod, Name string
}

func keyEquipmentSubstitutes(ds []keyEquipmentDevice, cod, name string) []keyEquipmentSubstitute {
	base := keyEquipmentTokens(name)
	if len(base) == 0 {
		return nil
	}
	out := []keyEquipmentSubstitute{}
	for _, d := range ds {
		if d.Cod == cod {
			continue
		}
		t := keyEquipmentTokens(d.Name)
		if base["فرز"] && base["نشیمنگاه"] && base["پیچ"] {
			if t["فرز"] && t["نشیمنگاه"] && t["پیچ"] {
				out = append(out, keyEquipmentSubstitute{100, d.Cod, d.Name})
			}
			continue
		}
		if base["سوراخ"] && base["روغن"] {
			if t["سوراخ"] && t["روغن"] {
				out = append(out, keyEquipmentSubstitute{100, d.Cod, d.Name})
			}
			continue
		}
		common := 0
		for k := range base {
			if t[k] {
				common++
			}
		}
		score := common * 3
		for _, k := range []string{"فرز", "نشیمنگاه", "پیچ", "مهره", "جای", "خار", "جوینت", "فیس", "بغل"} {
			if base[k] && t[k] {
				switch k {
				case "نشیمنگاه":
					score += 8
				case "پیچ", "مهره":
					score += 5
				default:
					score += 4
				}
			}
		}
		if score >= 9 && common > 0 {
			out = append(out, keyEquipmentSubstitute{score, d.Cod, d.Name})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return keyEquipmentNormalize(out[i].Name) < keyEquipmentNormalize(out[j].Name)
	})
	return out
}

func keyEquipmentManual(raw string) map[string]bool {
	m := map[string]bool{}
	var a []string
	_ = json.Unmarshal([]byte(raw), &a)
	for _, v := range a {
		m[v] = true
	}
	return m
}
func keyEquipmentManualJSON(m map[string]bool) string {
	a := []string{}
	for k, v := range m {
		if v {
			a = append(a, k)
		}
	}
	sort.Strings(a)
	b, _ := json.Marshal(a)
	return string(b)
}
func keyEquipmentFieldValue(r keyEquipmentRow, k string) string {
	switch k {
	case "machine_count":
		return r.MachineCount
	case "bottleneck":
		return r.Bottleneck
	case "product_count":
		return r.ProductCount
	case "mtbf":
		return r.MTBF
	case "external_parts":
		return r.ExternalParts
	case "downtime_hours":
		return r.DowntimeHours
	case "machine_age":
		return r.MachineAge
	case "spare_parts":
		return r.SpareParts
	case "repeated_stops":
		return r.RepeatedStops
	case "customer_impact":
		return r.CustomerImpact
	case "quality_impact":
		return r.QualityImpact
	}
	return ""
}
func keyEquipmentSetField(r *keyEquipmentRow, k, v string) {
	switch k {
	case "machine_count":
		r.MachineCount = v
	case "bottleneck":
		r.Bottleneck = v
	case "product_count":
		r.ProductCount = v
	case "mtbf":
		r.MTBF = v
	case "external_parts":
		r.ExternalParts = v
	case "downtime_hours":
		r.DowntimeHours = v
	case "machine_age":
		r.MachineAge = v
	case "spare_parts":
		r.SpareParts = v
	case "repeated_stops":
		r.RepeatedStops = v
	case "customer_impact":
		r.CustomerImpact = v
	case "quality_impact":
		r.QualityImpact = v
	}
}

func keyEquipmentReadRows(ctx context.Context, db *sql.DB) ([]keyEquipmentRow, error) {
	rows, e := db.QueryContext(ctx, "SELECT cod,ISNULL(name,''),ISNULL(linked_device_cod,''),ISNULL(machine_count,''),ISNULL(bottleneck,''),ISNULL(product_count,''),ISNULL(shift_work,''),ISNULL(mtbf,''),ISNULL(external_parts,''),ISNULL(downtime_hours,''),ISNULL(machine_age,''),ISNULL(spare_parts,''),ISNULL(repeated_stops,''),ISNULL(customer_impact,''),ISNULL(quality_impact,''),ISNULL(score,''),ISNULL(classification,''),ISNULL(substitute_codes,''),ISNULL(substitute_names,''),ISNULL(contractor_alternative,''),ISNULL(manual_fields,''),ISNULL(updated_at,'') FROM dbo.key_equipment ORDER BY cod")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []keyEquipmentRow{}
	for rows.Next() {
		var x keyEquipmentRow
		if e := rows.Scan(&x.Cod, &x.Name, &x.LinkedDeviceCod, &x.MachineCount, &x.Bottleneck, &x.ProductCount, &x.ShiftWork, &x.MTBF, &x.ExternalParts, &x.DowntimeHours, &x.MachineAge, &x.SpareParts, &x.RepeatedStops, &x.CustomerImpact, &x.QualityImpact, &x.Score, &x.Classification, &x.SubstituteCodes, &x.SubstituteNames, &x.ContractorAlternative, &x.ManualFields, &x.UpdatedAt); e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func keyEquipmentCell(f *excelize.File, s string, c, r int) string {
	cell, e := excelize.CoordinatesToCellName(c, r)
	if e != nil {
		return ""
	}
	v, _ := f.GetCellValue(s, cell)
	return strings.TrimSpace(v)
}
func keyEquipmentOption(f *excelize.File, row int, cols []int, opts []string) string {
	for i, c := range cols {
		if keyEquipmentCell(f, "01", c, row) != "" {
			return opts[i]
		}
	}
	return ""
}
func keyEquipmentLoadDevices(db *sql.DB) ([]keyEquipmentDevice, error) {
	rows, e := db.Query("SELECT cod,ISNULL(name,'') FROM dbo.dastgahjadid ORDER BY cod")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []keyEquipmentDevice{}
	for rows.Next() {
		var d keyEquipmentDevice
		if e := rows.Scan(&d.Cod, &d.Name); e != nil {
			return nil, e
		}
		if keyEquipmentMachine(d.Name) {
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

type keyEquipmentFailureRecord struct {
	Code, Downtime, RequestDate string
	Accidental, Repeated        bool
}

type keyEquipmentFailureStats struct {
	DowntimeHours float64
	HasDowntime   bool
	FailureDates  []time.Time
	RepeatedStops int64
}

func keyEquipmentDate(raw string) (time.Time, bool) {
	parsed, ok := jalali.ParseJalaliDate(strings.TrimSpace(raw))
	if !ok {
		return time.Time{}, false
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), true
}

func keyEquipmentHours(raw string) (float64, bool) {
	raw = strings.TrimSpace(normalizeDigits(raw))
	if raw == "" {
		return 0, false
	}
	if strings.Contains(raw, ":") {
		parts := strings.Split(raw, ":")
		if len(parts) != 2 {
			return 0, false
		}
		hours, errHours := strconv.ParseFloat(parts[0], 64)
		minutes, errMinutes := strconv.ParseFloat(parts[1], 64)
		if errHours != nil || errMinutes != nil || hours < 0 || minutes < 0 || minutes >= 60 {
			return 0, false
		}
		return hours + minutes/60, true
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func keyEquipmentMachineCount(count int) string {
	switch {
	case count <= 1:
		return "1"
	case count == 2:
		return "2"
	default:
		return ">2"
	}
}

// A device is considered similar only when its alphabetic code family matches
// and at least half of the smaller set of meaningful name tokens is shared.
func keyEquipmentCodePrefix(code string) string {
	normalized := keyEquipmentCode(code)
	for i := 0; i < len(normalized); {
		r, size := utf8.DecodeRuneInString(normalized[i:])
		if !unicode.IsLetter(r) {
			return normalized[:i]
		}
		i += size
	}
	return normalized
}

func keyEquipmentSimilarMachine(a, b keyEquipmentDevice) bool {
	prefix := keyEquipmentCodePrefix(a.Cod)
	if prefix == "" || prefix != keyEquipmentCodePrefix(b.Cod) {
		return false
	}
	aTokens := keyEquipmentTokens(a.Name)
	bTokens := keyEquipmentTokens(b.Name)
	if len(aTokens) == 0 || len(bTokens) == 0 {
		return keyEquipmentNormalize(a.Name) != "" &&
			keyEquipmentNormalize(a.Name) == keyEquipmentNormalize(b.Name)
	}
	common := 0
	for token := range aTokens {
		if bTokens[token] {
			common++
		}
	}
	smaller := len(aTokens)
	if len(bTokens) < smaller {
		smaller = len(bTokens)
	}
	return common > 0 && common*2 >= smaller
}

func keyEquipmentSimilarMachineCount(devices []keyEquipmentDevice, target keyEquipmentDevice) int {
	count := 0
	for _, candidate := range devices {
		if keyEquipmentSimilarMachine(target, candidate) {
			count++
		}
	}
	return count
}

func keyEquipmentDowntimeCategory(hours float64) string {
	if hours > 100 {
		return ">100"
	}
	if hours >= 50 {
		return "50-100"
	}
	return "<50"
}

func keyEquipmentRepeatedCategory(count int64) string {
	if count > 3 {
		return ">3"
	}
	if count >= 2 {
		return "2-3"
	}
	return "<2"
}

func keyEquipmentMTBFCategory(dates []time.Time) string {
	if len(dates) < 2 {
		return ""
	}
	sorted := append([]time.Time(nil), dates...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	var totalHours float64
	for i := 1; i < len(sorted); i++ {
		totalHours += sorted[i].Sub(sorted[i-1]).Hours()
	}
	averageHours := totalHours / float64(len(sorted)-1)
	if averageHours < 430 {
		return "<430"
	}
	return ">=430"
}

func keyEquipmentMachineAgeCategory(manufactureDate, commissioningDate, today string) string {
	start, ok := keyEquipmentDate(commissioningDate)
	if !ok {
		start, ok = keyEquipmentDate(manufactureDate)
	}
	if !ok {
		return ""
	}
	current, ok := keyEquipmentDate(today)
	if !ok {
		return ""
	}
	if current.After(start.AddDate(10, 0, 0)) {
		return ">10سال"
	}
	return "<=10سال"
}

func keyEquipmentAutoFill(ctx context.Context, db *sql.DB, devices []keyEquipmentDevice) error {


	failureRows, err := db.QueryContext(ctx, `SELECT ISNULL(codedastgah,''), ISNULL(CONVERT(varchar(100),timetavaghofdastgah),''), ISNULL(tarikhdarkhast,''), ISNULL(etefaghi,0), ISNULL(tekrary,0)
FROM dbo.data
WHERE ISNULL(etefaghi,0)=1 OR ISNULL(tekrary,0)=1`)
	if err != nil {
		return fmt.Errorf("read key-equipment failure history: %w", err)
	}
	stats := make(map[string]*keyEquipmentFailureStats)
	for failureRows.Next() {
		var record keyEquipmentFailureRecord
		var accidental, repeated int64
		if err := failureRows.Scan(&record.Code, &record.Downtime, &record.RequestDate, &accidental, &repeated); err != nil {
			failureRows.Close()
			return fmt.Errorf("scan key-equipment failure history: %w", err)
		}
		record.Code = keyEquipmentCode(record.Code)
		record.Accidental, record.Repeated = accidental == 1, repeated == 1
		if record.Code == "" {
			continue
		}
		item := stats[record.Code]
		if item == nil {
			item = &keyEquipmentFailureStats{}
			stats[record.Code] = item
		}
		if record.Accidental {
			if date, ok := keyEquipmentDate(record.RequestDate); ok {
				item.FailureDates = append(item.FailureDates, date)
			}
			if hours, ok := keyEquipmentHours(record.Downtime); ok {
				item.DowntimeHours += hours
				item.HasDowntime = true
			}
		}
		if record.Repeated {
			item.RepeatedStops++
		}
	}
	if err := failureRows.Err(); err != nil {
		failureRows.Close()
		return fmt.Errorf("iterate key-equipment failure history: %w", err)
	}
	failureRows.Close()

	manufactureDates := make(map[string]string)
	commissioningDates := make(map[string]string)
	passportRows, err := db.QueryContext(ctx, `SELECT device_cod, ISNULL(manufacture_date,''), ISNULL(commissioning_date,'') FROM dbo.machine_passport`)
	if err != nil {
		return fmt.Errorf("read key-equipment passport dates: %w", err)
	}
	for passportRows.Next() {
		var code, manufacture, commissioning string
		if err := passportRows.Scan(&code, &manufacture, &commissioning); err != nil {
			passportRows.Close()
			return fmt.Errorf("scan key-equipment passport dates: %w", err)
		}
		code = keyEquipmentCode(code)
		manufactureDates[code] = manufacture
		commissioningDates[code] = commissioning
	}
	if err := passportRows.Err(); err != nil {
		passportRows.Close()
		return fmt.Errorf("iterate key-equipment passport dates: %w", err)
	}
	passportRows.Close()

	rows, err := keyEquipmentReadRows(ctx, db)
	if err != nil {
		return err
	}
	byCode := make(map[string]keyEquipmentRow, len(rows))
	for _, row := range rows {
		byCode[row.Cod] = row
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	today := jalali.TodayString()
	for _, device := range devices {
		row, ok := byCode[device.Cod]
		if !ok {
			continue
		}
		manual := keyEquipmentManual(row.ManualFields)
		changed := false
		setAutomatic := func(key, value string) {
			if manual[key] {
				return
			}
			if keyEquipmentFieldValue(row, key) != value {
				keyEquipmentSetField(&row, key, value)
				changed = true
			}
		}

		setAutomatic("machine_count", keyEquipmentMachineCount(keyEquipmentSimilarMachineCount(devices, device)))
		item := stats[keyEquipmentCode(device.Cod)]
		if item == nil {
			item = &keyEquipmentFailureStats{}
		}
		mtbf := keyEquipmentMTBFCategory(item.FailureDates)
		downtime := ""
		if item.HasDowntime {
			downtime = keyEquipmentDowntimeCategory(item.DowntimeHours)
		}
		setAutomatic("mtbf", mtbf)
		setAutomatic("downtime_hours", downtime)
		setAutomatic("repeated_stops", keyEquipmentRepeatedCategory(item.RepeatedStops))
		age := keyEquipmentMachineAgeCategory(manufactureDates[keyEquipmentCode(device.Cod)], commissioningDates[keyEquipmentCode(device.Cod)], today)
		setAutomatic("machine_age", age)

		if !changed {
			continue
		}
		values := map[string]string{
			"machine_count": row.MachineCount, "bottleneck": row.Bottleneck, "product_count": row.ProductCount,
			"mtbf": row.MTBF, "external_parts": row.ExternalParts, "downtime_hours": row.DowntimeHours,
			"machine_age": row.MachineAge, "spare_parts": row.SpareParts, "repeated_stops": row.RepeatedStops,
			"customer_impact": row.CustomerImpact, "quality_impact": row.QualityImpact,
		}
		score := keyEquipmentScore(values)
		if _, err := tx.ExecContext(ctx, `UPDATE dbo.key_equipment SET machine_count=@p1,mtbf=@p2,downtime_hours=@p3,repeated_stops=@p4,machine_age=@p5,score=@p6,classification=@p7,updated_at=SYSUTCDATETIME() WHERE cod=@p8`,
			row.MachineCount, row.MTBF, row.DowntimeHours, row.RepeatedStops, row.MachineAge, strconv.Itoa(score), keyEquipmentClass(score), device.Cod); err != nil {
			return fmt.Errorf("update automatic key-equipment metrics for %s: %w", device.Cod, err)
		}
	}
	return tx.Commit()
}

func keyEquipmentEnsure(db *sql.DB) error {
	if _, e := db.Exec(`IF OBJECT_ID(N'dbo.key_equipment_meta',N'U') IS NULL CREATE TABLE dbo.key_equipment_meta ([key] NVARCHAR(255) NOT NULL PRIMARY KEY,[value] NVARCHAR(MAX) NULL)`); e != nil {
		return e
	}
	var seeded int
	if e := db.QueryRow("SELECT COUNT(1) FROM dbo.key_equipment_meta WHERE [key]=N'seed_version'").Scan(&seeded); e != nil {
		return e
	}
	if seeded == 0 {
		raw, e := keyEquipmentTemplateFS.ReadFile("key_equipment_template.xlsx")
		if e != nil {
			return e
		}
		book, e := excelize.OpenReader(bytes.NewReader(raw))
		if e != nil {
			return e
		}
		defer book.Close()
		ds, e := keyEquipmentLoadDevices(db)
		if e != nil {
			return e
		}
		by := map[string]keyEquipmentDevice{}
		for _, d := range ds {
			by[keyEquipmentCode(d.Cod)] = d
		}
		for row := 9; row <= 121; row++ {
			code := keyEquipmentCell(book, "01", 4, row)
			d, ok := by[keyEquipmentCode(code)]
			if code == "" || !ok {
				continue
			}
			v := map[string]string{
				"machine_count": keyEquipmentOption(book, row, []int{5, 6, 7}, []string{"1", "2", ">2"}), "bottleneck": keyEquipmentOption(book, row, []int{8, 9}, []string{"بله", "خیر"}),
				"product_count": keyEquipmentOption(book, row, []int{10, 11}, []string{"بله", "خیر"}), "mtbf": keyEquipmentOption(book, row, []int{12, 13}, []string{"<430", ">=430"}),
				"external_parts": keyEquipmentOption(book, row, []int{14, 15, 16}, []string{"خیر", "0.5", "1"}), "downtime_hours": keyEquipmentOption(book, row, []int{17, 18, 19}, []string{">100", "50-100", "<50"}),
				"machine_age": keyEquipmentOption(book, row, []int{20, 21}, []string{">10سال", "<=10سال"}), "spare_parts": keyEquipmentOption(book, row, []int{22, 23}, []string{"بله", "خیر"}),
				"repeated_stops": keyEquipmentOption(book, row, []int{24, 25, 26}, []string{">3", "2-3", "<2"}), "customer_impact": keyEquipmentOption(book, row, []int{27, 28, 29}, []string{"زیاد", "متوسط", "کم"}),
				"quality_impact": keyEquipmentOption(book, row, []int{30, 31, 32}, []string{"زیاد", "متوسط", "کم"}),
			}
			score := keyEquipmentScore(v)
			_, e = db.Exec(`IF EXISTS(SELECT 1 FROM dbo.key_equipment WHERE cod=@p1)
UPDATE dbo.key_equipment SET name=@p2,linked_device_cod=@p1,
machine_count=CASE WHEN @p3<>N'' THEN @p3 ELSE machine_count END,
bottleneck=CASE WHEN @p4<>N'' THEN @p4 ELSE bottleneck END,
product_count=CASE WHEN @p5<>N'' THEN @p5 ELSE product_count END,
mtbf=CASE WHEN @p6<>N'' THEN @p6 ELSE mtbf END,
external_parts=CASE WHEN @p7<>N'' THEN @p7 ELSE external_parts END,
downtime_hours=CASE WHEN @p8<>N'' THEN @p8 ELSE downtime_hours END,
machine_age=CASE WHEN @p9<>N'' THEN @p9 ELSE machine_age END,
spare_parts=CASE WHEN @p10<>N'' THEN @p10 ELSE spare_parts END,
repeated_stops=CASE WHEN @p11<>N'' THEN @p11 ELSE repeated_stops END,
customer_impact=CASE WHEN @p12<>N'' THEN @p12 ELSE customer_impact END,
quality_impact=CASE WHEN @p13<>N'' THEN @p13 ELSE quality_impact END,
score=@p14,classification=@p15
WHERE cod=@p1
ELSE INSERT INTO dbo.key_equipment(cod,name,linked_device_cod,machine_count,bottleneck,product_count,mtbf,external_parts,downtime_hours,machine_age,spare_parts,repeated_stops,customer_impact,quality_impact,score,classification,manual_fields,updated_at)
VALUES(@p1,@p2,@p1,@p3,@p4,@p5,@p6,@p7,@p8,@p9,@p10,@p11,@p12,@p13,@p14,@p15,N'[]',SYSUTCDATETIME())`, d.Cod, d.Name, v["machine_count"], v["bottleneck"], v["product_count"], v["mtbf"], v["external_parts"], v["downtime_hours"], v["machine_age"], v["spare_parts"], v["repeated_stops"], v["customer_impact"], v["quality_impact"], strconv.Itoa(score), keyEquipmentClass(score))
			if e != nil {
				return e
			}
		}
		for row := 6; row <= 66; row++ {
			code := keyEquipmentCell(book, "تجهیزات کلیدی بر اساس کارنامه", 5, row)
			if code == "" {
				continue
			}
			d, ok := by[keyEquipmentCode(code)]
			if !ok {
				continue
			}
			names := keyEquipmentCell(book, "تجهیزات کلیدی بر اساس کارنامه", 6, row)
			codes := keyEquipmentCell(book, "تجهیزات کلیدی بر اساس کارنامه", 7, row)
			contractor := keyEquipmentCell(book, "تجهیزات کلیدی بر اساس کارنامه", 8, row)
			manual := map[string]bool{}
			if names != "" || codes != "" {
				manual["substitute_names"] = true
				manual["substitute_codes"] = true
			}
			if contractor != "" {
				manual["contractor_alternative"] = true
			}
			if _, e := db.Exec("UPDATE dbo.key_equipment SET substitute_names=@p1,substitute_codes=@p2,contractor_alternative=@p3,manual_fields=@p4 WHERE cod=@p5", names, codes, contractor, keyEquipmentManualJSON(manual), d.Cod); e != nil {
				return e
			}
		}
		if _, e := db.Exec("INSERT INTO dbo.key_equipment_meta([key],[value]) VALUES(N'seed_version',N'2026-09-12-v4')"); e != nil {
			return e
		}
	}
	ds, e := keyEquipmentLoadDevices(db)
	if e != nil {
		return e
	}
	for _, d := range ds {
		if _, e := db.Exec(`IF EXISTS(SELECT 1 FROM dbo.key_equipment WHERE cod=@p1) UPDATE dbo.key_equipment SET name=@p2,linked_device_cod=@p1 WHERE cod=@p1
ELSE INSERT INTO dbo.key_equipment(cod,name,linked_device_cod,manual_fields,updated_at) VALUES(@p1,@p2,@p1,N'[]',SYSUTCDATETIME())`, d.Cod, d.Name); e != nil {
			return e
		}
	}
	return nil
}
func keyEquipmentSuggest(db *sql.DB, ctx context.Context, rows []keyEquipmentRow, ds []keyEquipmentDevice) error {
	var done int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(1) FROM dbo.key_equipment_meta WHERE [key]=N'substitute_fix_v2'").Scan(&done); err != nil {
		return err
	}
	if done > 0 {
		return nil
	}
	by := map[string]keyEquipmentRow{}
	for _, r := range rows {
		by[r.Cod] = r
	}
	for _, d := range ds {
		r, ok := by[d.Cod]
		if !ok {
			continue
		}
		manual := keyEquipmentManual(r.ManualFields)
		if r.Classification != "کلیدی" {
			if _, err := db.ExecContext(ctx, "UPDATE dbo.key_equipment SET substitute_names=N'', substitute_codes=N'' WHERE cod=@p1", d.Cod); err != nil {
				return err
			}
			continue
		}
		if manual["substitute_names"] || manual["substitute_codes"] {
			continue
		}
		subs := keyEquipmentSubstitutes(ds, d.Cod, d.Name)
		names, codes := []string{}, []string{}
		for _, sub := range subs {
			names = append(names, sub.Name)
			codes = append(codes, sub.Cod)
		}
		if _, err := db.ExecContext(ctx, "UPDATE dbo.key_equipment SET substitute_names=@p1,substitute_codes=@p2 WHERE cod=@p3", strings.Join(names, "، "), strings.Join(codes, ", "), d.Cod); err != nil {
			return err
		}
	}
	_, err := db.ExecContext(ctx, "IF NOT EXISTS(SELECT 1 FROM dbo.key_equipment_meta WHERE [key]=N'substitute_fix_v2') INSERT INTO dbo.key_equipment_meta([key],[value]) VALUES(N'substitute_fix_v2',N'1')")
	return err
}
func (h KeyEquipmentHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, e := h.Sessions.Get(r)
	if e != nil || s.UserID == 0 || s.CompanyDB == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !legacyAllowed(&s, "repair.key_equipment") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	db, e := h.Tenants.ConfiguredCompanyDB(r.Context(), s.CompanyDB)
	if e != nil {
		http.Error(w, "company database unavailable", 500)
		return
	}
	if e = keyEquipmentEnsure(db); e != nil {
		log.Printf("key equipment initialization failed: %v", e)
		http.Error(w, "آماده‌سازی بخش تجهیزات کلیدی ناموفق بود", 500)
		return
	}
	if r.Method == http.MethodGet {
		autoDevices, err := keyEquipmentLoadDevices(db)
		if err != nil {
			http.Error(w, "خطا در دریافت فهرست دستگاه‌ها", http.StatusInternalServerError)
			return
		}
		if err := keyEquipmentAutoFill(r.Context(), db, autoDevices); err != nil {
			log.Printf("key equipment automatic metrics failed: %v", err)
			http.Error(w, "محاسبه خودکار معیارهای تجهیزات کلیدی ناموفق بود", http.StatusInternalServerError)
			return
		}
	}
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/export") {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		h.export(w, r, db)
		return
	}
	if r.Method == http.MethodPost {
		if e = r.ParseForm(); e != nil {
			http.Error(w, "اطلاعات فرم معتبر نیست", 400)
			return
		}
		if !auth.ValidCSRFToken(s.CSRFToken, r.FormValue("csrf_token")) {
			http.Error(w, "درخواست نامعتبر است؛ صفحه را تازه‌سازی کنید", 403)
			return
		}
		if s.Role != "admin" && s.PermissionModes["repair.key_equipment"] == "view" {
			http.Error(w, "این دسترسی فقط مشاهده است", 403)
			return
		}
		if e = h.save(r, db); e != nil {
			log.Printf("key equipment save failed: %v", e)
			http.Error(w, "ذخیره اطلاعات تجهیزات کلیدی ناموفق بود", 500)
			return
		}
		http.Redirect(w, r, "/key-equipment?saved=1", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	rows, e := keyEquipmentReadRows(r.Context(), db)
	if e != nil {
		http.Error(w, "خطا در دریافت تجهیزات کلیدی", 500)
		return
	}
	ds, e := keyEquipmentLoadDevices(db)
	if e != nil {
		http.Error(w, "خطا در دریافت فهرست دستگاه‌ها", 500)
		return
	}
	if e = keyEquipmentSuggest(db, r.Context(), rows, ds); e != nil {
		log.Printf("key equipment substitutes: %v", e)
	}
	rows, e = keyEquipmentReadRows(r.Context(), db)
	if e != nil {
		http.Error(w, "خطا در دریافت تجهیزات کلیدی", 500)
		return
	}
	web.Render(w, "key_equipment.html", map[string]any{"CompanyName": s.CompanyName, "FullName": s.FullName, "CSRFToken": s.CSRFToken, "Rows": rows, "Fields": keyEquipmentFields, "ReadOnly": s.Role != "admin" && s.PermissionModes["repair.key_equipment"] == "view", "Saved": r.URL.Query().Get("saved") == "1"})
}
func (h KeyEquipmentHandler) save(r *http.Request, db *sql.DB) error {
	rows, e := keyEquipmentReadRows(r.Context(), db)
	if e != nil {
		return e
	}
	cod := strings.TrimSpace(r.FormValue("cod"))
	targets := rows
	if cod != "" {
		targets = nil
		for _, x := range rows {
			if x.Cod == cod {
				targets = append(targets, x)
				break
			}
		}
	}
	tx, e := db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	allowed := map[string]bool{}
	for _, f := range keyEquipmentFields {
		allowed[f.Key] = true
	}
	allowed["substitute_names"] = true
	allowed["substitute_codes"] = true
	allowed["contractor_alternative"] = true
	saved := 0
	for _, old := range targets {
		manual := keyEquipmentManual(old.ManualFields)
		values := map[string]string{}
		changed := false
		for k := range allowed {
			field := k + "__" + old.Cod
			if _, ok := r.Form[field]; !ok {
				continue
			}
			v := strings.TrimSpace(r.FormValue(field))
			values[k] = v
			changed = true
			if k != "substitute_names" && k != "substitute_codes" && k != "contractor_alternative" {
				manual[k] = true
			}
		}
		if !changed {
			continue
		}
		for k, v := range values {
			if _, ok := keyEquipmentWeights[k]; ok && v != "" {
				valid := false
				for _, f := range keyEquipmentFields {
					if f.Key == k {
						for _, o := range f.Options {
							if v == o {
								valid = true
							}
						}
					}
				}
				if !valid {
					return fmt.Errorf("invalid %s", k)
				}
			}
		}
		x := old
		for k, v := range values {
			keyEquipmentSetField(&x, k, v)
			switch k {
			case "substitute_names":
				x.SubstituteNames = v
			case "substitute_codes":
				x.SubstituteCodes = v
			case "contractor_alternative":
				x.ContractorAlternative = v
			}
		}
		score := keyEquipmentScore(map[string]string{"machine_count": x.MachineCount, "bottleneck": x.Bottleneck, "product_count": x.ProductCount, "mtbf": x.MTBF, "external_parts": x.ExternalParts, "downtime_hours": x.DowntimeHours, "machine_age": x.MachineAge, "spare_parts": x.SpareParts, "repeated_stops": x.RepeatedStops, "customer_impact": x.CustomerImpact, "quality_impact": x.QualityImpact})
		class := keyEquipmentClass(score)
		if class != "کلیدی" {
			x.SubstituteNames = ""
			x.SubstituteCodes = ""
			delete(manual, "substitute_names")
			delete(manual, "substitute_codes")
		}
		_, e = tx.Exec("UPDATE dbo.key_equipment SET machine_count=@p1,bottleneck=@p2,product_count=@p3,mtbf=@p4,external_parts=@p5,downtime_hours=@p6,machine_age=@p7,spare_parts=@p8,repeated_stops=@p9,customer_impact=@p10,quality_impact=@p11,substitute_names=@p12,substitute_codes=@p13,contractor_alternative=@p14,score=@p15,classification=@p16,manual_fields=@p17,updated_at=SYSUTCDATETIME() WHERE cod=@p18", x.MachineCount, x.Bottleneck, x.ProductCount, x.MTBF, x.ExternalParts, x.DowntimeHours, x.MachineAge, x.SpareParts, x.RepeatedStops, x.CustomerImpact, x.QualityImpact, x.SubstituteNames, x.SubstituteCodes, x.ContractorAlternative, strconv.Itoa(score), class, keyEquipmentManualJSON(manual), old.Cod)
		if e != nil {
			return e
		}
		saved++
	}
	if saved == 0 {
		return fmt.Errorf("no rows saved")
	}
	return tx.Commit()
}
func keyEquipmentMark(f *excelize.File, sheet string, row int, cols []int, opts []string, value string) {
	for i, c := range cols {
		cell, e := excelize.CoordinatesToCellName(c, row)
		if e != nil {
			continue
		}
		if strings.TrimSpace(value) == opts[i] {
			_ = f.SetCellValue(sheet, cell, 1)
		} else {
			_ = f.SetCellValue(sheet, cell, nil)
		}
	}
}
func (h KeyEquipmentHandler) export(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	rows, e := keyEquipmentReadRows(r.Context(), db)
	if e != nil {
		http.Error(w, "دریافت اطلاعات خروجی ناموفق بود", 500)
		return
	}
	raw, e := keyEquipmentTemplateFS.ReadFile("key_equipment_template.xlsx")
	if e != nil {
		http.Error(w, "قالب Excel در دسترس نیست", 500)
		return
	}
	f, e := excelize.OpenReader(bytes.NewReader(raw))
	if e != nil {
		http.Error(w, "بازکردن قالب Excel ناموفق بود", 500)
		return
	}
	defer f.Close()
	by := map[string]keyEquipmentRow{}
	machines := []keyEquipmentRow{}
	for _, x := range rows {
		by[keyEquipmentCode(x.Cod)] = x
		if keyEquipmentMachine(x.Name) {
			machines = append(machines, x)
		}
	}
	sort.Slice(machines, func(i, j int) bool { return machines[i].Cod < machines[j].Cod })
	markMain := func(sheet string, row int, x keyEquipmentRow) {
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", row), x.Name)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", row), x.Cod)
		keyEquipmentMark(f, sheet, row, []int{5, 6, 7}, []string{"1", "2", ">2"}, x.MachineCount)
		keyEquipmentMark(f, sheet, row, []int{8, 9}, []string{"بله", "خیر"}, x.Bottleneck)
		keyEquipmentMark(f, sheet, row, []int{10, 11}, []string{"بله", "خیر"}, x.ProductCount)
		keyEquipmentMark(f, sheet, row, []int{12, 13}, []string{"<430", ">=430"}, x.MTBF)
		keyEquipmentMark(f, sheet, row, []int{14, 15, 16}, []string{"خیر", "0.5", "1"}, x.ExternalParts)
		keyEquipmentMark(f, sheet, row, []int{17, 18, 19}, []string{">100", "50-100", "<50"}, x.DowntimeHours)
		keyEquipmentMark(f, sheet, row, []int{20, 21}, []string{">10سال", "<=10سال"}, x.MachineAge)
		keyEquipmentMark(f, sheet, row, []int{22, 23}, []string{"بله", "خیر"}, x.SpareParts)
		keyEquipmentMark(f, sheet, row, []int{24, 25, 26}, []string{">3", "2-3", "<2"}, x.RepeatedStops)
		keyEquipmentMark(f, sheet, row, []int{27, 28, 29}, []string{"زیاد", "متوسط", "کم"}, x.CustomerImpact)
		keyEquipmentMark(f, sheet, row, []int{30, 31, 32}, []string{"زیاد", "متوسط", "کم"}, x.QualityImpact)
		sc := keyEquipmentScore(map[string]string{"machine_count": x.MachineCount, "bottleneck": x.Bottleneck, "product_count": x.ProductCount, "mtbf": x.MTBF, "external_parts": x.ExternalParts, "downtime_hours": x.DowntimeHours, "machine_age": x.MachineAge, "spare_parts": x.SpareParts, "repeated_stops": x.RepeatedStops, "customer_impact": x.CustomerImpact, "quality_impact": x.QualityImpact})
		_ = f.SetCellValue(sheet, fmt.Sprintf("AG%d", row), sc)
		_ = f.SetCellValue(sheet, fmt.Sprintf("AH%d", row), keyEquipmentClass(sc))
	}
	sheetRows, _ := f.GetRows("01")
	seen := map[string]bool{}
	for rr := 9; rr <= len(sheetRows); rr++ {
		code := keyEquipmentCell(f, "01", 4, rr)
		if code == "" {
			continue
		}
		seen[keyEquipmentCode(code)] = true
		if x, ok := by[keyEquipmentCode(code)]; ok {
			markMain("01", rr, x)
		}
	}
	rr := len(sheetRows) + 1
	if rr < 122 {
		rr = 122
	}
	for _, x := range machines {
		if seen[keyEquipmentCode(x.Cod)] {
			continue
		}
		_ = f.DuplicateRowTo("01", 9, rr)
		_ = f.SetCellValue("01", fmt.Sprintf("B%d", rr), rr-8)
		markMain("01", rr, x)
		rr++
	}
	if idx, er := f.GetSheetIndex("ابراهیمی"); er == nil && idx >= 0 {
		rows2, _ := f.GetRows("ابراهیمی")
		seen2 := map[string]bool{}
		for rr := 7; rr <= len(rows2); rr++ {
			code := keyEquipmentCell(f, "ابراهیمی", 4, rr)
			if code != "" {
				seen2[keyEquipmentCode(code)] = true
			}
		}
		rr := len(rows2) + 1
		for _, x := range machines {
			if seen2[keyEquipmentCode(x.Cod)] {
				continue
			}
			if rr > 7 {
				_ = f.DuplicateRowTo("ابراهیمی", 7, rr)
			}
			_ = f.SetCellValue("ابراهیمی", fmt.Sprintf("B%d", rr), rr-6)
			_ = f.SetCellValue("ابراهیمی", fmt.Sprintf("C%d", rr), x.Name)
			_ = f.SetCellValue("ابراهیمی", fmt.Sprintf("D%d", rr), x.Cod)
			rr++
		}
		rows2, _ = f.GetRows("ابراهیمی")
		for rr = 7; rr <= len(rows2); rr++ {
			code := keyEquipmentCell(f, "ابراهیمی", 4, rr)
			if code == "" {
				continue
			}
			x, ok := by[keyEquipmentCode(code)]
			if !ok {
				continue
			}
			_ = f.SetCellValue("ابراهیمی", fmt.Sprintf("C%d", rr), x.Name)
			_ = f.SetCellValue("ابراهیمی", fmt.Sprintf("D%d", rr), x.Cod)
			for col := 5; col <= 33; col++ {
				cell, _ := excelize.CoordinatesToCellName(col, rr)
				_ = f.SetCellValue("ابراهیمی", cell, nil)
			}
			keyEquipmentMark(f, "ابراهیمی", rr, []int{5, 6, 7}, []string{"1", "2", ">2"}, x.MachineCount)
			keyEquipmentMark(f, "ابراهیمی", rr, []int{8, 9}, []string{"بله", "خیر"}, x.Bottleneck)
			keyEquipmentMark(f, "ابراهیمی", rr, []int{10, 11}, []string{"بله", "خیر"}, x.ProductCount)
			keyEquipmentMark(f, "ابراهیمی", rr, []int{15, 16, 17}, []string{"خیر", "0.5", "1"}, x.ExternalParts)
			keyEquipmentMark(f, "ابراهیمی", rr, []int{18, 19, 20}, []string{">200", "100-200", "<100"}, x.DowntimeHours)
			keyEquipmentMark(f, "ابراهیمی", rr, []int{23, 24}, []string{"بله", "خیر"}, x.SpareParts)
			keyEquipmentMark(f, "ابراهیمی", rr, []int{25, 26, 27}, []string{">3", "2-3", "<2"}, x.RepeatedStops)
			formula := fmt.Sprintf("=(E%d*10+F%d*3)*3+H%d*5*2+J%d*10*3+L%d*5+M%d*3+(O%d*10+P%d*3)*2+(R%d*10+S%d*3)*3+U%d*5+V%d*5+(Y%d*10+Z%d*5)*3+(AB%d*10+AC%d*5)*3+AE%d*5+AF%d*3", rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr, rr)
			_ = f.SetCellFormula("ابراهیمی", fmt.Sprintf("AH%d", rr), formula)
			_ = f.SetCellFormula("ابراهیمی", fmt.Sprintf("AI%d", rr), fmt.Sprintf("=IF(AH%d>100,\"کلیدی\",IF(AH%d<80,\"عادی\",\"نیمه کلیدی\"))", rr, rr))
		}
	}
	// Rebuild sheet three from the original template rows so the footer follows
	// the key-equipment list, with the original cell styles and merged cells.
	sheet3 := "تجهیزات کلیدی بر اساس کارنامه"
	originalRows, _ := f.GetRows(sheet3)
	dataStyles := make([]int, 8)
	footerValues := make([][]string, 3)
	footerStyles := make([][]int, 3)
	footerHeights := make([]float64, 3)
	for col := 1; col <= 8; col++ {
		cell, _ := excelize.CoordinatesToCellName(col, 6)
		dataStyles[col-1], _ = f.GetCellStyle(sheet3, cell)
	}
	dataHeight, _ := f.GetRowHeight(sheet3, 6)
	for i := 0; i < 3; i++ {
		row := 64 + i
		footerValues[i] = make([]string, 8)
		footerStyles[i] = make([]int, 8)
		footerHeights[i], _ = f.GetRowHeight(sheet3, row)
		for col := 1; col <= 8; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			footerValues[i][col-1], _ = f.GetCellValue(sheet3, cell)
			footerStyles[i][col-1], _ = f.GetCellStyle(sheet3, cell)
		}
	}
	keys := []keyEquipmentRow{}
	for _, x := range machines {
		if strings.TrimSpace(x.Classification) == "کلیدی" {
			keys = append(keys, x)
		}
	}
	for row := len(originalRows); row >= 6; row-- {
		if err := f.RemoveRow(sheet3, row); err != nil {
			log.Printf("key equipment export remove row failed: row=%d err=%v", row, err)
		}
	}
	if err := f.InsertRows(sheet3, 6, len(keys)+4); err != nil {
		http.Error(w, "آماده‌سازی برگه تجهیزات کلیدی در Excel ناموفق بود", 500)
		return
	}
	for i, x := range keys {
		row := 6 + i
		_ = f.SetRowHeight(sheet3, row, dataHeight)
		for col := 1; col <= 8; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			_ = f.SetCellStyle(sheet3, cell, cell, dataStyles[col-1])
		}
		_ = f.MergeCell(sheet3, fmt.Sprintf("C%d", row), fmt.Sprintf("D%d", row))
		_ = f.SetCellValue(sheet3, fmt.Sprintf("B%d", row), i+1)
		_ = f.SetCellValue(sheet3, fmt.Sprintf("C%d", row), x.Name)
		_ = f.SetCellValue(sheet3, fmt.Sprintf("E%d", row), x.Cod)
		_ = f.SetCellValue(sheet3, fmt.Sprintf("F%d", row), x.SubstituteNames)
		_ = f.SetCellValue(sheet3, fmt.Sprintf("G%d", row), x.SubstituteCodes)
		_ = f.SetCellValue(sheet3, fmt.Sprintf("H%d", row), x.ContractorAlternative)
	}
	footerStart := 6 + len(keys) + 1
	for i := 0; i < 3; i++ {
		row := footerStart + i
		_ = f.SetRowHeight(sheet3, row, footerHeights[i])
		for col := 1; col <= 8; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			_ = f.SetCellStyle(sheet3, cell, cell, footerStyles[i][col-1])
			_ = f.SetCellValue(sheet3, cell, footerValues[i][col-1])
		}
		_ = f.MergeCell(sheet3, fmt.Sprintf("C%d", row), fmt.Sprintf("D%d", row))
	}
	_ = f.MergeCell(sheet3, fmt.Sprintf("F%d", footerStart+2), fmt.Sprintf("H%d", footerStart+2))

	var buf bytes.Buffer
	if e := f.Write(&buf); e != nil {
		log.Printf("key equipment Excel write failed: %v", e)
		http.Error(w, "ساخت فایل Excel ناموفق بود", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''%D9%85%D8%B9%DB%8C%D8%A7%D8%B1_%DA%A9%D9%84%DB%8C%D8%AF%DB%8C_%D9%88_%D8%AA%D8%AC%D9%87%DB%8C%D8%B2%D8%A7%D8%AA_%D8%AC%D8%A7%DB%8C%DA%AF%D8%B2%DB%8C%D9%86.xlsx")
	_, _ = w.Write(buf.Bytes())
}

var _ = time.Second
