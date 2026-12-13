package repair

import (
	"database/sql"
	"fmt"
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

// legacyMTTRHistoricalWindowAverage compares nested trailing Jalali month windows
// ending at baseYear/baseMonth in each prior year. A 12-month window may cross
// the Jalali year boundary; for example, base 1405/09 maps to 1404/10–1405/09,
// and its prior-year equivalent is 1403/10–1404/09. Monthly MTTR values with
// no failures are ignored, and available window averages receive equal weight.
func legacyMTTRHistoricalWindowAverage(monthly map[string]legacyMTBFMonthlyValue, baseYear, baseMonth int) (float64, int, int) {
	if baseYear <= 0 || baseMonth < 1 || baseMonth > 12 {
		return 0, 0, 0
	}
	years := map[int]bool{}
	for key, value := range monthly {
		if value.count <= 0 || len(key) < 7 {
			continue
		}
		year, yearErr := strconv.Atoi(key[:4])
		month, monthErr := strconv.Atoi(key[5:7])
		if yearErr == nil && monthErr == nil && year > 0 && month >= 1 && month <= 12 && year < baseYear {
			years[year] = true
		}
	}
	var windowSum float64
	validWindows, validMonths := 0, 0
	for _, windowMonths := range []int{3, 6, 12} {
		var yearWindowSum float64
		validYearWindows, monthsInWindow := 0, 0
		for endYear := range years {
			var monthSum float64
			months := 0
			for month := 1; month <= 12; month++ {
				distance := baseMonth - month
				recordYear := endYear
				if distance < 0 {
					distance += 12
					recordYear--
				}
				if distance >= windowMonths {
					continue
				}
				key := fmt.Sprintf("%04d/%02d", recordYear, month)
				value, ok := monthly[key]
				if !ok || value.count <= 0 {
					continue
				}
				monthSum += value.downtime / float64(value.count)
				months++
			}
			if months == 0 {
				continue
			}
			yearWindowSum += monthSum / float64(months)
			validYearWindows++
			monthsInWindow += months
		}
		if validYearWindows == 0 {
			continue
		}
		windowSum += yearWindowSum / float64(validYearWindows)
		validWindows++
		validMonths += monthsInWindow
	}
	if validWindows == 0 {
		return 0, 0, 0
	}
	return windowSum / float64(validWindows), validWindows, validMonths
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

// legacyMTTRPassportTargets supplies MTTR thresholds only when no historical
// MTTR baseline exists. Each threshold is independently unavailable when its
// passport inputs are missing, invalid, or have a zero failure-count divisor.
func legacyMTTRPassportTargets(targetFailures, acceptedFailures, targetDowntime, acceptedDowntime sql.NullFloat64) (any, any, bool) {
	target, acceptance := any("—"), any("—")
	hasTarget := false
	if targetFailures.Valid && targetDowntime.Valid &&
		targetFailures.Float64 > 0 && targetDowntime.Float64 >= 0 &&
		!math.IsNaN(targetFailures.Float64) && !math.IsInf(targetFailures.Float64, 0) &&
		!math.IsNaN(targetDowntime.Float64) && !math.IsInf(targetDowntime.Float64, 0) {
		target = roundN(targetDowntime.Float64/targetFailures.Float64, 2)
		hasTarget = true
	}
	if acceptedFailures.Valid && acceptedDowntime.Valid &&
		acceptedFailures.Float64 > 0 && acceptedDowntime.Float64 >= 0 &&
		!math.IsNaN(acceptedFailures.Float64) && !math.IsInf(acceptedFailures.Float64, 0) &&
		!math.IsNaN(acceptedDowntime.Float64) && !math.IsInf(acceptedDowntime.Float64, 0) {
		acceptance = roundN(acceptedDowntime.Float64/acceptedFailures.Float64, 2)
		hasTarget = true
	}
	return target, acceptance, hasTarget
}

// legacyMTTRStatusFromTargets compares a current MTTR against the selected
// historical or passport thresholds. Lower MTTR is better.
func legacyMTTRStatusFromTargets(count int64, mttr, target, acceptance any) string {
	if count <= 0 {
		return "بدون خرابی"
	}
	current, currentOK := mttr.(float64)
	targetValue, targetOK := target.(float64)
	acceptValue, acceptOK := acceptance.(float64)
	if !currentOK || !targetOK || !acceptOK || targetValue < 0 || acceptValue < targetValue {
		return "سابقه تاریخی کافی نیست"
	}
	switch {
	case current <= targetValue:
		return "در هدف"
	case current <= acceptValue:
		return "در محدوده پذیرش"
	default:
		return "بالاتر از پذیرش"
	}
}
