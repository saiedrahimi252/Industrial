package repair

import (
	"math"
	"strconv"

	"github.com/saiedrahimi252/industrial/internal/jalali"
)

type legacyMTBFMonthlyValue struct {
	count    int
	downtime float64
}

type legacyMTBFBaseline struct {
	averageMTTR float64
	averageMTBF float64
	mttrMonths  int
	mtbfMonths  int
	years       int
}

// legacyMTBFHistoricalBaseline mirrors Repair: average the individual monthly
// MTTR/MTBF values, ignoring months with no failures.
func legacyMTBFHistoricalBaseline(monthly map[string]legacyMTBFMonthlyValue, dailyHours float64, hasDailyHours bool) legacyMTBFBaseline {
	var result legacyMTBFBaseline
	years := map[int]bool{}
	var sumMTTR, sumMTBF float64

	for key, value := range monthly {
		if value.count <= 0 || len(key) < 7 {
			continue
		}
		year, yearErr := strconv.Atoi(key[:4])
		month, monthErr := strconv.Atoi(key[5:7])
		if yearErr != nil || monthErr != nil || month < 1 || month > 12 {
			continue
		}
		years[year] = true
		sumMTTR += value.downtime / float64(value.count)
		result.mttrMonths++

		if hasDailyHours && dailyHours > 0 {
			available := float64(jalali.JalaliDaysInMonth(year, month)) * dailyHours
			sumMTBF += math.Max(0, (available-value.downtime)/float64(value.count))
			result.mtbfMonths++
		}
	}

	if result.mttrMonths > 0 {
		result.averageMTTR = sumMTTR / float64(result.mttrMonths)
	}
	if result.mtbfMonths > 0 {
		result.averageMTBF = sumMTBF / float64(result.mtbfMonths)
	}
	result.years = len(years)
	return result
}


// legacyMTBFMetricStatuses keeps devices with no failures neutral. A textual
// "بدون خرابی" metric must never be compared with numeric historical limits.
func legacyMTBFMetricStatuses(count int64, mttr, mtbf any, baseline legacyMTBFBaseline, hasDailyHours bool) (string, string) {
	if count <= 0 {
		return "بدون خرابی", "بدون خرابی"
	}

	mttrStatus, mtbfStatus := "سابقه تاریخی کافی نیست", "سابقه تاریخی کافی نیست"
	if baseline.mttrMonths > 0 {
		if current, ok := mttr.(float64); ok {
			switch {
			case current <= roundN(baseline.averageMTTR*0.75, 2):
				mttrStatus = "در هدف"
			case current <= roundN(baseline.averageMTTR*1.25, 2):
				mttrStatus = "در محدوده پذیرش"
			default:
				mttrStatus = "بالاتر از پذیرش"
			}
		}
	}
	if baseline.mtbfMonths > 0 {
		if current, ok := mtbf.(float64); ok {
			switch {
			case current >= roundN(baseline.averageMTBF*1.25, 2):
				mtbfStatus = "در هدف"
			case current >= roundN(baseline.averageMTBF*0.75, 2):
				mtbfStatus = "در محدوده پذیرش"
			default:
				mtbfStatus = "پایین‌تر از پذیرش"
			}
		}
	} else if !hasDailyHours {
		mtbfStatus = "ساعت کارکرد تعریف نشده"
	}
	return mttrStatus, mtbfStatus
}
