// Package schedule holds the schedules the scheduler fires: their rules, validation, lifecycle and storage port.
package schedule

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cron is a parsed five-field cron expression: minute, hour, day of month, month and day of week.
type Cron struct {
	minutes, hours, days, months, weekdays []bool
	isAnyDay, isAnyWeekday                 bool
}

type fieldSpec struct {
	name     string
	low      int
	high     int
	names    map[string]int
	allowAny bool
}

var (
	monthNames   = map[string]int{"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6, "JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12}
	weekdayNames = map[string]int{"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6}

	cronFields = [5]fieldSpec{
		{name: "minute", low: 0, high: 59},
		{name: "hour", low: 0, high: 23},
		{name: "day of month", low: 1, high: 31, allowAny: true},
		{name: "month", low: 1, high: 12, names: monthNames},
		{name: "day of week", low: 0, high: 7, names: weekdayNames, allowAny: true},
	}

	cronNicknames = map[string]string{
		"@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *", "@monthly": "0 0 1 * *",
		"@weekly": "0 0 * * 0", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@hourly": "0 * * * *",
	}
)

// maxCronSearch bounds how far Next looks ahead; the rarest valid rule (February 29th) comes within eight years.
const maxCronSearch = 9 * 366 * 24 * time.Hour

// ParseCron reads a five-field cron expression or one of the @yearly, @monthly, @weekly, @daily and @hourly
// nicknames. A field is *, ?, a number or name, a range a-b, a list of those, and a step after * or a range or a
// start value (*/5, 1-10/2, 10/20); day of week 7 is Sunday.
func ParseCron(spec string) (*Cron, error) {
	trimmed := strings.TrimSpace(spec)
	if nickname, isNickname := cronNicknames[strings.ToLower(trimmed)]; isNickname {
		trimmed = nickname
	}
	fields := strings.Fields(trimmed)
	if len(fields) != len(cronFields) {
		return nil, fmt.Errorf("expected 5 fields, got %d", len(fields))
	}
	var sets [5][]bool
	var isAny [5]bool
	for index, field := range fields {
		set, any, err := parseCronField(field, cronFields[index])
		if err != nil {
			return nil, err
		}
		sets[index], isAny[index] = set, any
	}
	cron := &Cron{minutes: sets[0], hours: sets[1], days: sets[2], months: sets[3], weekdays: sets[4], isAnyDay: isAny[2], isAnyWeekday: isAny[4]}
	cron.weekdays[0] = cron.weekdays[0] || cron.weekdays[7]
	return cron, nil
}

// parseCronField returns the allowed values of a field, indexed by value, and whether the field is unrestricted.
func parseCronField(field string, spec fieldSpec) ([]bool, bool, error) {
	set := make([]bool, spec.high+1)
	isAny := false
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return nil, false, fmt.Errorf("%s: empty list item", spec.name)
		}
		rangePart, step := part, 1
		if before, after, hasStep := strings.Cut(part, "/"); hasStep {
			parsed, err := strconv.Atoi(after)
			if err != nil || parsed < 1 {
				return nil, false, fmt.Errorf("%s: bad step %q", spec.name, after)
			}
			rangePart, step = before, parsed
		}
		start, end, isWildcard, err := parseCronRange(rangePart, spec, step != 1 || strings.Contains(part, "/"))
		if err != nil {
			return nil, false, err
		}
		if isWildcard && step == 1 && !strings.Contains(part, "/") {
			isAny = isAny || len(strings.Split(field, ",")) == 1
		}
		for value := start; value <= end; value += step {
			set[value] = true
		}
	}
	return set, isAny, nil
}

// parseCronRange reads the part before a step: *, ?, a value or a range. A lone value with a step runs to the top.
func parseCronRange(text string, spec fieldSpec, hasStep bool) (start, end int, isWildcard bool, err error) {
	if text == "*" || (text == "?" && spec.allowAny) {
		return spec.low, spec.high, true, nil
	}
	if first, last, isRange := strings.Cut(text, "-"); isRange {
		start, err = cronValue(first, spec)
		if err != nil {
			return 0, 0, false, err
		}
		end, err = cronValue(last, spec)
		if err != nil {
			return 0, 0, false, err
		}
		if start > end {
			return 0, 0, false, fmt.Errorf("%s: range %q runs backwards", spec.name, text)
		}
		return start, end, false, nil
	}
	start, err = cronValue(text, spec)
	if err != nil {
		return 0, 0, false, err
	}
	if hasStep {
		return start, spec.high, false, nil
	}
	return start, start, false, nil
}

func cronValue(text string, spec fieldSpec) (int, error) {
	if value, isNamed := spec.names[strings.ToUpper(text)]; isNamed {
		return value, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a value", spec.name, text)
	}
	if value < spec.low || value > spec.high {
		return 0, fmt.Errorf("%s: %d is outside %d-%d", spec.name, value, spec.low, spec.high)
	}
	return value, nil
}

// matchesDay applies the day of month and day of week fields: both must hold when one of them is unrestricted,
// either may hold when both are restricted.
func (cron *Cron) matchesDay(day time.Time) bool {
	dayOfMonth := cron.days[day.Day()]
	dayOfWeek := cron.weekdays[int(day.Weekday())]
	switch {
	case cron.isAnyDay && cron.isAnyWeekday:
		return true
	case cron.isAnyDay:
		return dayOfWeek
	case cron.isAnyWeekday:
		return dayOfMonth
	default:
		return dayOfMonth || dayOfWeek
	}
}

// Next returns the first matching minute strictly after after, in the location of after.
func (cron *Cron) Next(after time.Time) (time.Time, error) {
	candidate := after.Truncate(time.Minute).Add(time.Minute)
	limit := after.Add(maxCronSearch)
	for candidate.Before(limit) {
		switch {
		case !cron.months[int(candidate.Month())]:
			candidate = time.Date(candidate.Year(), candidate.Month()+1, 1, 0, 0, 0, 0, candidate.Location())
		case !cron.matchesDay(candidate):
			candidate = time.Date(candidate.Year(), candidate.Month(), candidate.Day()+1, 0, 0, 0, 0, candidate.Location())
		case !cron.hours[candidate.Hour()]:
			candidate = time.Date(candidate.Year(), candidate.Month(), candidate.Day(), candidate.Hour()+1, 0, 0, 0, candidate.Location())
		case !cron.minutes[candidate.Minute()]:
			candidate = candidate.Add(time.Minute)
		default:
			return candidate, nil
		}
	}
	return time.Time{}, errors.New("no matching time within nine years")
}
