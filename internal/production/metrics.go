package production

import (
	"fmt"
	"math"
	"sort"
	"time"
)

type Interval struct {
	Start time.Time
	End   time.Time
}

func MergeIntervals(intervals []Interval) []Interval {
	filtered := make([]Interval, 0, len(intervals))
	for _, interval := range intervals {
		if !interval.Start.Before(interval.End) {
			continue
		}
		filtered = append(filtered, interval)
	}
	if len(filtered) == 0 {
		return nil
	}

	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].Start.Before(filtered[j].Start)
	})

	out := []Interval{filtered[0]}
	for _, current := range filtered[1:] {
		last := &out[len(out)-1]
		if !current.Start.After(last.End) {
			if current.End.After(last.End) {
				last.End = current.End
			}
			continue
		}
		out = append(out, current)
	}
	return out
}

func MergedIntervalMinutes(intervals []Interval) float64 {
	total := 0.0
	for _, interval := range MergeIntervals(intervals) {
		total += interval.End.Sub(interval.Start).Minutes()
	}
	return total
}

func SubtractIntervals(base, blockers []Interval) []Interval {
	base = MergeIntervals(base)
	blockers = MergeIntervals(blockers)
	var out []Interval

	for _, b := range base {
		current := b.Start
		for _, blocker := range blockers {
			if !blocker.End.After(current) || !blocker.Start.Before(b.End) {
				continue
			}
			if blocker.Start.After(current) {
				end := blocker.Start
				if end.After(b.End) {
					end = b.End
				}
				if current.Before(end) {
					out = append(out, Interval{Start: current, End: end})
				}
			}
			if blocker.End.After(current) {
				current = blocker.End
			}
			if !current.Before(b.End) {
				break
			}
		}
		if current.Before(b.End) {
			out = append(out, Interval{Start: current, End: b.End})
		}
	}
	return out
}

func Quality(production, waste, rework float64) (float64, error) {
	if !finite(production) || !finite(waste) || !finite(rework) || production <= 0 || waste < 0 || rework < 0 {
		return 0, fmt.Errorf("invalid quality inputs")
	}
	good := math.Max(production-waste-rework, 0)
	return math.Min(math.Max(good/production*100, 0), 100), nil
}

func Performance(production, cycleTimeSeconds, availableMinutes float64) (float64, error) {
	if !finite(production) || !finite(cycleTimeSeconds) || !finite(availableMinutes) ||
		production < 0 || cycleTimeSeconds <= 0 || availableMinutes <= 0 {
		return 0, fmt.Errorf("invalid performance inputs")
	}
	value := production * cycleTimeSeconds / (availableMinutes * 60) * 100
	return math.Min(math.Max(value, 0), 100), nil
}

func OEE(availability, performance, quality float64) (float64, error) {
	if !finite(availability) || !finite(performance) || !finite(quality) ||
		availability < 0 || performance < 0 || quality < 0 {
		return 0, fmt.Errorf("invalid OEE inputs")
	}
	value := availability * performance * quality / 10000
	return math.Min(math.Max(value, 0), 100), nil
}

func ShiftWindow(workDate time.Time, start, end time.Duration, crossesMidnight bool) (time.Time, time.Time) {
	base := time.Date(workDate.Year(), workDate.Month(), workDate.Day(), 0, 0, 0, 0, workDate.Location())
	from := base.Add(start)
	to := base.Add(end)
	if crossesMidnight || !to.After(from) {
		to = to.Add(24 * time.Hour)
	}
	return from, to
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
