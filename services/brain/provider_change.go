package brain

import (
	"context"
	"log/slog"

	"telebrain/domain/session"
)

// EndProviderSessions ends the live session of every conversation whose agent runs on one of the AI Providers, after
// cancelling its running turn; the main conversation is asked for a continuation summary first. The record of an ended
// session keeps no agent session id, so the next message opens a new session instead of resuming the old one.
func (brain *Brain) EndProviderSessions(ctx context.Context, providerIDs map[int64]bool) {
	if len(providerIDs) == 0 {
		return
	}
	type live struct {
		chatID   string
		threadID *string
		active   *slot
	}
	brain.slotsMutex.Lock()
	lives := make([]live, 0, len(brain.slots))
	for key, active := range brain.slots {
		entry := live{chatID: key.chatID, active: active}
		if key.hasThread {
			threadID := key.threadID
			entry.threadID = &threadID
		}
		lives = append(lives, entry)
	}
	brain.slotsMutex.Unlock()
	for _, entry := range lives {
		recorded, err := brain.options.SessionReader.Handle(ctx, entry.chatID, entry.threadID)
		if err != nil {
			slog.WarnContext(ctx, "could not read the session record of a conversation", "chat_id", entry.chatID, "error", err)
			continue
		}
		agentName := brain.options.Brain.Agent
		if recorded != nil && recorded.Agent != nil {
			agentName = *recorded.Agent
		}
		if !providerIDs[brain.options.Agents[agentName].ProviderID] {
			continue
		}
		brain.closeSlot(ctx, entry.active, entry.chatID, entry.threadID, brain.isMainChat(entry.chatID, entry.threadID))
		if recorded != nil {
			brain.forgetAgentSession(ctx, *recorded)
		}
	}
}

// forgetAgentSession stores record without its agent session id; the summary and system prompt are kept.
func (brain *Brain) forgetAgentSession(ctx context.Context, record session.Record) {
	record.AgentSessionID = ""
	if err := brain.options.SessionWriter.Handle(ctx, record); err != nil {
		slog.WarnContext(ctx, "could not forget the agent session id", "chat_id", record.ChatID, "error", err)
	}
}
