package heartbeat

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"telebrain/domain/entityref"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/todo"
	"telebrain/domain/untrusted"

	"pkg/taipei"
)

// Thresholds of the preset checks; the heartbeat has no setting for them.
const (
	// DueSoonWithin is how long before its due time a todo is due soon.
	DueSoonWithin = 2 * time.Hour
	// InboxStaleAfter is how long a sent Advice may wait before it is stale.
	InboxStaleAfter = 4 * time.Hour
	// StuckAfter is how long a doing todo may stay untouched.
	StuckAfter = 72 * time.Hour
	// PreviewFrom is the hour from which the preview of the day is made.
	PreviewFrom = 8
	// TitleChars is how many characters of a todo or schedule title a fact keeps.
	TitleChars = 60
	// ChatTitleChars is how many characters of a chat name a fact keeps.
	ChatTitleChars = 30

	adviceKindAction = "action"
	dateLayout       = "2006-01-02"
)

// TodoItem is a todo as the checks read it. DueDate is the due day (YYYY-MM-DD); DueAt is set only when the due time
// has a time of day.
type TodoItem struct {
	ID        int64
	Title     string
	Status    string
	DueDate   string
	DueAt     *time.Time
	UpdatedAt time.Time
}

// AdviceItem is an open Advice that was sent. Kind is "" for one without a kind.
type AdviceItem struct {
	ID        int64
	ChatTitle string
	Kind      string
	HasTodo   bool
	SentAt    time.Time
}

// AgendaItem is a schedule run of today; Time is HH:MM.
type AgendaItem struct {
	Time  string
	Title string
}

// CandidateGroup is how many inbox requests of one chat or topic wait for confirmation. Source is the chat name, with
// the topic after " › " when there is one; "" when neither is known.
type CandidateGroup struct {
	Source string
	Count  int
}

// FollowupItem is an active followup; Attempts is how many checks did not finish it.
type FollowupItem struct {
	ID       int64
	Title    string
	Attempts int
}

// Snapshot is the data of one tick.
type Snapshot struct {
	// Todos are the open and doing todos.
	Todos []TodoItem
	// Advice are the sent Advice that are neither dismissed nor resolved.
	Advice []AdviceItem
	// Schedules are the runs of today.
	Schedules []AgendaItem
	// Candidates are the inbox requests waiting for confirmation, by chat and topic; only the briefing reads them.
	Candidates []CandidateGroup
	// Followups are the active followups; only the briefing reads them.
	Followups []FollowupItem
}

// kindOrder is the order findings are listed in.
var kindOrder = map[Kind]int{Briefing: -1, Preview: 0, Overdue: 1, DueToday: 2, DueSoon: 3, InboxStale: 4, Stuck: 5}

// Evaluate is what the enabled checks find at now, in Taiwan time. Findings that were reported before are still in it:
// Filter takes them out. The briefing is not one of them (EvaluateBriefing); while it is on there is no preview.
func Evaluate(now time.Time, config settingsdomain.HeartbeatConfig, data Snapshot) []Finding {
	local := taipei.In(now)
	today := local.Format(dateLayout)
	var findings []Finding
	if config.CheckDue || config.CheckStuck || config.CheckPreview {
		for _, item := range data.Todos {
			if config.CheckDue {
				findings = append(findings, dueFinding(local, today, item)...)
			}
			if config.CheckStuck && item.Status == todo.StatusDoing && item.UpdatedAt.Before(now.Add(-StuckAfter)) {
				findings = append(findings, Finding{Kind: Stuck, Subject: todoSubject(item.ID),
					Facts: fmt.Sprintf("進行中的待辦「%s」超過 3 天沒更新。", clean(item.Title, TitleChars))})
			}
		}
	}
	if config.CheckInbox {
		for _, item := range data.Advice {
			if (item.Kind == "" || item.Kind == adviceKindAction) && !item.HasTodo && item.SentAt.Before(now.Add(-InboxStaleAfter)) {
				findings = append(findings, Finding{Kind: InboxStale, Subject: adviceSubject(item.ID), Facts: staleFacts(item)})
			}
		}
	}
	if config.CheckPreview && !config.CheckBriefing && local.Hour() >= PreviewFrom {
		if facts, found := previewFacts(today, data); found {
			findings = append(findings, Finding{Kind: Preview, Subject: "preview:" + today, Facts: facts})
		}
	}
	slices.SortStableFunc(findings, func(left, right Finding) int { return kindOrder[left.Kind] - kindOrder[right.Kind] })
	return findings
}

func todoSubject(id int64) string { return fmt.Sprintf("todo:%d", id) }

func adviceSubject(id int64) string { return fmt.Sprintf("advice:%d", id) }

func isActive(item TodoItem) bool {
	return item.Status == todo.StatusOpen || item.Status == todo.StatusDoing
}

func statusLabel(status string) string {
	if status == todo.StatusDoing {
		return "進行中"
	}
	return "未開始"
}

