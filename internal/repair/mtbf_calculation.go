package repair

import (
	"database/sql"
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
// in prior years. Each window ends at baseMonth; monthly MTTR values with no
// failures are ignored. The available 3-, 6-, and 12-month window averages
// are then averaged equally.
func legacyMTTRHistoricalWindowAverage(monthly map[string]legacyMTBFMonthlyValue, baseMonth int) (float64, int, int) {
	if baseMonth < 1 || baseMonth > 12 {
		return 0, 0, 0
	}
	var windowSum float64
	validWindows, validMonths := 0, 0
	for _, windowMonths := range []int{3, 6, 12} {
		var sum float64
		months := 0
		for key, value := range monthly {
			if value.count <= 0 || len(key) < 7 {
				continue
			}
			year, yearErr := strconv.Atoi(key[:4])
			month, monthErr := strconv.Atoi(key[5:7])
			if yearErr != nil || monthErr != nil || year <= 0 || month < 1 || month > 12 {
				continue
			}
			distance := (baseMonth - month + 12) % 12
			if distance >= windowMonths {
				continue
			}
			sum += value.downtime / float64(value.count)
			months++
		}
		if months == 0 {
			continue
		}
		windowSum += sum / float64(months)
		validWindows++
		validMonths += months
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
