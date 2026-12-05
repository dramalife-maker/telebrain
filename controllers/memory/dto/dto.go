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
	// Title, Tag and ExpiresAt are null when absent; DisplayTitle stands in for a missing title.
	Title        *string `json:"title"`
	DisplayTitle string  `json:"display_title"`
	Tag          *string `json:"tag"`
	ExpiresAt    *string `json:"expires_at"`
	Expired      bool    `json:"expired"`
	// SourceAdviceID names an advice that may no longer exist.
	SourceAdviceID *int64 `json:"source_advice_id"`
}

// TagsResponse is the body of GET /api/memories/tags.
type TagsResponse struct {
	OK   bool     `json:"ok"`
	Tags []string `json:"tags"`
}

func nullIfEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// ListResponse is the body of GET /api/memories.
type ListResponse struct {
	OK       bool     `json:"ok"`
	Memories []Memory `json:"memories"`
}

// NewListResponse converts the stored memories; labels maps a chat id to its label and today (memory.DayLayout) decides what has expired.
func NewListResponse(memories []memory.Memory, labels map[string]string, today string) ListResponse {
	result := make([]Memory, 0, len(memories))
	for _, stored := range memories {
		row := Memory{
			ID: stored.ID, Content: stored.Content, ChatID: stored.Scope.ChatID, MessageThreadID: stored.Scope.ThreadID,
			IsGlobal: stored.IsGlobal(),
			Title:    nullIfEmpty(stored.Title), DisplayTitle: stored.DisplayTitle(), Tag: nullIfEmpty(stored.Tag),
			ExpiresAt: nullIfEmpty(stored.ExpiresAt), Expired: stored.Expired(today), SourceAdviceID: stored.SourceAdviceID,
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

// CreateRequest is the body of POST /api/memories; an empty or omitted chat id writes a global memory, and an empty or
// omitted title, tag or expiry leaves it absent.
type CreateRequest struct {
	Content         string  `json:"content"`
	Title           string  `json:"title"`
	Tag             string  `json:"tag"`
	ExpiresAt       string  `json:"expires_at"`
	ChatID          *string `json:"chat_id"`
	MessageThreadID *string `json:"message_thread_id"`
}

// CreateResponse is the body of a created memory.
type CreateResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

// UpdateRequest is the body of PUT /api/memories/{id}: an omitted field is unchanged and an empty string clears it;
// content cannot be cleared.
type UpdateRequest struct {
	Content   *string `json:"content"`
	Title     *string `json:"title"`
	Tag       *string `json:"tag"`
	ExpiresAt *string `json:"expires_at"`
}

// OKResponse is the body of a successful update or delete.
type OKResponse struct {
	OK bool `json:"ok"`
}