// dueFinding is the due check of one todo: a due time is compared as an instant, a due date only as a day.
func dueFinding(local time.Time, today string, item TodoItem) []Finding {
	if !isActive(item) {
		return nil
	}
	title := clean(item.Title, TitleChars)
	switch {
	case item.DueAt != nil:
		due := taipei.In(*item.DueAt)
		untilDue := due.Sub(local)
		switch {
		case untilDue < 0:
			return []Finding{{Kind: Overdue, Subject: todoSubject(item.ID),
				Facts: fmt.Sprintf("待辦「%s」原定 %s 到期，現在還沒完成（%s）。", title, due.Format("01-02 15:04"), statusLabel(item.Status))}}
		case untilDue > 0 && untilDue <= DueSoonWithin:
			return []Finding{{Kind: DueSoon, Subject: todoSubject(item.ID),
				Facts: fmt.Sprintf("待辦「%s」%s 到期（%s）。", title, dueClock(due, today), statusLabel(item.Status))}}
		}
	case item.DueDate != "" && item.DueDate < today:
		return []Finding{{Kind: Overdue, Subject: todoSubject(item.ID),
			Facts: fmt.Sprintf("待辦「%s」原定 %s 到期（沒有指定時間），現在還沒完成（%s）。", title, item.DueDate[len("2006-"):], statusLabel(item.Status))}}
	case item.DueDate == today:
		return []Finding{{Kind: DueToday, Subject: todoSubject(item.ID),
			Facts: fmt.Sprintf("待辦「%s」今天到期（沒有指定時間，%s）。", title, statusLabel(item.Status))}}
	}
	return nil
}

// dueClock is the due time as HH:MM, with 明天 in front when it is not on today.
func dueClock(due time.Time, today string) string {
	if due.Format(dateLayout) == today {
		return "今天 " + due.Format("15:04")
	}
	return "明天 " + due.Format("15:04")
}

func staleFacts(item AdviceItem) string {
	if chat := clean(item.ChatTitle, ChatTitleChars); chat != "" {
		return fmt.Sprintf("收件匣建議 %s（來源：%s）超過 4 小時沒處理。", entityref.Format(entityref.Advice, item.ID), chat)
	}
	return fmt.Sprintf("收件匣建議 %s 超過 4 小時沒處理。", entityref.Format(entityref.Advice, item.ID))
}

// previewFacts lists today's todos and schedules by time; found is false when there is none.
func previewFacts(today string, data Snapshot) (facts string, found bool) {
	type entry struct{ clock, text string }
	var timedEntries, untimed []entry
	for _, item := range data.Schedules {
		timedEntries = append(timedEntries, entry{item.Time, item.Time + " " + clean(item.Title, TitleChars) + "（排程）"})
	}
	for _, item := range data.Todos {
		if !isActive(item) || item.DueDate != today {
			continue
		}
		title := clean(item.Title, TitleChars)
		if item.DueAt != nil {
			clock := taipei.In(*item.DueAt).Format("15:04")
			timedEntries = append(timedEntries, entry{clock, clock + " " + title + "（待辦）"})
		} else {
			untimed = append(untimed, entry{"", title + "（待辦，今天到期，沒有指定時間）"})
		}
	}
	slices.SortStableFunc(timedEntries, func(left, right entry) int { return strings.Compare(left.clock, right.clock) })
	parts := make([]string, 0, len(timedEntries)+len(untimed))
	for _, item := range append(timedEntries, untimed...) {
		parts = append(parts, item.text)
	}
	if len(parts) == 0 {
		return "", false
	}
	return "今天的安排：" + strings.Join(parts, "；") + "。", true
}

// clean is a title as one line without angle brackets, cut to limit characters.
func clean(text string, limit int) string {
	line := strings.Join(strings.Fields(untrusted.Sanitize(text)), " ")
	if utf8.RuneCountInString(line) <= limit {
		return line
	}
	return string([]rune(line)[:limit])
}

// Filter drops the findings that were reported already. A finding that has no notice stays. Overdue, stale and stuck
// findings stay once more on each later Taiwan day; the others are reported once per subject and state.
func Filter(now time.Time, findings []Finding, notices []Notice) []Finding {
	type key struct {
		subject string
		kind    Kind
	}
	last := make(map[key]time.Time, len(notices))
	for _, notice := range notices {
		last[key{notice.Subject, notice.Kind}] = notice.NotifiedAt
	}
	today := taipei.In(now).Format(dateLayout)
	var kept []Finding
	for _, finding := range findings {
		notified, reported := last[key{finding.Subject, finding.Kind}]
		if reported && (!repeatsDaily(finding.Kind) || taipei.In(notified).Format(dateLayout) >= today) {
			continue
		}
		kept = append(kept, finding)
	}
	return kept
}

func repeatsDaily(kind Kind) bool { return kind == Overdue || kind == InboxStale || kind == Stuck }
