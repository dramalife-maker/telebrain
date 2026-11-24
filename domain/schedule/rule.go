package schedule

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// BadSchedule is a rule that cannot be read.
type BadSchedule string

// Error implements error.
func (bad BadSchedule) Error() string { return string(bad) }

// UTCText is how a time is shown outside the database: UTC as "YYYY-MM-DD HH:MM:SS".
func UTCText(when time.Time) string { return when.UTC().Format("2006-01-02 15:04:05") }

func zone(name string) (*time.Location, error) {
	location, err := time.LoadLocation(name)
	if err != nil || name == "" {
		return nil, BadSchedule(fmt.Sprintf("認不得的時區 %q", name))
	}
	return location, nil
}

// onceLayouts are the local time formats of a one-time schedule, read in the schedule's time zone.
var onceLayouts = []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04"}

func parseOnce(spec string, location *time.Location) (time.Time, error) {
	trimmed := strings.TrimSpace(spec)
	if parsed, err := time.Parse(time.RFC3339, strings.Replace(trimmed, " ", "T", 1)); err == nil {
		return parsed.In(location), nil
	}
	for _, layout := range onceLayouts {
		if parsed, err := time.ParseInLocation(layout, trimmed, location); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, BadSchedule(fmt.Sprintf("once 的時間要像 '2026-08-03 09:00'，收到 %q", spec))
}

// NextAfter computes the first run strictly after the reference time. A recurring rule is a cron expression and a
// one-time rule a local time of timezone (or one that carries its own offset); a one-time rule that is not after
// the reference has expired and gives ok=false. A rule that cannot be read is a BadSchedule.
func NextAfter(isRecurring bool, spec, timezone string, after time.Time) (next time.Time, ok bool, err error) {
	location, err := zone(timezone)
	if err != nil {
		return time.Time{}, false, err
	}
	base := after.In(location)
	if !isRecurring {
		when, err := parseOnce(spec, location)
		if err != nil {
			return time.Time{}, false, err
		}
		if !when.After(base) {
			return time.Time{}, false, nil
		}
		return when, true, nil
	}
	cron, err := ParseCron(spec)
	if err != nil {
		return time.Time{}, false, BadSchedule(fmt.Sprintf("cron 規格看不懂：%q（%s）", spec, err))
	}
	next, err = cron.Next(base)
	if err != nil {
		return time.Time{}, false, BadSchedule(fmt.Sprintf("cron 規格看不懂：%q（%s）", spec, err))
	}
	return next, true, nil
}

// RuleError is a rejected schedule input; its text is shown to the user as it is, 「錯誤：」 prefix included.
type RuleError struct{ Message string }

// Error implements error.
func (err *RuleError) Error() string { return err.Message }

func rejected(format string, arguments ...any) error {
	return &RuleError{Message: "錯誤：" + fmt.Sprintf(format, arguments...)}
}

// ValidateRule checks a rule at now and returns the trimmed cron text and its next run; a blank rule, one that
// cannot be read and a one-time rule in the past are RuleErrors.
func ValidateRule(cron string, isRecurring bool, timezone string, now time.Time) (string, time.Time, error) {
	cron = strings.TrimSpace(cron)
	if cron == "" {
		return "", time.Time{}, rejected("cron 不能是空的。")
	}
	next, isFuture, err := NextAfter(isRecurring, cron, timezone, now)
	var bad BadSchedule
	if errors.As(err, &bad) {
		return "", time.Time{}, rejected("%s", bad)
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if !isFuture {
		return "", time.Time{}, rejected("%q 已經過去了，排這個時間永遠不會觸發。", cron)
	}
	return cron, next, nil
}
