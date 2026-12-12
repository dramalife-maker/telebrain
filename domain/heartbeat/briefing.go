package heartbeat

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"telebrain/domain/entityref"
	"telebrain/domain/todo"

	"pkg/taipei"
)

// Limits of the daily briefing; the heartbeat has no setting for them.
const (
	// BriefingFrom is the hour from which the briefing of the day is made.
	BriefingFrom = PreviewFrom
	// BriefingDueWithin is how far ahead a due todo is listed.
	BriefingDueWithin = 7 * 24 * time.Hour
	// BriefingTodoLimit, BriefingAdviceLimit, BriefingSourceLimit, BriefingFollowupLimit and BriefingScheduleLimit are
	// how many todos, Advice, candidate sources, followups and schedule runs the facts list; the rest are counted.
	BriefingTodoLimit     = 20
	BriefingAdviceLimit   = 10
	BriefingSourceLimit   = 10
	BriefingFollowupLimit = 10
	BriefingScheduleLimit = 20
)

// EvaluateBriefing is the briefing of the Taiwan day of now: one finding whose Facts are the lines the briefing prompt
// lists, one fact a line. found is false before BriefingFrom or when there is nothing to list. notices give the day a
// todo or an Advice was last reported. Covers are the todos and Advice the facts list. A briefing that was recorded is
// taken out by Filter like any other finding.
func EvaluateBriefing(now time.Time, data Snapshot, notices []Notice) (finding Finding, found bool) {
	local := taipei.In(now)
	if local.Hour() < BriefingFrom {
		return Finding{}, false
	}
	today := local.Format(dateLayout)
	last := lastReported(notices)
	todoLines, todoSubjects := briefingTodos(local, today, data.Todos, last)
	adviceLines, adviceSubjects := briefingAdvice(data.Advice, last)
	lines := append(todoLines, adviceLines...)
	lines = append(lines, briefingCandidates(data.Candidates)...)
	lines = append(lines, briefingFollowups(data.Followups)...)
	lines = append(lines, briefingSchedules(data.Schedules)...)
	if len(lines) == 0 {
		return Finding{}, false
	}
	return Finding{Kind: Briefing, Subject: BriefingSubject(now), Facts: strings.Join(lines, "\n"), Covers: append(todoSubjects, adviceSubjects...)}, true
}

// BriefingSubject is the subject of the briefing of the Taiwan day of now.
func BriefingSubject(now time.Time) string {
	return "briefing:" + taipei.In(now).Format(dateLayout)
}

// lastReported is the newest report of each todo and Advice subject, whatever its kind.
func lastReported(notices []Notice) map[string]time.Time {
	last := make(map[string]time.Time, len(notices))
	for _, notice := range notices {
		if notice.Kind == Briefing || notice.Kind == Preview {
			continue
		}
		if at, seen := last[notice.Subject]; !seen || notice.NotifiedAt.After(at) {
			last[notice.Subject] = notice.NotifiedAt
		}
	}
	return last
}

// reportedNote is "，上次提醒 MM-DD" for a subject that was reported, else "".
func reportedNote(last map[string]time.Time, subject string) string {
	if at, seen := last[subject]; seen {
		return "，上次提醒 " + taipei.In(at).Format("01-02")
	}
	return ""
}

// overflow is the line that counts what a limit left out; "" when nothing was.
func overflow(rest int, what string) []string {
	if rest <= 0 {
		return nil
	}
	return []string{fmt.Sprintf("（另有 %d %s沒列出）", rest, what)}
}

// briefingTodos lists the open and doing todos that are overdue, due within BriefingDueWithin, or doing: the earliest
// due first, those without a due time last. subjects are those of the todos listed.
func briefingTodos(local time.Time, today string, todos []TodoItem, last map[string]time.Time) (lines, subjects []string) {
	horizon := local.Add(BriefingDueWithin).Format(dateLayout)
	type entry struct {
		order, line, subject string
	}
	var entries []entry
	for _, item := range todos {
		if !isActive(item) {
			continue
		}
		due, order := dueText(local, today, item)
		listed := item.Status == todo.StatusDoing || (item.DueDate != "" && item.DueDate <= horizon)
		if !listed {
			continue
		}
		parts := []string{statusLabel(item.Status), due}
		if item.Status == todo.StatusDoing && item.UpdatedAt.Before(local.Add(-StuckAfter)) {
			parts = append(parts, "超過 3 天沒更新")
		}
		line := fmt.Sprintf("%s「%s」%s%s", entityref.Format(entityref.Todo, item.ID), clean(item.Title, TitleChars),
			strings.Join(parts, "，"), reportedNote(last, todoSubject(item.ID)))
		entries = append(entries, entry{order, line, todoSubject(item.ID)})
	}
	slices.SortStableFunc(entries, func(left, right entry) int { return cmp.Compare(left.order, right.order) })
	for _, item := range entries[:min(len(entries), BriefingTodoLimit)] {
		lines, subjects = append(lines, item.line), append(subjects, item.subject)
	}
	return append(lines, overflow(len(entries)-BriefingTodoLimit, "件待辦")...), subjects
}

