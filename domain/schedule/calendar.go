package schedule

import (
	"fmt"
	"time"
)

// DateLayout is a calendar day as text.
const DateLayout = "2006-01-02"

// Occurrence is a run of a schedule on a day of the calendar: the local date and the local time of day.
type Occurrence struct {
	Date string
	Time string
}

// ExpandOccurrences lists, one per day at most, the runs of a schedule on the days from through to (YYYY-MM-DD, in
// timezone). Only runs after now count, so a day that has begun shows its remaining run. A rule that cannot be read is
// a BadSchedule; a range that ends before it begins is empty.
func ExpandOccurrences(isRecurring bool, spec, timezone, from, to string, now time.Time) ([]Occurrence, error) {
	location, err := zone(timezone)
	if err != nil {
		return nil, err
	}
	firstDay, err := time.ParseInLocation(DateLayout, from, location)
	if err != nil {
		return nil, BadSchedule(fmt.Sprintf("日期 %q 不是 YYYY-MM-DD", from))
	}
	if to < from {
		return nil, nil
	}
	after := firstDay
	if now.After(after) {
		after = now
	} else {
		after = after.Add(-time.Second)
	}
	var occurrences []Occurrence
	for {
		next, isFuture, err := NextAfter(isRecurring, spec, timezone, after)
		if err != nil {
			return nil, err
		}
		if !isFuture {
			break
		}
		local := next.In(location)
		date := local.Format(DateLayout)
		if date > to {
			break
		}
		if date >= from {
			occurrences = append(occurrences, Occurrence{Date: date, Time: local.Format("15:04")})
		}
		if !isRecurring {
			break
		}
		year, month, day := local.Date()
		after = time.Date(year, month, day+1, 0, 0, 0, 0, location).Add(-time.Second)
	}
	return occurrences, nil
}
