// Package dto holds the JSON bodies of the memory API.
package dto

import "telebrain/domain/memory"

// Memory is a memory as the console lists it; ChatLabel is the label of its chat in the allowlist.
type Memory struct {
	ID              int64   `json:"id"`
	Content         string  `json:"content"`
	ChatID          *string `json:"chat_id"`
	MessageThreadID *string `json:"message_thread_id"`
	IsGlobal        bool    `json:"is_global"`
	ChatLabel       *string `json:"chat_label"`
}

// ListResponse is the body of GET /api/memories.
type ListResponse struct {
	OK       bool     `json:"ok"`
	Memories []Memory `json:"memories"`
}

// NewListResponse converts the stored memories; labels maps a chat id to its label.
func NewListResponse(memories []memory.Memory, labels map[string]string) ListResponse {
	result := make([]Memory, 0, len(memories))
	for _, stored := range memories {
		row := Memory{
			ID: stored.ID, Content: stored.Content, ChatID: stored.Scope.ChatID, MessageThreadID: stored.Scope.ThreadID,
			IsGlobal: stored.IsGlobal(),
		}
		if stored.Scope.ChatID != nil {
			if label, hasLabel := labels[*stored.Scope.ChatID]; hasLabel {
				row.ChatLabel = &label
			}
		}
		result = append(result, row)
	}
	return ListResponse{OK: true, Memories: result}
}

// CreateRequest is the body of POST /api/memories; an empty or omitted chat id writes a global memory.
type CreateRequest struct {
	Content         string  `json:"content"`
	ChatID          *string `json:"chat_id"`
	MessageThreadID *string `json:"message_thread_id"`
}

// CreateResponse is the body of a created memory.
type CreateResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

// UpdateRequest is the body of PUT /api/memories/{id}.
type UpdateRequest struct {
	Content string `json:"content"`
}

// OKResponse is the body of a successful update or delete.
type OKResponse struct {
	OK bool `json:"ok"`
}
