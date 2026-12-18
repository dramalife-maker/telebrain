package studio

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits of the fields of a report, in characters.
const (
	MaxConclusionChars    = 60
	MaxReportSummaryChars = 300
	MaxBlockerChars       = 100
	MaxEvidenceItems      = 5
	MaxEvidenceChars      = 200
)

// Report is what a window hands back: the one result of a task. It is stored as the report_json of a report event.
type Report struct {
	// Conclusion is one line.
	Conclusion string `json:"conclusion"`
	Summary    string `json:"summary"`
	// Blocker is what stopped the work, empty when nothing did.
	Blocker string `json:"blocker"`
	// NeedsDecision says the coordinator must ask the owner before anything goes on.
	NeedsDecision bool     `json:"needs_decision"`
	Evidence      []string `json:"evidence"`
}

// ReportError is a field of a report that breaks its limit.
type ReportError struct {
	Field  string
	Reason string
}

// Error implements error: the field and what it must be.
func (err *ReportError) Error() string { return fmt.Sprintf("%s %s", err.Field, err.Reason) }

// Clean returns the report with its texts trimmed, or a *ReportError for the first field over its limit; no text is
// cut.
func (report Report) Clean() (Report, error) {
	report.Conclusion = strings.TrimSpace(report.Conclusion)
	report.Summary = strings.TrimSpace(report.Summary)
	report.Blocker = strings.TrimSpace(report.Blocker)
	switch {
	case !inRange(report.Conclusion, 1, MaxConclusionChars) || strings.ContainsAny(report.Conclusion, "\r\n"):
		return Report{}, &ReportError{Field: "conclusion", Reason: "必須是 1 行、1 到 60 字"}
	case !inRange(report.Summary, 1, MaxReportSummaryChars):
		return Report{}, &ReportError{Field: "summary", Reason: "必須是 1 到 300 字"}
	case utf8.RuneCountInString(report.Blocker) > MaxBlockerChars:
		return Report{}, &ReportError{Field: "blocker", Reason: "最多 100 字"}
	case len(report.Evidence) > MaxEvidenceItems:
		return Report{}, &ReportError{Field: "evidence", Reason: "最多 5 個"}
	}
	evidence := make([]string, 0, len(report.Evidence))
	for _, item := range report.Evidence {
		item = strings.TrimSpace(item)
		if !inRange(item, 1, MaxEvidenceChars) {
			return Report{}, &ReportError{Field: "evidence", Reason: "每個必須是 1 到 200 字"}
		}
		evidence = append(evidence, item)
	}
	report.Evidence = evidence
	return report, nil
}

func inRange(text string, least, most int) bool {
	length := utf8.RuneCountInString(text)
	return length >= least && length <= most
}

// JSON is the report as the text a report event stores.
func (report Report) JSON() string {
	if report.Evidence == nil {
		report.Evidence = []string{}
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

// ParseReport reads the report_json of a report event; false when it is not one.
func ParseReport(text string) (Report, bool) {
	var report Report
	if err := json.Unmarshal([]byte(text), &report); err != nil {
		return Report{}, false
	}
	return report, true
}
