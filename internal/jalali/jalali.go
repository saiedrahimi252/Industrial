package jalali

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var gDaysInMonth = [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
var jDaysInMonth = [...]int{31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 30, 29}

func GregorianToJalali(gy, gm, gd int) (int, int, int) {
	gy2, gm2, gd2 := gy-1600, gm-1, gd-1
	gDayNo := 365*gy2 + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400
	for i := 0; i < gm2; i++ {
		gDayNo += gDaysInMonth[i]
	}
	if gm2 > 1 && (gy%4 == 0 && gy%100 != 0 || gy%400 == 0) {
		gDayNo++
	}
	gDayNo += gd2
	jDayNo := gDayNo - 79
	jNp := jDayNo / 12053
	jDayNo %= 12053
	jy := 979 + 33*jNp + 4*(jDayNo/1461)
	jDayNo %= 1461
	if jDayNo >= 366 {
		jy += (jDayNo - 1) / 365
		jDayNo = (jDayNo - 1) % 365
	}
	for i := 0; i < 11; i++ {
		if jDayNo < jDaysInMonth[i] {
			return jy, i + 1, jDayNo + 1
		}
		jDayNo -= jDaysInMonth[i]
	}
	return jy, 12, jDayNo + 1
}

func JalaliToGregorian(jy, jm, jd int) (int, int, int) {
	jy2, jm2, jd2 := jy-979, jm-1, jd-1
	jDayNo := 365*jy2 + (jy2/33)*8 + ((jy2%33)+3)/4
	for i := 0; i < jm2; i++ {
		jDayNo += jDaysInMonth[i]
	}
	jDayNo += jd2
	gDayNo := jDayNo + 79
	gy := 1600 + 400*(gDayNo/146097)
	gDayNo %= 146097
	if gDayNo >= 36525 {
		gDayNo--
		gy += 100 * (gDayNo / 36524)
		gDayNo %= 36524
		if gDayNo >= 365 {
			gDayNo++
		}
	}
	gy += 4 * (gDayNo / 1461)
	gDayNo %= 1461
	if gDayNo >= 366 {
		gDayNo--
		gy += gDayNo / 365
		gDayNo %= 365
	}
	gm := 0
	days := gDaysInMonth
	if gy%4 == 0 && gy%100 != 0 || gy%400 == 0 {
		days[1] = 29
	}
	for i := 0; i < 12; i++ {
		if gDayNo < days[i] {
			gm = i + 1
			return gy, gm, gDayNo + 1
		}
		gDayNo -= days[i]
	}
	return gy, 12, gDayNo + 1
}

func TodayString() string {
	now := time.Now()
	y, m, d := GregorianToJalali(now.Year(), int(now.Month()), now.Day())
	return fmt.Sprintf("%04d/%02d/%02d", y, m, d)
}

func NowTimeString() string { return time.Now().Format("15:04") }

func ParseJalaliDate(s string) (*time.Time, bool) {
	// Accept 14050719, 1405/07/19, 1405-07-19 and Persian/Arabic digits.
	replacer := strings.NewReplacer(
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
		"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
		"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
		"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	)
	s = strings.TrimSpace(replacer.Replace(s))
	s = strings.NewReplacer("/", "", "-", "", ".", "", " ", "").Replace(s)
	if len(s) != 8 {
		return nil, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return nil, false
		}
	}
	jy, errY := strconv.Atoi(s[:4])
	jm, errM := strconv.Atoi(s[4:6])
	jd, errD := strconv.Atoi(s[6:8])
	if errY != nil || errM != nil || errD != nil || jy < 1 || jm < 1 || jm > 12 || jd < 1 || jd > 31 {
		return nil, false
	}
	if jd > JalaliDaysInMonth(jy, jm) {
		return nil, false
	}
	gy, gm, gd := JalaliToGregorian(jy, jm, jd)
	t := time.Date(gy, time.Month(gm), gd, 0, 0, 0, 0, time.Local)
	// Reject invalid dates rather than silently normalizing them.
	ry, rm, rd := GregorianToJalali(t.Year(), int(t.Month()), t.Day())
	if ry != jy || rm != jm || rd != jd {
		return nil, false
	}
	return &t, true
}

func AddDaysToJalaliString(s string, days int) string {
	base, ok := ParseJalaliDate(s)
	if !ok {
		return ""
	}
	t := base.AddDate(0, 0, days)
	y, m, d := GregorianToJalali(t.Year(), int(t.Month()), t.Day())
	return fmt.Sprintf("%04d/%02d/%02d", y, m, d)
}

func JalaliDaysInMonth(jy, jm int) int {
	ny, nm := jy, jm+1
	if jm == 12 {
		ny, nm = jy+1, 1
	}
	g1a, g1b, g1c := JalaliToGregorian(jy, jm, 1)
	g2a, g2b, g2c := JalaliToGregorian(ny, nm, 1)
	t1 := time.Date(g1a, time.Month(g1b), g1c, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(g2a, time.Month(g2b), g2c, 0, 0, 0, 0, time.UTC)
	return int(t2.Sub(t1).Hours() / 24)
}

func CurrentJalaliYear() int {
	y, _, _ := GregorianToJalali(time.Now().Year(), int(time.Now().Month()), time.Now().Day())
	return y
}

var MonthNamesFA = []string{"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور", "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}

func Format(y, m, d int) string { return fmt.Sprintf("%04d/%02d/%02d", y, m, d) }
