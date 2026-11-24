package harness

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"telebrain/contract-tests/internal/agentscript"
)

const timelineTextRunes = 100

// timelineEvent is one line of the timeline: what happened, when, and which source saw it.
type timelineEvent struct {
	at     time.Time
	source string
	text   string
}

// FormatTimeline lists what the fake services saw in the order it happened, each line with its offset from the first
// event: the updates injected for the bot, the calls the bot under test made, and the log of the fake agent.
func FormatTimeline(inbound []Inbound, requests []BotRequest, log []agentscript.LogEntry) string {
	var events []timelineEvent
	for _, item := range inbound {
		events = append(events, timelineEvent{item.At, "user ", fmt.Sprintf("said chat=%s thread=%s %q", item.ChatID, item.ThreadID, clip(item.Text))})
	}
	for _, request := range requests {
		events = append(events, timelineEvent{request.At, "bot  ", describeRequest(request)})
	}
	for _, entry := range log {
		events = append(events, timelineEvent{time.Unix(0, entry.AtNanos), "agent", describeEntry(entry)})
	}
	sort.SliceStable(events, func(left, right int) bool { return events[left].at.Before(events[right].at) })
	if len(events) == 0 {
		return "(no events)"
	}
	var lines []string
	for _, event := range events {
		lines = append(lines, fmt.Sprintf("+%8.1fms %s %s", float64(event.at.Sub(events[0].at).Microseconds())/1000, event.source, event.text))
	}
	return strings.Join(lines, "\n")
}

func describeRequest(request BotRequest) string {
	text := fmt.Sprintf("%s chat=%s", request.Method, request.ChatID())
	if thread := request.MessageThreadID(); thread != "" {
		text += " thread=" + thread
	}
	if request.ResultMessageID != 0 {
		text += fmt.Sprintf(" message_id=%d", request.ResultMessageID)
	}
	if name := request.Name(); name != "" {
		text += fmt.Sprintf(" name=%q", clip(name))
	}
	if body := request.Text(); body != "" {
		text += fmt.Sprintf(" text=%q", clip(body))
	}
	return text
}

func describeEntry(entry agentscript.LogEntry) string {
	text := entry.Kind
	if entry.Session != "" {
		text += " session=" + entry.Session
	}
	if entry.Cwd != "" {
		text += " cwd=" + entry.Cwd
	}
	if entry.Tool != "" {
		text += " tool=" + entry.Tool
	}
	if entry.Text != "" {
		text += fmt.Sprintf(" text=%q", clip(entry.Text))
	}
	return text
}

// clip is text cut to timelineTextRunes runes.
func clip(text string) string {
	if runes := []rune(text); len(runes) > timelineTextRunes {
		return string(runes[:timelineTextRunes]) + "…"
	}
	return text
}

// Timeline is the timeline of everything the fake services of the instance saw so far.
func (instance *Instance) Timeline() string {
	return FormatTimeline(instance.Bot.ListInbound(), instance.Bot.ListRequests(), instance.Agent.ReadFullLog())
}
