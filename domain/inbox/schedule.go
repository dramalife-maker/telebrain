package inbox

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Errors of the digest schedule.
var (
	// ErrBadTimezone is a scheduler time zone that is not an IANA name.
	ErrBadTimezone = errors.New("unknown time zone")
	// ErrNoValidTimes is a digest time list without one valid HH:MM entry.
	ErrNoValidTimes = errors.New("no valid digest time")
	// ErrNotAfterLast is a clock that is not after the end of the last digest.
	ErrNotAfterLast = errors.New("now is not after the last digest")
)

// DigestWindow is the span of messages one digest run covers: (Start, End].
type DigestWindow struct {
	Start time.Time
	End   time.Time
	// PeriodID is {YYYYMMDD}-{HHmm}-{HHmm}: the end day and both clock times in the scheduler time zone.
	PeriodID string
}

var clockPattern = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)

// minutesOfDay is a clock time as minutes after midnight.
type minutesOfDay int

func parseClock(text string) (minutesOfDay, bool) {
	match := clockPattern.FindStringSubmatch(text)
	if match == nil {
		return 0, false
	}
	hour, _ := strconv.Atoi(match[1])
	minute, _ := strconv.Atoi(match[2])
	if hour > 23 || minute > 59 {
		return 0, false
	}
	return minutesOfDay(hour*60 + minute), true
}

// parseTimes reads the valid HH:MM entries, sorted and without repeats.
func parseTimes(texts []string) ([]minutesOfDay, error) {
	var times []minutesOfDay
	for _, text := range texts {
		if parsed, ok := parseClock(strings.TrimSpace(text)); ok {
			times = append(times, parsed)
		}
	}
	slices.Sort(times)
	times = slices.Compact(times)
	if len(times) == 0 {
		return nil, ErrNoValidTimes
	}
	return times, nil
}

func loadLocation(timezone string) (*time.Location, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrBadTimezone, timezone)
	}
	return location, nil
}

// at is the instant of clock on the day of reference in location.
func at(reference time.Time, clock minutesOfDay, location *time.Location) time.Time {
	year, month, day := reference.In(location).Date()
	return time.Date(year, month, day, int(clock)/60, int(clock)%60, 0, 0, location)
}

// DueWindow returns the window of a digest that is due at now, or nil when none is. With no previous digest only a
// slot of today that has passed counts; with one, the earliest slot after it up to now is due, so a missed slot is
// caught up.
func DueWindow(now time.Time, timezone string, digestTimes []string, last *time.Time) (*DigestWindow, error) {
	location, err := loadLocation(timezone)
	if err != nil {
		return nil, err
	}
	times, err := parseTimes(digestTimes)
	if err != nil {
		return nil, err
	}
	var end *time.Time
	if last == nil {
		for _, clock := range times {
			if slot := at(now, clock, location); !slot.After(now) {
				end = &slot
				break
			}
		}
	} else if slots := slotsAfter(*last, now, location, times); len(slots) > 0 {
		end = &slots[0]
	}
	if end == nil {
		return nil, nil
	}
	start := windowStart(*end, location, times, last)
	return &DigestWindow{Start: start, End: *end, PeriodID: periodID(start, *end, location)}, nil
}

// ForceWindow returns the window of a digest run now, whether or not a slot is due: it ends at now and starts at the end
// of the last digest, or at the slot before now when there is none.
func ForceWindow(now time.Time, timezone string, digestTimes []string, last *time.Time) (DigestWindow, error) {
	location, err := loadLocation(timezone)
	if err != nil {
		return DigestWindow{}, err
	}
	times, err := parseTimes(digestTimes)
	if err != nil {
		return DigestWindow{}, err
	}
	if last != nil && !now.After(*last) {
		return DigestWindow{}, ErrNotAfterLast
	}
	start := windowStart(now, location, times, last)
	return DigestWindow{Start: start, End: now, PeriodID: periodID(start, now, location)}, nil
}

// NextDigestTime is the first slot after now, or nil when no valid time is set or the zone is unknown.
func NextDigestTime(now time.Time, timezone string, digestTimes []string) *time.Time {
	location, err := loadLocation(timezone)
	if err != nil {
		return nil
	}
	times, err := parseTimes(digestTimes)
	if err != nil {
		return nil
	}
	for day := 0; day <= 1; day++ {
		reference := now.AddDate(0, 0, day)
		for _, clock := range times {
			if slot := at(reference, clock, location); slot.After(now) {
				return &slot
			}
		}
	}
	return nil
}

// slotsAfter lists the slots in (after, until], earliest first.
func slotsAfter(after, until time.Time, location *time.Location, times []minutesOfDay) []time.Time {
	var slots []time.Time
	day := at(after, 0, location)
	lastDay := at(until, 0, location)
	for !day.After(lastDay) {
		for _, clock := range times {
			if slot := at(day, clock, location); slot.After(after) && !slot.After(until) {
				slots = append(slots, slot)
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	slices.SortFunc(slots, func(left, right time.Time) int { return left.Compare(right) })
	return slots
}

// windowStart is the end of the last digest when it is before end, else the slot before end.
func windowStart(end time.Time, location *time.Location, times []minutesOfDay, last *time.Time) time.Time {
	if last != nil && last.Before(end) {
		return *last
	}
	local := end.In(location)
	clockNow := minutesOfDay(local.Hour()*60 + local.Minute())
	pastTheMinute := local.Second() != 0 || local.Nanosecond() != 0
	for index := len(times) - 1; index >= 0; index-- {
		if times[index] < clockNow || (pastTheMinute && times[index] == clockNow) {
			return at(end, times[index], location)
		}
	}
	return at(end.AddDate(0, 0, -1), times[len(times)-1], location)
}

func periodID(start, end time.Time, location *time.Location) string {
	localStart, localEnd := start.In(location), end.In(location)
	return fmt.Sprintf("%04d%02d%02d-%02d%02d-%02d%02d",
		localEnd.Year(), int(localEnd.Month()), localEnd.Day(), localStart.Hour(), localStart.Minute(), localEnd.Hour(), localEnd.Minute())
}
