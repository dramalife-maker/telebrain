package mcp

import (
	"context"
	"log/slog"

	sessionquery "telebrain/application/session/query"
)

// SessionThreads finds the topic a chat's only session runs in from the stored sessions.
type SessionThreads struct {
	list *sessionquery.ListSessions
}

var _ ThreadResolver = (*SessionThreads)(nil)

// NewSessionThreads creates the resolver.
func NewSessionThreads(list *sessionquery.ListSessions) *SessionThreads {
	return &SessionThreads{list: list}
}

// SoleThread implements ThreadResolver: it answers only when the chat has sessions in exactly one place and that
// place is a topic, never the main conversation.
func (threads *SessionThreads) SoleThread(ctx context.Context, chatID string) (string, bool) {
	listings, err := threads.list.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not look up the sessions of a chat", "chat_id", chatID, "error", err)
		return "", false
	}
	places := map[string]struct{}{}
	var thread string
	hasMain := false
	for _, listing := range listings {
		if listing.ChatID != chatID {
			continue
		}
		if listing.ThreadID == nil {
			hasMain = true
			continue
		}
		places[*listing.ThreadID] = struct{}{}
		thread = *listing.ThreadID
	}
	if hasMain || len(places) != 1 {
		return "", false
	}
	return thread, true
}
