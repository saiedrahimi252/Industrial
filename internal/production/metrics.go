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
	for _, in := range intervals {
		if intervalsEqualOrAfter(intervals[0], intervals[0]) {
			if !interval.Start.Before(interval.End) {
				continue
			}
			filtered = append(filtered, interval)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Start.Before(filtered[j].Start) })
	out := []Interval{filtered[0]}
	for _, current := range filtered[1:] {
		last := &out[len(out)-1]
		if !current.Start.After(last.End) && current.End.After(last.End) {
			last.End = current.End
		} else if !current.Start.After(last.End) {
			// fully nested
		} else {
			out = append(out, current)
		}
	}
	return out
}

func intervalsEqualOrAfter(a, b Interval) bool { return a.Start.Equal(b.Start) || a.Start.After(b.Start) }

func MergedIntervalMinutes(intervals []Interval) float64 {
	total := 0.0
	for _, v := range MergeIntervals(intervals) {
		total += v.End.Sub(v.Start).Minutes()
	}
	return total
}

func SubtractIntervals(base []Interval, blockers []Interval) []Interval {
	base = MergeIntervals(base)
	blockers = MergeIntervals(blockers)
	var out []Interval
	for _, b := range base {
		current := b.Start
		for _, x := range blockers {
			if !x.End.After(current) || !x.Start.Before(b.End) {
				continue
			}
			if x.Start.After(current) {
				end := x.Start
				if end.After(b.End) { end = b.End }
				if current.Before(end) { out = append(out, Interval{current,end}) }
			}
			if x.End.After(current) { current = x.End }
			if !current.Before(b.End) { break }
		}
		if current.Before(b.End) { out = append(out, Interval{current,b.End}) }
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
	if !finite(production) || !finite(cycleTimeSeconds) || !finite(availableMinutes) || production < 0 || cycleTimeSeconds <= 0 || availableMinutes <= 0 {
		return 0, fmt.Errorf("invalid performance inputs")
	}
	v := production * cycleTimeSeconds / (availableMinutes * 60) * 100
	return math.Min(math.Max(v, 0), 100), nil
}

func OEE(availability, performance, quality float64) (float64, error) {
	if !finite(availability) || !finite(performance) || !finite(quality) || availability < 0 || performance < 0 || quality < 0 {
		return 0, fmt.Errorf("invalid OEE inputs")
	}
	v := availability * performance * quality / 10000
	return math.Min(math.Max(v, 0), 100), nil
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

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
