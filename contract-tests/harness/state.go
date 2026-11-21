package harness

import (
	"context"
	"net/http"
	"strconv"
	"testing"
)

// Memory is a long-term memory row as the console API lists it.
type Memory struct {
	ID       int64
	Content  string
	ChatID   *string
	ThreadID *string
	IsGlobal bool
}

// SavedSession is a row of the sessions table as the console API lists it.
type SavedSession struct {
	ChatID       string
	ThreadID     *string
	ACPSessionID string
	Agent        string
	Summary      *string
}

// ListMemories returns every stored memory in id order.
func (instance *Instance) ListMemories(ctx context.Context, t testing.TB) []Memory {
	t.Helper()
	type row struct {
		ID       int64   `json:"id"`
		Content  string  `json:"content"`
		ChatID   *string `json:"chat_id"`
		ThreadID *string `json:"message_thread_id"`
		IsGlobal bool    `json:"is_global"`
	}
	type response struct {
		Memories []row `json:"memories"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/memories", nil).DecodeJSON(t, &decoded)
	memories := make([]Memory, 0, len(decoded.Memories))
	for _, stored := range decoded.Memories {
		memories = append(memories, Memory(stored))
	}
	return memories
}

// AddMemory stores a memory through the console API and returns its id. An empty chatID writes a global memory.
func (instance *Instance) AddMemory(ctx context.Context, t testing.TB, content, chatID, threadID string) int64 {
	t.Helper()
	type request struct {
		Content  string `json:"content"`
		ChatID   string `json:"chat_id,omitempty"`
		ThreadID string `json:"message_thread_id,omitempty"`
	}
	type response struct {
		ID int64 `json:"id"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/memories",
		request{Content: content, ChatID: chatID, ThreadID: threadID}).DecodeJSON(t, &decoded)
	return decoded.ID
}

// ListSavedSessions returns the rows of the sessions table.
func (instance *Instance) ListSavedSessions(ctx context.Context, t testing.TB) []SavedSession {
	t.Helper()
	type row struct {
		ChatID       string  `json:"chat_id"`
		ThreadID     *string `json:"thread_id"`
		ACPSessionID string  `json:"acp_session_id"`
		Agent        string  `json:"agent"`
		Summary      *string `json:"summary"`
	}
	type response struct {
		Sessions []row `json:"sessions"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/sessions", nil).DecodeJSON(t, &decoded)
	sessions := make([]SavedSession, 0, len(decoded.Sessions))
	for _, stored := range decoded.Sessions {
		sessions = append(sessions, SavedSession(stored))
	}
	return sessions
}

// ThreadText formats a thread number the way the sessions API reports it.
func ThreadText(threadID int64) string { return strconv.FormatInt(threadID, 10) }
