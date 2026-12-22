package inbox

import (
	"strings"

	"telebrain/domain/untrusted"
)

// SummaryFilter picks stored digest summaries; each field that is set narrows the list, and all of them must hold.
type SummaryFilter struct {
	// ChatID, when not nil, keeps only that chat.
	ChatID *int64
	// ChatTitle, when not blank, keeps a chat when the sanitized chat title of any of its stored summaries contains
	// it, ignoring case and the spaces around it.
	ChatTitle string
	// Since and Until are YYYYMMDD dates in Taiwan time, inclusive; empty is unbounded. They are compared with the
	// date of the period id, which is the date the period ended.
	Since string
	Until string
}

// MatchesTitles reports whether the filter has no title or whether one of the titles contains it.
func (filter SummaryFilter) MatchesTitles(titles []string) bool {
	wanted := strings.ToLower(strings.TrimSpace(filter.ChatTitle))
	if wanted == "" {
		return true
	}
	for _, title := range titles {
		if strings.Contains(strings.ToLower(untrusted.Sanitize(title)), wanted) {
			return true
		}
	}
	return false
}

// HasTitle reports whether the filter narrows by chat title.
func (filter SummaryFilter) HasTitle() bool { return strings.TrimSpace(filter.ChatTitle) != "" }

// MatchesPeriod reports whether the date of periodID is within Since and Until. Without a date range every period
// matches; with one, a period id that does not start with an 8-digit date does not.
func (filter SummaryFilter) MatchesPeriod(periodID string) bool {
	if filter.Since == "" && filter.Until == "" {
		return true
	}
	date, ok := PeriodDate(periodID)
	if !ok {
		return false
	}
	return (filter.Since == "" || date >= filter.Since) && (filter.Until == "" || date <= filter.Until)
}

// PeriodDate is the YYYYMMDD date a period id starts with: the Taiwan-time date its period ended.
func PeriodDate(periodID string) (string, bool) {
	if len(periodID) < 8 {
		return "", false
	}
	date := periodID[:8]
	for _, char := range date {
		if char < '0' || char > '9' {
			return "", false
		}
	}
	return date, true
}
