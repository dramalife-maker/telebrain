// Package brain runs the main conversation: it hands the user's messages to the agent session of the
// conversation and delivers the reply the agent queued with send_message.
package brain

import (
	"fmt"
	"sort"
	"strings"

	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
)

const (
	agentsPlaceholder   = "{{agents}}"
	operatorPlaceholder = "{{operator}}"
	noDescription       = "（沒有描述）"
	truncationNote      = "\n…（截斷）"
	truncationReserve   = 20
)

// Tag is the machine readable origin line before a user message; an empty thread is the main conversation. A message
// written in a home topic names it.
func Tag(message chat.IncomingMessage) string { return tagWith(message, "") }

// tagWith is Tag with one more field, which starts with a space, after the thread.
func tagWith(message chat.IncomingMessage, field string) string {
	thread := ""
	if message.ThreadID != nil {
		thread = *message.ThreadID
	}
	if topic := message.HomeTopic.Name(); topic != "" {
		field += " topic=" + topic
	}
	return fmt.Sprintf("[chat_id=%s thread=%s%s]\n", message.ConversationID, thread, field)
}

// Briefing is the opening instruction of a new session. A blank stored template means the built-in one;
// {{operator}} is replaced first, then {{agents}}, and the agent list is appended when the template has no placeholder.
func Briefing(stored *string, agents map[string]settingsdomain.AgentConfig, operatorSalutation *string) string {
	template := settingsdomain.DefaultBrainBriefing()
	if stored != nil && strings.TrimSpace(*stored) != "" {
		template = strings.TrimSpace(*stored)
	}
	salutation := ""
	if operatorSalutation != nil {
		salutation = strings.TrimSpace(*operatorSalutation)
	}
	template = strings.ReplaceAll(template, operatorPlaceholder, salutation)
	agentBlock := agentListLines(agents)
	if strings.Contains(template, agentsPlaceholder) {
		return strings.ReplaceAll(template, agentsPlaceholder, agentBlock)
	}
	return template + "\n\n" + agentBlock
}

func agentListLines(agents map[string]settingsdomain.AgentConfig) string {
	names := make([]string, 0, len(agents))
	for name := range agents {
		names = append(names, name)
	}
	sort.Strings(names)
	var lines []string
	for _, name := range names {
		agent := agents[name]
		if !agent.Enabled {
			continue
		}
		description := agent.GoodAt
		if description == "" {
			description = noDescription
		}
		lines = append(lines, fmt.Sprintf("  · %s：%s", name, description))
	}
	return strings.Join(lines, "\n")
}

// Fit cuts text longer than limit characters to the head plus a truncation note, within limit.
func Fit(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:max(0, limit-truncationReserve)]) + truncationNote
}
