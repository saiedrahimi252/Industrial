package jalali

import (
	"fmt"
	"time"
)

func IsLeapYear(jy int) bool {
	return ((jy+38)*682)%2816 < 682
}

func DaysInMonth(jy, jm int) int {
	if jm >= 1 && jm <= 6 {
		return 31
	}
	if jm >= 7 && jm <= 11 {
		return 30
	}
	if jm == 12 {
		if IsLeapYear(jy) {
			return 30
		}
		return 29
	}
	return 0
}

func GregorianToJalali(gy, gm, gd int) (int, int, int) {
	gDayNo := 365*gy + (gy+3)/4 - (gy+99)/100 + (gy+399)/400
	for i := 1; i < gm; i++ {
		gDayNo += []int{31,28,31,30,31,30,31,31,30,31,30,31}[i-1]
	}
	if gm > 2 && (gy%4 == 0 && (gy%100 != 0 || gy%400 == 0)) {
		gDayNo++
	}
	gDayNo += gd
	jDayNo := gDayNo - 79
	jNp := jDayNo / 12053
	jDayNo %= 12053
	jy := 979 + 33*jNp + 4*(jDayNo/1461)
	jDayNo %= 1461
	if jDayNo >= 366 {
		jy += (jDayNo - 1) / 365
		jDayNo = (jDayNo - 1) % 365
	}
	jm := 1
	for jm <= 11 && jDayNo >= monthDays(jm) {
		jDayNo -= monthDays(jm)
		jm++
	}
	return jy, jm, jDayNo + 1
}

func monthDays(jm int) int {
	if jm <= 6 {
		return 31
	}
	return 30
}

func JalaliToGregorian(jy, jm, jd int) (int, int, int) {
	jy -= 979
	jDayNo := 365*jy + jy/33*8 + (jy%33+3)/4
	for i := 1; i < jm; i++ {
		jDayNo += monthDays(i)
	}
	jDayNo += jd - 1
	gDayNo := jDayNo + 79
	gy := 1600 + 400*(gDayNo/146097)
	gDayNo %= 146097
	leap := true
	if gDayNo >= 36525 {
		gDayNo--
		gy += 100 * (gDayNo / 36524)
		gDayNo %= 36524
		if gDayNo >= 365 {
			gDayNo++
		} else {
			leap = false
		}
	}
	gy += 4 * (gDayNo / 1461)
	gDayNo %= 1461
	if gDayNo >= 366 {
		leap = false
		gDayNo--
		gy += gDayNo / 365
		gDayNo %= 365
	}
	gm := 1
	for {
		days := []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[gm-1]
		if gm == 2 && leap {
			days++
		}
		if gDayNo < days {
			break
		}
		gDayNo -= days
		gm++
	}
	return gy, gm, gDayNo + 1
}

func Today() (int, int, int) {
	now := time.Now()
	return GregorianToJalali(now.Year(), int(now.Month()), now.Day())
}

func TodayString() string {
	y, m, d := Today()
	return format(y, m, d)
}

func format(y, m, d int) string {
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}
