package models

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"pkg/taipei"
)

const (
	offsetLayout   = "2006-01-02 15:04:05-07:00"
	dateLayout     = "2006-01-02"
	dateOnlyLength = len(dateLayout)
)

// Time is an instant stored as text with its offset, always written in Taiwan time (2026-11-21 10:44:00+08:00).
// Text must carry an offset.
type Time struct {
	time.Time
}

// Scan implements sql.Scanner; NULL and blank text give the zero time.
func (stamp *Time) Scan(source any) error {
	text, isText, err := columnText(source, &stamp.Time)
	if err != nil || !isText {
		return err
	}
	if strings.TrimSpace(text) == "" {
		stamp.Time = time.Time{}
		return nil
	}
	parsed, err := parseOffsetTime(text)
	if err != nil {
		return err
	}
	stamp.Time = parsed
	return nil
}

// Value implements driver.Valuer.
func (stamp Time) Value() (driver.Value, error) {
	return stamp.Time.In(taipei.Location).Format(offsetLayout), nil
}

// When is a day in Taiwan with or without a time of day. A date-only value is stored as YYYY-MM-DD and a
// value with a time as Taiwan time with its offset.
type When struct {
	Time     time.Time
	HasClock bool
}

// Scan implements sql.Scanner; NULL leaves the zero value.
func (when *When) Scan(source any) error {
	var holder time.Time
	text, isText, err := columnText(source, &holder)
	if err != nil {
		return err
	}
	if !isText {
		if !holder.IsZero() {
			when.Time, when.HasClock = holder.In(taipei.Location), true
		}
		return nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		*when = When{}
		return nil
	}
	if len(text) == dateOnlyLength {
		parsed, err := time.ParseInLocation(dateLayout, text, taipei.Location)
		if err != nil {
			return fmt.Errorf("parse date %q: %w", text, err)
		}
		when.Time, when.HasClock = parsed, false
		return nil
	}
	parsed, err := parseOffsetTime(text)
	if err != nil {
		return err
	}
	when.Time, when.HasClock = parsed.In(taipei.Location), true
	return nil
}

// Value implements driver.Valuer.
func (when When) Value() (driver.Value, error) {
	local := when.Time.In(taipei.Location)
	if !when.HasClock {
		return local.Format(dateLayout), nil
	}
	return local.Format(offsetLayout), nil
}

// columnText returns the text of a column value. A native time value is stored into native and reported as not text;
// NULL is not text either.
func columnText(source any, native *time.Time) (string, bool, error) {
	switch value := source.(type) {
	case nil:
		return "", false, nil
	case string:
		return value, true, nil
	case []byte:
		return string(value), true, nil
	case time.Time:
		*native = value
		return "", false, nil
	default:
		return "", false, fmt.Errorf("cannot read a time from %T", source)
	}
}

// parseOffsetTime reads text that carries an offset.
func parseOffsetTime(text string) (time.Time, error) {
	text = strings.TrimSpace(text)
	for _, layout := range []string{offsetLayout, time.RFC3339, time.RFC3339Nano} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("parse time %q: an offset is required", text)
}
