package todo

import (
	"strings"
	"time"

	"pkg/taipei"
)

const (
	dateLayout     = "2006-01-02"
	dateTimeLayout = "2006-01-02 15:04"
	clockLayout    = "15:04"
)

// When is a day in Taiwan, with a time of day or without one.
type When struct {
	moment   time.Time
	hasClock bool
}

// NewWhen builds a When from an instant; a When without a clock keeps only the Taiwan date of the instant.
func NewWhen(instant time.Time, hasClock bool) When {
	local := taipei.In(instant)
	if !hasClock {
		local = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, taipei.Location)
	}
	return When{moment: local.Truncate(time.Minute), hasClock: hasClock}
}

// ParseWhen reads YYYY-MM-DD or YYYY-MM-DD HH:MM of a real date in Taiwan time; anything else is ErrBadDate.
func ParseWhen(text string) (When, error) {
	trimmed := strings.TrimSpace(text)
	if parsed, err := time.ParseInLocation(dateLayout, trimmed, taipei.Location); err == nil {
		return When{moment: parsed}, nil
	}
	if parsed, err := time.ParseInLocation(dateTimeLayout, trimmed, taipei.Location); err == nil {
		return When{moment: parsed, hasClock: true}, nil
	}
	return When{}, ErrBadDate
}

// NormalizeWhen reads an optional start or due text; nil and blank mean unscheduled.
func NormalizeWhen(value *string) (*When, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	parsed, err := ParseWhen(*value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// Time is the moment in Taiwan time; a When without a clock is midnight.
func (when When) Time() time.Time { return when.moment }

// HasClock reports whether the When has a time of day.
func (when When) HasClock() bool { return when.hasClock }

// Date is the date as YYYY-MM-DD.
func (when When) Date() string { return when.moment.Format(dateLayout) }

// Clock is the time of day as HH:MM, or nil without one.
func (when When) Clock() *string {
	if !when.hasClock {
		return nil
	}
	clock := when.moment.Format(clockLayout)
	return &clock
}

// String is YYYY-MM-DD, or YYYY-MM-DD HH:MM with a time of day.
func (when When) String() string {
	if when.hasClock {
		return when.moment.Format(dateTimeLayout)
	}
	return when.Date()
}

// After reports whether when is later than other; without a time of day on either side only the dates count.
func (when When) After(other When) bool {
	if when.Date() != other.Date() {
		return when.Date() > other.Date()
	}
	if !when.hasClock || !other.hasClock {
		return false
	}
	return when.moment.After(other.moment)
}

// EqualWhen reports whether two optional values are both unscheduled or the same day and time.
func EqualWhen(left, right *When) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.String() == right.String()
}

// StartWhenBecomingDoing returns the start to store: the Taiwan minute of now when the todo becomes doing
// from another status and its start is empty or later than now (a start without a time is midnight of its date),
// otherwise start unchanged.
func StartWhenBecomingDoing(previousStatus, nextStatus string, start *When, now time.Time) *When {
	if nextStatus != StatusDoing || previousStatus == StatusDoing {
		return start
	}
	if start == nil || start.Time().After(now) {
		started := NewWhen(now, true)
		return &started
	}
	return start
}