// dueText is the due of a todo as the briefing says it, and the key it is sorted by: a due time sorts at its minute,
// a due date at the end of its day, no due after every date.
func dueText(local time.Time, today string, item TodoItem) (text, order string) {
	switch {
	case item.DueAt != nil:
		due := taipei.In(*item.DueAt)
		order = due.Format("2006-01-02 15:04")
		switch {
		case due.Before(local):
			return fmt.Sprintf("原定 %s 到期，已過期", due.Format("01-02 15:04")), order
		case due.Format(dateLayout) == today:
			return "今天 " + due.Format("15:04") + " 到期", order
		default:
			return due.Format("01-02 15:04") + " 到期", order
		}
	case item.DueDate != "":
		order = item.DueDate + " 24:00"
		switch {
		case item.DueDate < today:
			return fmt.Sprintf("原定 %s 到期，已過期", item.DueDate[len("2006-"):]), order
		case item.DueDate == today:
			return "今天到期（沒有指定時間）", order
		default:
			return item.DueDate[len("2006-"):] + " 到期", order
		}
	}
	return "沒有期限", "9999"
}

// briefingAdvice lists the sent Advice that wait for a decision: of kind action or without a kind, and without a todo.
// subjects are those of the Advice listed.
func briefingAdvice(advice []AdviceItem, last map[string]time.Time) (lines, subjects []string) {
	waiting := 0
	for _, item := range advice {
		if (item.Kind != "" && item.Kind != adviceKindAction) || item.HasTodo {
			continue
		}
		waiting++
		if len(lines) == BriefingAdviceLimit {
			continue
		}
		source := ""
		if chat := clean(item.ChatTitle, ChatTitleChars); chat != "" {
			source = "（來源：" + chat + "）"
		}
		subject := adviceSubject(item.ID)
		lines = append(lines, fmt.Sprintf("%s 收件匣建議等你處理%s，%s 送出%s", entityref.Format(entityref.Advice, item.ID), source,
			taipei.In(item.SentAt).Format("01-02 15:04"), reportedNote(last, subject)))
		subjects = append(subjects, subject)
	}
	return append(lines, overflow(waiting-BriefingAdviceLimit, "則收件匣建議")...), subjects
}

// briefingCandidates counts the inbox requests waiting for confirmation, one line per chat or topic.
func briefingCandidates(groups []CandidateGroup) []string {
	var lines []string
	for _, group := range groups[:min(len(groups), BriefingSourceLimit)] {
		source := clean(group.Source, ChatTitleChars*2+3)
		if source == "" {
			source = "來源名稱不明"
		}
		lines = append(lines, fmt.Sprintf("待確認：收件匣抓到 %d 則請求還沒確認（來源：%s）", group.Count, source))
	}
	return append(lines, overflow(len(groups)-BriefingSourceLimit, "個聊天的待確認請求")...)
}

// briefingFollowups lists the active followups.
func briefingFollowups(followups []FollowupItem) []string {
	var lines []string
	for _, item := range followups[:min(len(followups), BriefingFollowupLimit)] {
		lines = append(lines, fmt.Sprintf("%s「%s」還在追蹤，已檢查 %d 次", entityref.Format(entityref.Followup, item.ID), clean(item.Title, TitleChars), item.Attempts))
	}
	return append(lines, overflow(len(followups)-BriefingFollowupLimit, "個 followup ")...)
}

// briefingSchedules lists the schedule runs of today by time.
func briefingSchedules(schedules []AgendaItem) []string {
	sorted := slices.Clone(schedules)
	slices.SortStableFunc(sorted, func(left, right AgendaItem) int { return strings.Compare(left.Time, right.Time) })
	var lines []string
	for _, item := range sorted[:min(len(sorted), BriefingScheduleLimit)] {
		lines = append(lines, fmt.Sprintf("排程 %s「%s」", item.Time, clean(item.Title, TitleChars)))
	}
	return append(lines, overflow(len(sorted)-BriefingScheduleLimit, "個排程")...)
}
